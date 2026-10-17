package service

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

func resetAccountRuleHitsForTest() {
	accountRuleHitMu.Lock()
	accountRuleHitStates = make(map[int]*accountRuleHitState)
	accountRuleHitMu.Unlock()
}

func TestNoteAccountRuleHitThresholdOne(t *testing.T) {
	resetAccountRuleHitsForTest()
	now := time.Now()
	hits, reached := NoteAccountRuleHit(1, 1, now)
	if hits != 1 || !reached {
		t.Fatalf("threshold 1 should disable on first hit, got hits=%d reached=%v", hits, reached)
	}
	// 阈值 <= 1 也应视为 1（存量账户该列是 0）。
	if _, reached := NoteAccountRuleHit(2, 0, now); !reached {
		t.Fatalf("threshold 0 should behave like 1")
	}
}

func TestNoteAccountRuleHitRequiresConsecutiveHits(t *testing.T) {
	resetAccountRuleHitsForTest()
	now := time.Now()
	for i := 1; i <= 2; i++ {
		hits, reached := NoteAccountRuleHit(10, 3, now.Add(time.Duration(i)*time.Second))
		if hits != i || reached {
			t.Fatalf("hit %d: want hits=%d reached=false, got hits=%d reached=%v", i, i, hits, reached)
		}
	}
	hits, reached := NoteAccountRuleHit(10, 3, now.Add(3*time.Second))
	if hits != 3 || !reached {
		t.Fatalf("third hit should reach threshold, got hits=%d reached=%v", hits, reached)
	}
}

func TestResetAccountRuleHitsOnSuccess(t *testing.T) {
	resetAccountRuleHitsForTest()
	now := time.Now()
	NoteAccountRuleHit(20, 3, now)
	NoteAccountRuleHit(20, 3, now.Add(time.Second))
	ResetAccountRuleHits(20)
	hits, reached := NoteAccountRuleHit(20, 3, now.Add(2*time.Second))
	if hits != 1 || reached {
		t.Fatalf("success should clear the streak, got hits=%d reached=%v", hits, reached)
	}
}

func TestNoteAccountRuleHitWindowExpiry(t *testing.T) {
	resetAccountRuleHitsForTest()
	now := time.Now()
	NoteAccountRuleHit(30, 3, now)
	NoteAccountRuleHit(30, 3, now.Add(time.Minute))
	// 超出窗口：前面的命中不算「连续」，重新从 1 开始。
	hits, reached := NoteAccountRuleHit(30, 3, now.Add(accountRuleHitWindow+2*time.Minute))
	if hits != 1 || reached {
		t.Fatalf("hits outside the window should restart the streak, got hits=%d reached=%v", hits, reached)
	}
}

func TestAccountDisableRuleThresholdCarriedFromAccount(t *testing.T) {
	acc := &model.Account{
		DisableStatusCodes:   "403",
		DisableKeywords:      "free tier",
		DisableRuleThreshold: 3,
	}
	rule := AccountDisableRuleFromAccount(acc)
	if rule == nil {
		t.Fatal("rule should be built when both fields are set")
	}
	if rule.Threshold != 3 {
		t.Fatalf("threshold should come from the account column, got %d", rule.Threshold)
	}
}

func TestNoteAccountRuleHitForRequestCountsOncePerRequest(t *testing.T) {
	resetAccountRuleHitsForTest()
	gin.SetMode(gin.TestMode)
	now := time.Now()

	// 同一次请求：重试把同一账户连打三次也只算一次命中。
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	for i := 0; i < 3; i++ {
		hits, reached, counted := NoteAccountRuleHitForRequest(c, 40, 3, now.Add(time.Duration(i)*time.Second))
		if i == 0 {
			if !counted || hits != 1 || reached {
				t.Fatalf("first attempt: want counted=true hits=1 reached=false, got counted=%v hits=%d reached=%v", counted, hits, reached)
			}
			continue
		}
		// 同一请求内的重试：不再累加，也不重复触发。
		if counted || hits != 1 || reached {
			t.Fatalf("retry %d: want counted=false hits=1 reached=false, got counted=%v hits=%d reached=%v", i+1, counted, hits, reached)
		}
	}

	// 下一次请求（新的 gin context）才继续累加。
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	hits, reached, counted := NoteAccountRuleHitForRequest(c2, 40, 3, now.Add(5*time.Second))
	if !counted || hits != 2 || reached {
		t.Fatalf("second request: want hits=2 reached=false, got hits=%d reached=%v", hits, reached)
	}

	// 第三次请求才达到阈值。
	c3, _ := gin.CreateTestContext(httptest.NewRecorder())
	hits, reached, counted = NoteAccountRuleHitForRequest(c3, 40, 3, now.Add(9*time.Second))
	if !counted || hits != 3 || !reached {
		t.Fatalf("third request: want hits=3 reached=true, got hits=%d reached=%v", hits, reached)
	}
}
