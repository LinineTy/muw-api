// @muw-owned
package service

// 编码套餐余量：第二批厂商（对齐 CLIProxyAPI / pi-cloud-quota 那一族的覆盖面）。
//
// 分两类：
//   - 窗口类：ollama / cline / synthetic / anthropic（Claude 订阅）/ codex（ChatGPT 订阅）/ copilot
//     —— 返回 5h / 周 / 月 之类的滚动窗口，直接映射成 dto.CodingPlanTier。
//   - 余额类：moonshot / deepseek / siliconflow / stepfun / xai / deepinfra / vercel
//     —— 按量付费的账户余额，没有窗口概念，只报一个剩余金额（dto.CodingPlanQuota.Balance）。
//
// 鉴权：默认把账户 key 当 Bearer token 用；OAuth 类厂商（codex / anthropic / copilot）
// 支持把 JSON 填进 key，形如 {"access_token":"…","account_id":"…","refresh_token":"…"}。

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
)

// 浏览器 UA：codex / copilot 的端点会拒非浏览器 UA。
const codingPlanBrowserUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36"

// ── 通用 helper ──────────────────────────────────────────────

// codingPlanGetObject GET + 2xx 校验 + 反序列化。
// 成功返回 (nil, nil)；确定性失败返回现成的失败 quota；传输层失败返回 error（瞬时）。
func codingPlanGetObject(ctx context.Context, url string, headers map[string]string, out any) (*dto.CodingPlanQuota, error) {
	statusCode, raw, err := codingPlanGet(ctx, url, func(req *http.Request) {
		for k, v := range headers {
			req.Header.Set(k, v)
		}
	})
	if err != nil {
		return nil, err
	}
	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		return failedCodingPlanQuota(fmt.Sprintf("Authentication failed (HTTP %d)", statusCode)), nil
	}
	if statusCode < 200 || statusCode >= 300 {
		return failedCodingPlanQuota(fmt.Sprintf("API error (HTTP %d): %s", statusCode, truncateStr(string(raw), 300))), nil
	}
	if err := common.Unmarshal(raw, out); err != nil {
		return failedCodingPlanQuota(fmt.Sprintf("Failed to parse response: %s (body: %s)", err.Error(), truncateStr(string(raw), 200))), nil
	}
	return nil, nil
}

// codingPlanCredential 账户 key 的两种填法：单个 token，或一段 JSON（OAuth 类厂商要多字段）。
type codingPlanCredential struct {
	Token        string `json:"token"`
	AccessToken  string `json:"access_token"`
	AccountID    string `json:"account_id"`
	RefreshToken string `json:"refresh_token"`
}

func parseCodingPlanCredential(raw string) codingPlanCredential {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "{") {
		var c codingPlanCredential
		if err := common.Unmarshal([]byte(s), &c); err == nil {
			if c.Token == "" {
				c.Token = c.AccessToken
			}
			if c.AccessToken == "" {
				c.AccessToken = c.Token
			}
			return c
		}
	}
	return codingPlanCredential{Token: s, AccessToken: s}
}

