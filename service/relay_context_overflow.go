// @muw-owned
package service

import (
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/relaykit/types"
)

// 上游把"上下文超限"写在 400 的报文里，格式常见为
// `模型名: 292260 > 256000 (includes upstream context baseline)` 或 `516785 > 256000`。
// 我们据第一个数字认"这次请求多大"、第二个数字认"上游实际放行多少"。
var contextOverflowPattern = regexp.MustCompile(`(\d{4,9})\s*>\s*(\d{4,9})`)

// 同一个模型的提示十分钟最多打一次，避免一条坏配置把日志刷满。
const contextOverflowWarnInterval = 10 * time.Minute

var (
	contextOverflowWarnLock sync.Mutex
	contextOverflowWarned   = map[string]int64{}
)

// DetectUpstreamContextOverflow 从错误里认出"上下文超限"，返回上游声明的上限（token）。
// 只认 400 且第一个数字大于第二个、上限落在合理区间的情况，避免把别的报文误判成超限。
func DetectUpstreamContextOverflow(err *types.NewAPIError) (int, bool) {
	if err == nil || err.StatusCode != http.StatusBadRequest {
		return 0, false
	}
	match := contextOverflowPattern.FindStringSubmatch(err.Error())
	if match == nil {
		return 0, false
	}
	requested, errReq := strconv.Atoi(match[1])
	limit, errLimit := strconv.Atoi(match[2])
	if errReq != nil || errLimit != nil {
		return 0, false
	}
	if requested <= limit || limit < 4096 || limit > 4_000_000 {
		return 0, false
	}
	return limit, true
}

// ShouldWarnContextOverflow 该模型此刻是否需要打这条提示（按模型节流）。
func ShouldWarnContextOverflow(modelName string) bool {
	now := time.Now().Unix()
	contextOverflowWarnLock.Lock()
	defer contextOverflowWarnLock.Unlock()
	if last, ok := contextOverflowWarned[modelName]; ok && now-last < int64(contextOverflowWarnInterval/time.Second) {
		return false
	}
	contextOverflowWarned[modelName] = now
	return true
}
