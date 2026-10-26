package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/dto"
)

// ── muw-api(自家站)──────────────────────────────────────────────
//
// 自家站的额度模型是「动态窗口」:套餐用 reset_windows 定义任意个窗口,每个窗口有自己的
// 时长(unit×value)与封顶额度(limit,0 = 该窗口不限量),订阅侧的 window_state 按下标
// 记录 cycle_used / next_reset_at。所以这里**不假设任何固定档位**(没有恒定的 5h/周/月),
// 有几个窗口就出几个 tier,名字直接用时长(5h / 1d / 2w / 12mo)。
//
// 认证:GET {origin}/api/subscription/self 走 UserAuth,要**用户访问令牌**;
// sk- 开头的 API key 打不通这条路由(UserAuth 不认)。

// muwAPISubscription 是 /api/subscription/self 里 subscriptions[] 的订阅本体。
type muwAPISubscription struct {
	Status      string `json:"status"`
	EndTime     int64  `json:"end_time"`
	WindowState string `json:"window_state"`
}

// muwAPIPlan 是套餐快照(套餐被删时整个对象省略,用指针区分)。
type muwAPIPlan struct {
	Title        string `json:"title"`
	ResetWindows string `json:"reset_windows"`
}

type muwAPISummary struct {
	Subscription muwAPISubscription `json:"subscription"`
	Plan         *muwAPIPlan        `json:"plan"`
}

type muwAPISelfResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    struct {
		Subscriptions []muwAPISummary `json:"subscriptions"`
	} `json:"data"`
}

// muwAPIWindow 对齐 model.ResetWindow:每 unit 个 value 周期内最多消耗 limit 额度。
type muwAPIWindow struct {
	Unit  string `json:"unit"`
	Value int    `json:"value"`
	Limit int64  `json:"limit"`
}

// muwAPIWindowState 对齐 model.WindowState:按 idx 与套餐窗口对应。
type muwAPIWindowState struct {
	Idx          int   `json:"idx"`
	CycleUsed    int64 `json:"cycle_used"`
	CycleStartAt int64 `json:"cycle_start_at"`
	NextResetAt  int64 `json:"next_reset_at"`
}

// muwAPIOrigin 取 base_url 的 scheme://host,丢掉 /v1 这类路径 —— 自己站的地址随部署而变,
// 但 API 永远挂在同一个 origin 下。
func muwAPIOrigin(baseURL string) (string, error) {
	raw := strings.TrimSpace(baseURL)
	if raw == "" {
		return "", fmt.Errorf("MuwAPI: account base_url is required (e.g. https://api.example.com)")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("MuwAPI: invalid account base_url: %s", raw)
	}
	return u.Scheme + "://" + u.Host, nil
}

func queryCodingPlanMuwAPI(ctx context.Context, apiKey, baseURL string) (*dto.CodingPlanQuota, error) {
	origin, err := muwAPIOrigin(baseURL)
	if err != nil {
		return failedCodingPlanQuota(err.Error()), nil
	}
	status, body, err := codingPlanGet(ctx, origin+"/api/subscription/self", func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	})
	if err != nil {
		return nil, err // 瞬时传输失败
	}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return failedCodingPlanQuota("MuwAPI: authentication failed (HTTP " + fmt.Sprint(status) + "); use a user access token, not an sk- API key"), nil
	case status < 200 || status >= 300:
		return failedCodingPlanQuota(fmt.Sprintf("MuwAPI: API error (HTTP %d): %s", status, truncateStr(string(body), 300))), nil
	}
	return muwAPIQuotaFromBody(body), nil
}