// clampPercent 把百分比夹到 [0,100]，厂商偶尔会给 100.0001 这种浮点噪声。
func clampPercent(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func rfc3339Ptr(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func stringPtrOrNil(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

// codingPlanBalanceQuota 余额类厂商的统一出口。
func codingPlanBalanceQuota(amount float64, currency string, total float64) *dto.CodingPlanQuota {
	if currency == "" {
		currency = "USD"
	}
	return &dto.CodingPlanQuota{
		Success:   true,
		Balance:   &dto.CodingPlanBalance{Amount: amount, Currency: currency, Total: total},
		Tiers:     []dto.CodingPlanTier{},
		QueriedAt: nowMillis(),
	}
}

// ── Ollama Cloud ────────────────────────────────────────────

// 端点（官方文档）：
//   GET https://ollama.com/api/usage   → limits.session.usage / limits.weekly.usage（0-1 小数，不给重置时间）
//   GET https://ollama.com/api/balance → included.session.remaining_percent（老形态）
//                                        或 included.balance_usd + allowance_usd + period（2026-08-31 后的按 token 扣费形态）
//
// 重置时刻全局对齐：session 是 5h 的整数倍（自 epoch 起算），weekly 是周一 00:00 UTC，
// 接口不给时本地推算（社区已核对 ollama/ollama#12532）。

const (
	ollamaUsageURL   = "https://ollama.com/api/usage"
	ollamaBalanceURL = "https://ollama.com/api/balance"
)

type ollamaFraction struct {
	Usage *float64 `json:"usage"`
}

type ollamaUsageResponse struct {
	Limits struct {
		Session ollamaFraction `json:"session"`
		Weekly  ollamaFraction `json:"weekly"`
	} `json:"limits"`
}

type ollamaRemainingWindow struct {
	RemainingPercent *float64 `json:"remaining_percent"`
	ResetsAt         string   `json:"resets_at"`
}

type ollamaBalanceResponse struct {
	Included struct {
		Session      ollamaRemainingWindow `json:"session"`
		Weekly       ollamaRemainingWindow `json:"weekly"`
		BalanceUSD   *float64              `json:"balance_usd"`
		AllowanceUSD *float64              `json:"allowance_usd"`
		Period       struct {
			From  string `json:"from"`
			Until string `json:"until"`
		} `json:"period"`
	} `json:"included"`
	Purchased struct {
		BalanceUSD *float64 `json:"balance_usd"`
	} `json:"purchased"`
}

func queryCodingPlanOllama(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	headers := map[string]string{"Authorization": "Bearer " + strings.TrimSpace(apiKey)}

	var usage ollamaUsageResponse
	if failed, err := codingPlanGetObject(ctx, ollamaUsageURL, headers, &usage); err != nil {
		return nil, err
	} else if failed == nil {
		if tiers := ollamaUsageTiers(&usage); len(tiers) > 0 {
			return &dto.CodingPlanQuota{Success: true, Tiers: tiers, QueriedAt: nowMillis()}, nil
		}
	}

	var bal ollamaBalanceResponse
	if failed, err := codingPlanGetObject(ctx, ollamaBalanceURL, headers, &bal); err != nil {
		return nil, err
	} else if failed != nil {
		return failed, nil
	}
	return ollamaQuotaFromBalance(&bal), nil
}

func ollamaUsageTiers(body *ollamaUsageResponse) []dto.CodingPlanTier {
	now := time.Now()
	tiers := make([]dto.CodingPlanTier, 0, 2)
	if p := body.Limits.Session.Usage; p != nil {
		tiers = append(tiers, dto.CodingPlanTier{
			Name:        CodingPlanTierFiveHour,
			Utilization: clampPercent(*p * 100),
			ResetsAt:    rfc3339Ptr(nextOllamaSessionReset(now)),
		})
	}
	if p := body.Limits.Weekly.Usage; p != nil {
		tiers = append(tiers, dto.CodingPlanTier{
			Name:        CodingPlanTierWeeklyLimit,
			Utilization: clampPercent(*p * 100),
			ResetsAt:    rfc3339Ptr(nextOllamaWeeklyReset(now)),
		})
	}
	return tiers
}

func ollamaQuotaFromBalance(body *ollamaBalanceResponse) *dto.CodingPlanQuota {
	quota := &dto.CodingPlanQuota{Success: true, Tiers: []dto.CodingPlanTier{}, QueriedAt: nowMillis()}
	inc := body.Included

	if inc.Session.RemainingPercent != nil {
		quota.Tiers = append(quota.Tiers, dto.CodingPlanTier{
			Name:        CodingPlanTierFiveHour,
			Utilization: clampPercent(remainingToUsedPercent(*inc.Session.RemainingPercent)),
			ResetsAt:    stringPtrOrNil(inc.Session.ResetsAt),
		})
	}
	if inc.Weekly.RemainingPercent != nil {
		quota.Tiers = append(quota.Tiers, dto.CodingPlanTier{
			Name:        CodingPlanTierWeeklyLimit,
			Utilization: clampPercent(remainingToUsedPercent(*inc.Weekly.RemainingPercent)),
			ResetsAt:    stringPtrOrNil(inc.Weekly.ResetsAt),
		})
	}

	// 美元额度池形态：窗口是"每月"，额度就是美元，直接把原始值也带上。
	if len(quota.Tiers) == 0 && inc.AllowanceUSD != nil && *inc.AllowanceUSD > 0 {
		remaining := 0.0
		if inc.BalanceUSD != nil {
			remaining = *inc.BalanceUSD
		}
		used := *inc.AllowanceUSD - remaining
		if used < 0 {
			used = 0
		}
		quota.Tiers = append(quota.Tiers, dto.CodingPlanTier{
			Name:        CodingPlanTierMonthlyLimit,
			Utilization: clampPercent(utilizationPercent(*inc.AllowanceUSD, remaining)),
			ResetsAt:    stringPtrOrNil(inc.Period.Until),
			Limit:       *inc.AllowanceUSD,
			Remaining:   remaining,
			Used:        used,
		})
	}

	if body.Purchased.BalanceUSD != nil && *body.Purchased.BalanceUSD > 0 {
		quota.Extra = &dto.CodingPlanExtraCredits{Purchased: *body.Purchased.BalanceUSD}
	}

	if len(quota.Tiers) == 0 && quota.Extra == nil {
		return failedCodingPlanQuota("Ollama: no quota windows in response")
	}
	return quota
}

// nextOllamaSessionReset 下一个 5h 整数倍时刻（对齐 epoch）。
func nextOllamaSessionReset(now time.Time) time.Time {
	const step = int64(5 * 3600)
	sec := now.Unix()
	return time.Unix((sec/step+1)*step, 0).UTC()
}

// nextOllamaWeeklyReset 下一个周一 00:00 UTC（epoch 是周四，先减 4 天对齐）。
func nextOllamaWeeklyReset(now time.Time) time.Time {
	const week = int64(7 * 24 * 3600)
	const offset = int64(4 * 24 * 3600)
	sec := now.Unix()
	return time.Unix(((sec-offset)/week+1)*week+offset, 0).UTC()
}

// ── ClinePass ───────────────────────────────────────────────

// 端点：GET https://api.cline.bot/api/v1/users/me/plan/usage-limits,Bearer 认证。
// 这是 Cline dashboard 自己在用的**私有接口**（不在公开 API reference 里），字段名可能随
// 前端升级漂移 —— 所以解析走"宽松匹配"：任何一层里出现 five_hour/weekly/monthly 且带
// percentUsed 就算命中；一个窗口都认不出来时返回失败并带上响应体，方便下次照着改。
const clineUsageLimitsURL = "https://api.cline.bot/api/v1/users/me/plan/usage-limits"

func queryCodingPlanCline(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	headers := map[string]string{
		"Authorization": "Bearer " + strings.TrimSpace(apiKey),
		"User-Agent":    codingPlanBrowserUA,
	}
	var body map[string]any
	if failed, err := codingPlanGetObject(ctx, clineUsageLimitsURL, headers, &body); err != nil {
		return nil, err
	} else if failed != nil {
		return failed, nil
	}
	tiers := clineTiers(body)
	if len(tiers) == 0 {
		return failedCodingPlanQuota("Cline: no quota windows recognized (dashboard API may have changed)"), nil
	}
	return &dto.CodingPlanQuota{Success: true, Tiers: tiers, QueriedAt: nowMillis()}, nil
}

func clineTiers(root map[string]any) []dto.CodingPlanTier {
	candidates := []map[string]any{root}
	for _, key := range []string{"data", "usage", "limits", "plan", "windows"} {
		if nested, ok := root[key].(map[string]any); ok {
			candidates = append(candidates, nested)
		}
	}

	found := map[string]dto.CodingPlanTier{}
	for _, m := range candidates {
		for rawKey, value := range m {
			name, ok := clineWindowName(rawKey)
			if !ok {
				continue
			}
			if _, done := found[name]; done {
				continue
			}
			obj, ok := value.(map[string]any)
			if !ok {
				continue
			}
			used, ok := firstNumberField(obj, "percentUsed", "percent_used", "usedPercent", "used_percent", "utilization")
			if !ok {
				continue
			}
			found[name] = dto.CodingPlanTier{
				Name:        name,
				Utilization: clampPercent(used),
				ResetsAt:    firstStringField(obj, "resetsAt", "resets_at", "resetAt"),
			}
		}
	}

	tiers := make([]dto.CodingPlanTier, 0, len(found))
	for _, name := range []string{CodingPlanTierFiveHour, CodingPlanTierWeeklyLimit, CodingPlanTierMonthlyLimit} {
		if tier, ok := found[name]; ok {
			tiers = append(tiers, tier)
		}
	}
	return tiers
}

func clineWindowName(raw string) (string, bool) {
	key := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(raw))
	switch key {
	case "fivehour", "fivehourwindow", "session":
		return CodingPlanTierFiveHour, true
	case "weekly", "weeklylimit", "weeklywindow", "week":
		return CodingPlanTierWeeklyLimit, true
	case "monthly", "monthlylimit", "monthlywindow", "month":
		return CodingPlanTierMonthlyLimit, true
	}
	return "", false
}

func firstNumberField(obj map[string]any, keys ...string) (float64, bool) {
	for _, key := range keys {
		value, ok := obj[key]
		if !ok {
			continue
		}
		switch v := value.(type) {
		case float64:
			return v, true
		case int64:
			return float64(v), true
		}
	}
	return 0, false
}

func firstStringField(obj map[string]any, keys ...string) *string {
	for _, key := range keys {
		if value, ok := obj[key].(string); ok && strings.TrimSpace(value) != "" {
			s := value
			return &s
		}
	}
	return nil
}

// ── Synthetic ───────────────────────────────────────────────

// 端点：GET https://api.synthetic.new/v2/quotas,Bearer 认证。
// 只有一条 5 小时滚动窗口，单位是"请求次数"。
const syntheticQuotasURL = "https://api.synthetic.new/v2/quotas"

type syntheticQuotaResponse struct {
	RollingFiveHourLimit struct {
		Max        *float64 `json:"max"`
		Remaining  *float64 `json:"remaining"`
		NextTickAt string   `json:"nextTickAt"`
	} `json:"rollingFiveHourLimit"`
}

func queryCodingPlanSynthetic(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	var body syntheticQuotaResponse
	if failed, err := codingPlanGetObject(ctx, syntheticQuotasURL, map[string]string{
		"Authorization": "Bearer " + strings.TrimSpace(apiKey),
	}, &body); err != nil {
		return nil, err
	} else if failed != nil {
		return failed, nil
	}
	rl := body.RollingFiveHourLimit
	if rl.Max == nil || rl.Remaining == nil || *rl.Max <= 0 {
		return failedCodingPlanQuota("Synthetic: unexpected quotas response"), nil
	}
	used := *rl.Max - *rl.Remaining
	if used < 0 {
		used = 0
	}
	return &dto.CodingPlanQuota{
		Success: true,
		Tiers: []dto.CodingPlanTier{{
			Name:        CodingPlanTierFiveHour,
			Utilization: clampPercent(utilizationPercent(*rl.Max, *rl.Remaining)),
			ResetsAt:    stringPtrOrNil(rl.NextTickAt),
			Limit:       *rl.Max,
			Remaining:   *rl.Remaining,
			Used:        used,
		}},
		QueriedAt: nowMillis(),
	}, nil
}

// ── Anthropic（Claude 订阅） ─────────────────────────────────

// 端点：GET https://api.anthropic.com/api/oauth/usage
//
//	Authorization: Bearer <OAuth access token>
//	anthropic-beta: oauth-2025-04-20
//
// 注意：普通 API key（sk-ant-…）没有订阅余量接口 —— 直接给明确报错，别让它显示成"解析失败"。
const anthropicUsageURL = "https://api.anthropic.com/api/oauth/usage"

type anthropicWindow struct {
	Utilization *float64 `json:"utilization"`
	UsedPercent *float64 `json:"used_percent"`
	ResetsAt    string   `json:"resets_at"`
}

type anthropicUsageResponse struct {
	FiveHour anthropicWindow `json:"five_hour"`
	SevenDay anthropicWindow `json:"seven_day"`
}

func queryCodingPlanAnthropic(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	cred := parseCodingPlanCredential(apiKey)
	if strings.HasPrefix(cred.Token, "sk-ant-") {
		return failedCodingPlanQuota("Anthropic: API key has no subscription usage; fill an OAuth access token instead"), nil
	}
	var body anthropicUsageResponse
	if failed, err := codingPlanGetObject(ctx, anthropicUsageURL, map[string]string{
		"Authorization":  "Bearer " + cred.Token,
		"anthropic-beta": "oauth-2025-04-20",
	}, &body); err != nil {
		return nil, err
	} else if failed != nil {
		return failed, nil
	}

	tiers := make([]dto.CodingPlanTier, 0, 2)
	add := func(win anthropicWindow, name string) {
		percent := 0.0
		switch {
		case win.Utilization != nil:
			percent = *win.Utilization
			if percent <= 1 {
				percent *= 100
			}
		case win.UsedPercent != nil:
			percent = *win.UsedPercent
		default:
			return
		}
		tiers = append(tiers, dto.CodingPlanTier{
			Name:        name,
			Utilization: clampPercent(percent),
			ResetsAt:    stringPtrOrNil(win.ResetsAt),
		})
	}
	add(body.FiveHour, CodingPlanTierFiveHour)
	add(body.SevenDay, CodingPlanTierWeeklyLimit)
	if len(tiers) == 0 {
		return failedCodingPlanQuota("Anthropic: no quota windows in response"), nil
	}
	return &dto.CodingPlanQuota{Success: true, Tiers: tiers, QueriedAt: nowMillis()}, nil
}

// ── OpenAI Codex（ChatGPT 订阅） ────────────────────────────

// 端点：GET https://chatgpt.com/backend-api/wham/usage
//
//	Authorization: Bearer <access_token>
//	ChatGPT-Account-Id: <account id>（多账号时必需）
//
// access_token 短命（小时级）。key 里填 JSON 带 refresh_token 时，401/403 会自动换一次新
// token 并在内存里缓存 10 分钟（不落盘、不改账户 key）。
const (
	codexUsageURL    = "https://chatgpt.com/backend-api/wham/usage"
	codexRefreshURL  = "https://auth.openai.com/oauth/token"
	codexOAuthClient = "app_EMoamEEZ73f0CkXaXp7hrann"
	codexTokenTTL    = 10 * time.Minute
)

type codexWindow struct {
	UsedPercent *float64 `json:"used_percent"`
	Used        *float64 `json:"used"`
	Limit       *float64 `json:"limit"`
	Total       *float64 `json:"total"`
	ResetAt     string   `json:"reset_at"`
	ResetsAt    string   `json:"resets_at"`
}

type codexRateLimit struct {
	PrimaryWindow   *codexWindow `json:"primary_window"`
	SecondaryWindow *codexWindow `json:"secondary_window"`
	Primary         *codexWindow `json:"primary"`
	Secondary       *codexWindow `json:"secondary"`
	FiveHour        *codexWindow `json:"five_hour"`
	Weekly          *codexWindow `json:"weekly"`
}

type codexUsageResponse struct {
	RateLimit  codexRateLimit `json:"rate_limit"`
	RateLimits codexRateLimit `json:"rate_limits"`
}

type codexCachedToken struct {
	access    string
	expiresAt time.Time
}

var codexTokenCache sync.Map // refresh_token → codexCachedToken

func queryCodingPlanCodex(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	cred := parseCodingPlanCredential(apiKey)
	if cred.Token == "" {
		return failedCodingPlanQuota("Codex: empty credential"), nil
	}

	quota, needRefresh, err := codexFetchUsage(ctx, cred.Token, cred.AccountID)
	if err != nil {
		return nil, err
	}
	if quota != nil && needRefresh && cred.RefreshToken != "" {
		access, refreshErr := codexRefreshAccessToken(ctx, cred.RefreshToken)
		if refreshErr == nil {
			quota, _, err = codexFetchUsage(ctx, access, cred.AccountID)
			if err != nil {
				return nil, err
			}
		}
	}
	if quota == nil {
		return failedCodingPlanQuota("Codex: no quota windows in response"), nil
	}
	return quota, nil
}

// codexFetchUsage 返回 (quota, needRefresh, error)：quota 为 nil 表示鉴权失败且可尝试刷新。
func codexFetchUsage(ctx context.Context, accessToken, accountID string) (*dto.CodingPlanQuota, bool, error) {
	headers := map[string]string{
		"Authorization": "Bearer " + accessToken,
		"Origin":        "https://chatgpt.com",
		"Referer":       "https://chatgpt.com/",
		"User-Agent":    codingPlanBrowserUA,
	}
	if accountID = strings.TrimSpace(accountID); accountID != "" {
		headers["ChatGPT-Account-Id"] = accountID
	}

	var body codexUsageResponse
	failed, err := codingPlanGetObject(ctx, codexUsageURL, headers, &body)
	if err != nil {
		return nil, false, err
	}
	if failed != nil {
		authFailed := strings.HasPrefix(failed.Error, "Authentication failed")
		return nil, authFailed, nil
	}

	rl := body.RateLimit
	if rl.PrimaryWindow == nil && rl.SecondaryWindow == nil {
		rl = body.RateLimits
	}
	primary := rl.PrimaryWindow
	if primary == nil {
		primary = rl.Primary
	}
	if primary == nil {
		primary = rl.FiveHour
	}
	secondary := rl.SecondaryWindow
	if secondary == nil {
		secondary = rl.Secondary
	}
	if secondary == nil {
		secondary = rl.Weekly
	}

	tiers := make([]dto.CodingPlanTier, 0, 2)
	if tier, ok := codexWindowTier(primary, CodingPlanTierFiveHour); ok {
		tiers = append(tiers, tier)
	}
	if tier, ok := codexWindowTier(secondary, CodingPlanTierWeeklyLimit); ok {
		tiers = append(tiers, tier)
	}
	if len(tiers) == 0 {
		return nil, false, nil
	}
	return &dto.CodingPlanQuota{Success: true, Tiers: tiers, QueriedAt: nowMillis()}, false, nil
}

func codexWindowTier(win *codexWindow, name string) (dto.CodingPlanTier, bool) {
	if win == nil {
		return dto.CodingPlanTier{}, false
	}
	percent := 0.0
	hasPercent := false
	if win.UsedPercent != nil {
		percent = *win.UsedPercent
		hasPercent = true
	} else if win.Used != nil {
		limit := 0.0
		if win.Limit != nil {
			limit = *win.Limit
		} else if win.Total != nil {
			limit = *win.Total
		}
		if limit > 0 {
			percent = utilizationPercent(limit, limit-*win.Used)
			hasPercent = true
		}
	}
	if !hasPercent {
		return dto.CodingPlanTier{}, false
	}
	tier := dto.CodingPlanTier{
		Name:        name,
		Utilization: clampPercent(percent),
		ResetsAt:    stringPtrOrNil(win.ResetAt),
	}
	if tier.ResetsAt == nil {
		tier.ResetsAt = stringPtrOrNil(win.ResetsAt)
	}
	return tier, true
}

func codexRefreshAccessToken(ctx context.Context, refreshToken string) (string, error) {
	if cached, ok := codexTokenCache.Load(refreshToken); ok {
		if token, ok := cached.(codexCachedToken); ok && time.Now().Before(token.expiresAt) {
			return token.access, nil
		}
	}

	payload, err := common.Marshal(map[string]string{
		"grant_type":    "refresh_token",
		"client_id":     codexOAuthClient,
		"refresh_token": refreshToken,
	})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, codingPlanHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, codexRefreshURL, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := GetHttpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var body struct {
		AccessToken string `json:"access_token"`
	}
	if err := common.DecodeJson(resp.Body, &body); err != nil || body.AccessToken == "" {
		return "", fmt.Errorf("codex token refresh failed (HTTP %d)", resp.StatusCode)
	}
	codexTokenCache.Store(refreshToken, codexCachedToken{access: body.AccessToken, expiresAt: time.Now().Add(codexTokenTTL)})
	return body.AccessToken, nil
}

// ── GitHub Copilot ──────────────────────────────────────────

// 端点：GET https://api.github.com/copilot_internal/user（GitHub token）
// 401 时用 /copilot_internal/v2/token 换短命 Copilot token 再试一次。
// 只取 premium_interactions → chat → completions 里第一个可用快照（月度窗口）。
const (
	copilotUserURL     = "https://api.github.com/copilot_internal/user"
	copilotExchangeURL = "https://api.github.com/copilot_internal/v2/token"
)

type copilotSnapshot struct {
	Entitlement    *float64 `json:"entitlement"`
	Remaining      *float64 `json:"remaining"`
	QuotaRemaining *float64 `json:"quota_remaining"`
	Unlimited      bool     `json:"unlimited"`
}

type copilotUserResponse struct {
	QuotaResetDateUTC string                     `json:"quota_reset_date_utc"`
	QuotaSnapshots    map[string]copilotSnapshot `json:"quota_snapshots"`
}

func queryCodingPlanCopilot(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	cred := parseCodingPlanCredential(apiKey)
	token := strings.TrimSpace(cred.Token)
	if token == "" {
		return failedCodingPlanQuota("Copilot: empty credential"), nil
	}

	quota, authFailed, err := copilotFetchUser(ctx, token)
	if err != nil {
		return nil, err
	}
	if authFailed {
		exchanged, exErr := copilotExchangeToken(ctx, token)
		if exErr != nil {
			return failedCodingPlanQuota("Copilot: token exchange failed"), nil
		}
		quota, _, err = copilotFetchUser(ctx, exchanged)
		if err != nil {
			return nil, err
		}
	}
	if quota == nil {
		return failedCodingPlanQuota("Copilot: no premium quota snapshot in response"), nil
	}
	return quota, nil
}

func copilotFetchUser(ctx context.Context, token string) (*dto.CodingPlanQuota, bool, error) {
	var body copilotUserResponse
	failed, err := codingPlanGetObject(ctx, copilotUserURL, map[string]string{
		"Authorization": "Bearer " + token,
		"Accept":        "application/vnd.github+json",
		"User-Agent":    codingPlanBrowserUA,
	}, &body)
	if err != nil {
		return nil, false, err
	}
	if failed != nil {
		return nil, strings.HasPrefix(failed.Error, "Authentication failed"), nil
	}

	for _, key := range []string{"premium_interactions", "chat", "completions"} {
		snap, ok := body.QuotaSnapshots[key]
		if !ok || snap.Unlimited || snap.Entitlement == nil || *snap.Entitlement <= 0 {
			continue
		}
		remaining := 0.0
		switch {
		case snap.Remaining != nil:
			remaining = *snap.Remaining
		case snap.QuotaRemaining != nil:
			remaining = *snap.QuotaRemaining
		default:
			continue
		}
		used := *snap.Entitlement - remaining
		if used < 0 {
			used = 0
		}
		return &dto.CodingPlanQuota{
			Success: true,
			Level:   key,
			Tiers: []dto.CodingPlanTier{{
				Name:        CodingPlanTierMonthlyLimit,
				Utilization: clampPercent(utilizationPercent(*snap.Entitlement, remaining)),
				ResetsAt:    stringPtrOrNil(body.QuotaResetDateUTC),
				Limit:       *snap.Entitlement,
				Remaining:   remaining,
				Used:        used,
			}},
			QueriedAt: nowMillis(),
		}, false, nil
	}
	return nil, false, nil
}

func copilotExchangeToken(ctx context.Context, githubToken string) (string, error) {
	var body struct {
		Token string `json:"token"`
	}
	failed, err := codingPlanGetObject(ctx, copilotExchangeURL, map[string]string{
		"Authorization": "Bearer " + githubToken,
		"User-Agent":    codingPlanBrowserUA,
	}, &body)
	if err != nil {
		return "", err
	}
	if failed != nil {
		return "", fmt.Errorf("%s", failed.Error)
	}
	if body.Token == "" {
		return "", fmt.Errorf("empty copilot token")
	}
	return body.Token, nil
}

// ── 余额类厂商（按量付费，没有窗口） ────────────────────────

// 每个厂商一个端点 + 一个字段路径；金额单位随账户币种（DeepSeek 会给 CNY/USD）。

type moonshotBalanceResponse struct {
	Data struct {
		AvailableBalance *float64 `json:"available_balance"`
	} `json:"data"`
}

func queryCodingPlanMoonshot(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	// 国内站优先，未开通再试国际站。
	for _, host := range []string{"https://api.moonshot.cn", "https://api.moonshot.ai"} {
		var body moonshotBalanceResponse
		failed, err := codingPlanGetObject(ctx, host+"/v1/users/me/balance", map[string]string{
			"Authorization": "Bearer " + strings.TrimSpace(apiKey),
		}, &body)
		if err != nil {
			return nil, err
		}
		if failed != nil {
			if strings.HasPrefix(failed.Error, "Authentication failed") {
				return failed, nil
			}
			continue
		}
		if body.Data.AvailableBalance == nil {
			continue
		}
		currency := "CNY"
		if strings.Contains(host, ".ai") {
			currency = "USD"
		}
		return codingPlanBalanceQuota(*body.Data.AvailableBalance, currency, 0), nil
	}
	return failedCodingPlanQuota("Moonshot: unexpected balance response"), nil
}

type deepseekBalanceResponse struct {
	BalanceInfos []struct {
		Currency     string   `json:"currency"`
		TotalBalance *float64 `json:"total_balance"`
	} `json:"balance_infos"`
}

func queryCodingPlanDeepSeek(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	var body deepseekBalanceResponse
	if failed, err := codingPlanGetObject(ctx, "https://api.deepseek.com/user/balance", map[string]string{
		"Authorization": "Bearer " + strings.TrimSpace(apiKey),
	}, &body); err != nil {
		return nil, err
	} else if failed != nil {
		return failed, nil
	}
	if len(body.BalanceInfos) == 0 || body.BalanceInfos[0].TotalBalance == nil {
		return failedCodingPlanQuota("DeepSeek: unexpected balance response"), nil
	}
	info := body.BalanceInfos[0]
	return codingPlanBalanceQuota(*info.TotalBalance, info.Currency, 0), nil
}

type siliconflowUserInfoResponse struct {
	Data struct {
		TotalBalance *float64 `json:"totalBalance"`
		Balance      *float64 `json:"balance"`
	} `json:"data"`
}

func queryCodingPlanSiliconFlow(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	for _, item := range []struct {
		host     string
		currency string
	}{
		{"https://api.siliconflow.cn", "CNY"},
		{"https://api.siliconflow.com", "USD"},
	} {
		var body siliconflowUserInfoResponse
		failed, err := codingPlanGetObject(ctx, item.host+"/v1/user/info", map[string]string{
			"Authorization": "Bearer " + strings.TrimSpace(apiKey),
		}, &body)
		if err != nil {
			return nil, err
		}
		if failed != nil {
			if strings.HasPrefix(failed.Error, "Authentication failed") {
				return failed, nil
			}
			continue
		}
		amount := body.Data.TotalBalance
		if amount == nil {
			amount = body.Data.Balance
		}
		if amount == nil {
			continue
		}
		return codingPlanBalanceQuota(*amount, item.currency, 0), nil
	}
	return failedCodingPlanQuota("SiliconFlow: unexpected balance response"), nil
}

type stepfunAccountsResponse struct {
	Accounts []struct {
		Balance  *float64 `json:"balance"`
		Remain   *float64 `json:"remain"`
		Currency string   `json:"currency"`
	} `json:"accounts"`
	Balance *float64 `json:"balance"`
}

func queryCodingPlanStepFun(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	var body stepfunAccountsResponse
	if failed, err := codingPlanGetObject(ctx, "https://api.stepfun.com/v1/accounts", map[string]string{
		"Authorization": "Bearer " + strings.TrimSpace(apiKey),
	}, &body); err != nil {
		return nil, err
	} else if failed != nil {
		return failed, nil
	}
	if len(body.Accounts) > 0 {
		account := body.Accounts[0]
		amount := account.Balance
		if amount == nil {
			amount = account.Remain
		}
		if amount != nil {
			return codingPlanBalanceQuota(*amount, account.Currency, 0), nil
		}
	}
	if body.Balance != nil {
		return codingPlanBalanceQuota(*body.Balance, "USD", 0), nil
	}
	return failedCodingPlanQuota("StepFun: unexpected balance response"), nil
}

type xaiCreditsResponse struct {
	APIKey struct {
		CreditGrants struct {
			Remaining *float64 `json:"remaining"`
			Granted   *float64 `json:"granted"`
		} `json:"credit_grants"`
		CreditRemaining *float64 `json:"credit_remaining"`
	} `json:"api_key"`
}

func queryCodingPlanXAI(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	var body xaiCreditsResponse
	if failed, err := codingPlanGetObject(ctx, "https://api.x.ai/v1/api-key", map[string]string{
		"Authorization": "Bearer " + strings.TrimSpace(apiKey),
	}, &body); err != nil {
		return nil, err
	} else if failed != nil {
		return failed, nil
	}
	remaining := body.APIKey.CreditGrants.Remaining
	if remaining == nil {
		remaining = body.APIKey.CreditRemaining
	}
	if remaining == nil {
		return failedCodingPlanQuota("xAI: unexpected credits response"), nil
	}
	total := 0.0
	if body.APIKey.CreditGrants.Granted != nil {
		total = *body.APIKey.CreditGrants.Granted
	}
	return codingPlanBalanceQuota(*remaining, "USD", total), nil
}

type deepinfraChecklistResponse struct {
	StripeBalance *float64 `json:"stripe_balance"`
}

func queryCodingPlanDeepInfra(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	var body deepinfraChecklistResponse
	if failed, err := codingPlanGetObject(ctx, "https://api.deepinfra.com/payment/checklist?compute_owed=true", map[string]string{
		"Authorization": "Bearer " + strings.TrimSpace(apiKey),
	}, &body); err != nil {
		return nil, err
	} else if failed != nil {
		return failed, nil
	}
	if body.StripeBalance == nil {
		return failedCodingPlanQuota("DeepInfra: unexpected balance response"), nil
	}
	// stripe_balance 为正表示欠费，预付款是负数。
	return codingPlanBalanceQuota(-*body.StripeBalance, "USD", 0), nil
}

type vercelCreditsResponse struct {
	Balance *float64 `json:"balance"`
}

func queryCodingPlanVercel(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	var body vercelCreditsResponse
	if failed, err := codingPlanGetObject(ctx, "https://ai-gateway.vercel.sh/v1/credits", map[string]string{
		"Authorization": "Bearer " + strings.TrimSpace(apiKey),
	}, &body); err != nil {
		return nil, err
	} else if failed != nil {
		return failed, nil
	}
	if body.Balance == nil {
		return failedCodingPlanQuota("Vercel AI Gateway: unexpected credits response"), nil
	}
	return codingPlanBalanceQuota(*body.Balance, "USD", 0), nil
}