// muwAPIQuotaFromBody 把 /api/subscription/self 的响应转成通用 quota。
// 窗口逐个映射,不合并、不猜测档位含义:limit<=0 的窗口(不限量)跳过,因为没有可看的余量。
func muwAPIQuotaFromBody(body []byte) *dto.CodingPlanQuota {
	var resp muwAPISelfResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return failedCodingPlanQuota(fmt.Sprintf("MuwAPI: failed to parse response: %s (body: %s)", err.Error(), truncateStr(string(body), 200)))
	}
	if !resp.Success {
		return failedCodingPlanQuota("MuwAPI: " + orDefault(strings.TrimSpace(resp.Message), "request failed"))
	}
	if len(resp.Data.Subscriptions) == 0 {
		return failedCodingPlanQuota("MuwAPI: no active subscription for this account")
	}
	// 一般只有一个生效中的订阅;多个时优先取 active 的那条。
	sub := resp.Data.Subscriptions[0]
	for _, item := range resp.Data.Subscriptions {
		if strings.EqualFold(item.Subscription.Status, "active") {
			sub = item
			break
		}
	}
	if sub.Plan == nil {
		return failedCodingPlanQuota("MuwAPI: subscription has no plan snapshot (plan may be deleted)")
	}

	windows := muwAPIWindowsOf(sub.Plan.ResetWindows)
	states := muwAPIWindowStatesOf(sub.Subscription.WindowState)

	tiers := make([]dto.CodingPlanTier, 0, len(windows))
	for idx, w := range windows {
		if w.Limit <= 0 {
			continue // 不限量窗口:没有余量可展示
		}
		used := int64(0)
		var resetsAt *string
		isCap := false
		if st, ok := states[idx]; ok {
			used = st.CycleUsed
			switch {
			case st.NextResetAt > 0:
				s := millisToRFC3339(st.NextResetAt * 1000)
				resetsAt = &s
			case st.CycleStartAt > 0:
				// 封顶态(模型注释:next_reset_at=0 且 cycle_start_at>0):窗口长于剩余有效期,
				// 订阅内不再重置,limit 即本订阅总上限。从未武装(start/next 都是 0)不算封顶。
				isCap = true
			}
		}
		if used < 0 {
			used = 0
		}
		remaining := w.Limit - used
		if remaining < 0 {
			remaining = 0
		}
		utilization := float64(used) / float64(w.Limit) * 100
		if utilization > 100 {
			utilization = 100
		}
		// 数值保持原始 quota 计数:站点按 QuotaPerUnit + 显示币种换算(前端 formatQuota),
		// 这里自己算汇率只会跟站点设置对不上。窗口时长也一起带出去给前端做本地化名字。
		tiers = append(tiers, dto.CodingPlanTier{
			Name:        muwAPIWindowName(w),
			Utilization: utilization,
			ResetsAt:    resetsAt,
			Limit:       float64(w.Limit),
			Remaining:   float64(remaining),
			Used:        float64(used),
			WindowUnit:  strings.ToLower(strings.TrimSpace(w.Unit)),
			WindowValue: w.Value,
			QuotaUnits:  true,
			IsCap:       isCap,
		})
	}

	return &dto.CodingPlanQuota{
		Success:   true,
		Level:     sub.Plan.Title,
		Tiers:     tiers,
		QueriedAt: nowMillis(),
	}
}

func muwAPIWindowsOf(raw string) []muwAPIWindow {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var windows []muwAPIWindow
	if err := json.Unmarshal([]byte(raw), &windows); err != nil {
		return nil
	}
	return windows
}

func muwAPIWindowStatesOf(raw string) map[int]muwAPIWindowState {
	out := make(map[int]muwAPIWindowState)
	if strings.TrimSpace(raw) == "" {
		return out
	}
	var states []muwAPIWindowState
	if err := json.Unmarshal([]byte(raw), &states); err != nil {
		return out
	}
	for _, st := range states {
		out[st.Idx] = st
	}
	return out
}

// muwAPIWindowName 窗口短名 = 时长本身(hour→h / day→d / week→w / month→mo)。
func muwAPIWindowName(w muwAPIWindow) string {
	if strings.EqualFold(strings.TrimSpace(w.Unit), "period") {
		// 当期上限没有时长：前端按 window_unit 本地化成「当前计费周期上限」。
		return "period"
	}
	suffix := map[string]string{
		"hour":  "h",
		"day":   "d",
		"week":  "w",
		"month": "mo",
	}[strings.ToLower(strings.TrimSpace(w.Unit))]
	if suffix == "" {
		suffix = strings.ToLower(strings.TrimSpace(w.Unit))
	}
	if w.Value <= 0 {
		return suffix
	}
	return fmt.Sprintf("%d%s", w.Value, suffix)
}
