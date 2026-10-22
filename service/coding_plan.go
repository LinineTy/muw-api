package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
)

// ── 编码套餐厂商 ──────────────────────────────────────────────

// CodingPlanProvider 编码套餐余量查询的厂商标识。
type CodingPlanProvider string

const (
	CodingPlanProviderZhipu      CodingPlanProvider = "zhipu"      // 国内站 open.bigmodel.cn
	CodingPlanProviderZhipuEn    CodingPlanProvider = "zhipu_en"   // 国际站 api.z.ai
	CodingPlanProviderKimi       CodingPlanProvider = "kimi"       // Kimi For Coding
	CodingPlanProviderMiniMax    CodingPlanProvider = "minimax"    // MiniMax 国内 api.minimaxi.com
	CodingPlanProviderMiniMaxEn  CodingPlanProvider = "minimax_en" // MiniMax 国际 api.minimax.io
	CodingPlanProviderOpenRouter CodingPlanProvider = "openrouter" // 火山方舟(需 AK/SK 签名,暂未实现)
	// CodingPlanProviderCommandCode Command Code(commandcode.ai)。GOAT/Pro/Max 等订阅套餐
	// 按 credits 计费,三档窗口 = 任意 5 小时 / 任意 7 天 / 每月。
	CodingPlanProviderCommandCode CodingPlanProvider = "commandcode"
	// ── 第二批(对齐 CLIProxyAPI / pi-cloud-quota 那一族的覆盖面) ──
	// 窗口类:厂商返回 5h / 周 / 月 等滚动窗口。余额类不在这里 —— 余额统一走
	// 「账户更新余额」通道（accounts.balance / 账户列表余额列，见 controller/channel-billing.go）。
	CodingPlanProviderOllama    CodingPlanProvider = "ollama"    // Ollama Cloud(官方文档接口)
	CodingPlanProviderCline     CodingPlanProvider = "cline"     // ClinePass(dashboard 私有接口)
	CodingPlanProviderSynthetic CodingPlanProvider = "synthetic" // Synthetic(5h 请求数)
	CodingPlanProviderAnthropic CodingPlanProvider = "anthropic" // Claude 订阅,要 OAuth token
	CodingPlanProviderCodex     CodingPlanProvider = "codex"     // ChatGPT 订阅(Codex),要 OAuth token
	CodingPlanProviderCopilot   CodingPlanProvider = "copilot"   // GitHub Copilot(GitHub token)
	// CodingPlanProviderOpenDesign OpenDesign Cloud 的 Design/Go 套餐。额度接口走云账号
	// 会话(不是 sk- 模型 key)，所以 key 字段填 `<session token>|<workspace id>`。
	CodingPlanProviderOpenDesign CodingPlanProvider = "opendesign"
	// CodingPlanProviderMuwAPI = 自家站(muw-api)。唯一的「非厂商」provider:域名随部署而变,
	// 由调用方把账户的 base_url 传进来;额度来自订阅的动态窗口(/api/subscription/self)。
	CodingPlanProviderMuwAPI CodingPlanProvider = "muwapi"
	// CodingPlanProviderDisabled 显式关闭余量监控的自定义渠道(手动/自定义模式默认值):
	// 即使 base_url 是套餐端点也不再自动绑定/探测,彻底不做监控。
	CodingPlanProviderDisabled CodingPlanProvider = "none"
)

// tier 名称:窗口标识,前端据此展示。
const (
	CodingPlanTierFiveHour     = "five_hour"
	CodingPlanTierWeeklyLimit  = "weekly_limit"
	CodingPlanTierMonthlyLimit = "monthly_limit"
	CodingPlanTierDailyLimit   = "daily_limit"
	// CodingPlanTierCustom 认不出时长的窗口(厂商新加的窗口档);前端按名字回退显示。
	CodingPlanTierCustom = "custom_limit"
)

var knownCodingPlanProviders = map[CodingPlanProvider]struct{}{
	CodingPlanProviderZhipu:       {},
	CodingPlanProviderZhipuEn:     {},
	CodingPlanProviderKimi:        {},
	CodingPlanProviderMiniMax:     {},
	CodingPlanProviderMiniMaxEn:   {},
	CodingPlanProviderOpenRouter:  {},
	CodingPlanProviderCommandCode: {},
	CodingPlanProviderOllama:      {},
	CodingPlanProviderCline:       {},
	CodingPlanProviderSynthetic:   {},
	CodingPlanProviderAnthropic:   {},
	CodingPlanProviderCodex:       {},
	CodingPlanProviderCopilot:     {},
	CodingPlanProviderOpenDesign:  {},
	CodingPlanProviderMuwAPI:      {},
}

// IsKnownCodingPlanProvider 判断 provider 是否在已知厂商集合内。
func IsKnownCodingPlanProvider(provider string) bool {
	_, ok := knownCodingPlanProviders[CodingPlanProvider(strings.TrimSpace(provider))]
	return ok
}

// ResolveAccountCodingPlanProvider 账户版套餐厂商解析（凭证与渠道解耦后配置在
// 账户上），优先级与渠道版一致：显式 provider > base_url 探测 > 类型映射。
func ResolveAccountCodingPlanProvider(account *model.Account) (CodingPlanProvider, error) {
	// 只认显式配置（账户上的「开监控 + 厂商」），不做 base_url/渠道类型猜测——余量查询
	// 地址永远是所选厂商的官方地址，绝不从 base_url 反推（中转地址打官方接口必失败）。
	if account.CodingPlanProvider == nil {
		return "", errors.New("coding plan quota is not enabled for this account (set coding_plan_provider)")
	}
	p := strings.TrimSpace(*account.CodingPlanProvider)
	if p == string(CodingPlanProviderDisabled) {
		return "", errors.New("coding plan monitoring is disabled for this account")
	}
	if p == "" {
		return "", errors.New("coding plan quota is not enabled for this account (set coding_plan_provider)")
	}
	if !IsKnownCodingPlanProvider(p) {
		return "", fmt.Errorf("unsupported coding plan provider: %s", p)
	}
	return CodingPlanProvider(p), nil
}

// ── 编码套餐自动启停(按余量)────────────────────────────────────

// 自动禁用/恢复写进渠道 other_info.status_reason 的原因标记,恢复只认本任务禁用过
// 的渠道(status_reason == CodingPlanExhaustedReason),不碰手动禁用与 relay 错误禁用。
const (
	CodingPlanExhaustedReason = "coding plan quota exhausted"
	CodingPlanRecoveredReason = "coding plan quota recovered"

	codingPlanAutoControlDefaultDisableThreshold = 98 // 用量 ≥ 该值(%)禁用
	codingPlanAutoControlDefaultEnableThreshold  = 90 // 用量 < 该值(%)恢复
)

// CodingPlanAutoControlAction 单渠道本轮自动启停处置。
type CodingPlanAutoControlAction int

const (
	CodingPlanAutoControlNone CodingPlanAutoControlAction = iota
	CodingPlanAutoControlDisable
	CodingPlanAutoControlEnable
)

// CodingPlanEffectiveUtilization 计算编码套餐的有效已用百分比 = 各窗口 tier 的最大值
// (任一窗口近耗尽即计划不可用),clamp 到 [0,100]。以下情况返回负值,调用方应视为不可信、
// 本轮不做任何处置:quota 为空、查询确定性失败(Success=false)、或**本次没产出任何窗口**。
// 判据是「有没有窗口」,不是「厂商是不是余额型」:CommandCode 同样按 credits 计费,但它在
// adapter 里拿套餐月额度当分母换算出 5h / 周 / 月三档(parseCommandCodeTiers),照常参与计算。
// 只有「上游只给余额、我们手里没有分母」的厂商(DeepSeek / Moonshot / SiliconFlow 等)
// 才会落到这个分支 —— 把它们当「0% 已用」会让自动启停去"恢复"被额度停用过的渠道。
// 要让这类厂商也参与自动启停,应在各自 adapter 里补分母换算(像 CommandCode 那样),不要在这里猜。
func CodingPlanEffectiveUtilization(quota *dto.CodingPlanQuota) float64 {
	if quota == nil || !quota.Success || len(quota.Tiers) == 0 {
		return -1
	}
	var max float64
	for _, tier := range quota.Tiers {
		if tier.Utilization > max {
			max = tier.Utilization
		}
	}
	if max < 0 {
		return 0
	}
	if max > 100 {
		return 100
	}
	return max
}

// CodingPlanAccountAutoControlThresholds 账户版阈值读取（凭证与渠道解耦后配置在
// 账户上），默认值与钳制规则与渠道版一致。
func CodingPlanAccountAutoControlThresholds(account *model.Account) (disable, enable int) {
	disable = codingPlanAutoControlDefaultDisableThreshold
	if account != nil && account.CodingPlanDisableThreshold != nil {
		if v := *account.CodingPlanDisableThreshold; v >= 1 && v <= 100 {
			disable = v
		}
	}
	enable = codingPlanAutoControlDefaultEnableThreshold
	if account != nil && account.CodingPlanEnableThreshold != nil {
		if v := *account.CodingPlanEnableThreshold; v >= 0 && v < disable {
			enable = v
		}
	}
	if enable >= disable {
		enable = disable - 1
		if enable < 0 {
			enable = 0
		}
	}
	return disable, enable
}

// decideCodingPlanAutoControl 判定单个渠道本轮应执行的自动启停动作。
//   - Enabled 且有效用量 ≥ 禁用阈值 → 禁用;
//   - AutoDisabled 且确由本任务禁用(status_reason == CodingPlanExhaustedReason)
//     且有效用量 < 恢复阈值 → 恢复;
//   - 其余(手动禁用、其它原因自动禁用、用量未达阈值)一律不动。
//
// utilization < 0(查询不可信)直接返回 None。
func decideCodingPlanAutoControl(status int, statusReason string, utilization float64, disableThreshold, enableThreshold int) CodingPlanAutoControlAction {
	if utilization < 0 {
		return CodingPlanAutoControlNone
	}
	switch status {
	case common.ChannelStatusEnabled:
		if utilization >= float64(disableThreshold) {
			return CodingPlanAutoControlDisable
		}
	case common.ChannelStatusAutoDisabled:
		if statusReason == CodingPlanExhaustedReason && utilization < float64(enableThreshold) {
			return CodingPlanAutoControlEnable
		}
	}
	return CodingPlanAutoControlNone
}

// ── 查询入口 ─────────────────────────────────────────────────

const codingPlanHTTPTimeout = 15 * time.Second

// QueryCodingPlanQuota 查询编码套餐余量。
// 确定性失败(未知厂商/鉴权失败/非 2xx/业务错误/解析失败)返回 success=false 的 quota;
// 瞬时传输失败(网络/超时/读体中断)返回 error,调用方按瞬时处理。
//
// baseURL 只给 muwapi(自家站)用:那家的域名就是部署地址,不可能内置;其余厂商的官方
// 域名写在各自 adapter 里,这个参数被忽略。
func QueryCodingPlanQuota(ctx context.Context, provider CodingPlanProvider, apiKey, baseURL string) (*dto.CodingPlanQuota, error) {
	if !IsKnownCodingPlanProvider(string(provider)) {
		return failedCodingPlanQuota("Unknown coding plan provider"), nil
	}
	switch provider {
	case CodingPlanProviderZhipu, CodingPlanProviderZhipuEn:
		return queryCodingPlanZhipu(ctx, provider, apiKey)
	case CodingPlanProviderKimi:
		return queryCodingPlanKimi(ctx, apiKey)
	case CodingPlanProviderOpenRouter:
		return queryCodingPlanOpenRouter(ctx, apiKey)
	case CodingPlanProviderMiniMax, CodingPlanProviderMiniMaxEn:
		return queryCodingPlanMiniMax(ctx, provider, apiKey)
	case CodingPlanProviderCommandCode:
		return queryCodingPlanCommandCode(ctx, apiKey)
	case CodingPlanProviderOllama:
		return queryCodingPlanOllama(ctx, apiKey)
	case CodingPlanProviderCline:
		return queryCodingPlanCline(ctx, apiKey)
	case CodingPlanProviderSynthetic:
		return queryCodingPlanSynthetic(ctx, apiKey)
	case CodingPlanProviderAnthropic:
		return queryCodingPlanAnthropic(ctx, apiKey)
	case CodingPlanProviderCodex:
		return queryCodingPlanCodex(ctx, apiKey)
	case CodingPlanProviderCopilot:
		return queryCodingPlanCopilot(ctx, apiKey)
	case CodingPlanProviderOpenDesign:
		return queryCodingPlanOpenDesign(ctx, apiKey)
	case CodingPlanProviderMuwAPI:
		return queryCodingPlanMuwAPI(ctx, apiKey, baseURL)
	}
	return failedCodingPlanQuota("Unsupported coding plan provider"), nil
}

// codingPlanGet 发起 GET 并读取完整响应体。
// 读体失败(超时/连接中断)是瞬时 → 返回 error;拿到完整响应体后解析失败才是确定性。
func codingPlanGet(ctx context.Context, url string, setHeaders func(*http.Request)) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, codingPlanHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if setHeaders != nil {
		setHeaders(req)
	}
	resp, err := GetHttpClient().Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

// ── 通用 helper ──────────────────────────────────────────────

func failedCodingPlanQuota(msg string) *dto.CodingPlanQuota {
	return &dto.CodingPlanQuota{Success: false, Error: msg, QueriedAt: time.Now().UnixMilli()}
}

func nowMillis() int64 {
	return time.Now().UnixMilli()
}

func millisToRFC3339(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func orDefault(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

// ── 智谱 GLM Coding Plan ─────────────────────────────────────
//
// 端点: GET {host}/api/monitor/usage/quota/limit,国内站 open.bigmodel.cn 与国际站
// api.z.ai 共用同一 path。认证: Authorization: <api_key>,智谱不加 Bearer 前缀。
// 响应: {success, data:{level, limits:[{type, percentage, nextResetTime, unit, number}]}},
// 业务错误走 HTTP 200 + success:false。
// 参考实现: cc-switch services_coding_plan.rs + z.ai 官方 @z_ai/coding-helper。

type zhipuQuotaResponse struct {
	Success bool            `json:"success"`
	Msg     string          `json:"msg"`
	Data    *zhipuQuotaData `json:"data"`
}

type zhipuQuotaData struct {
	Level  string           `json:"level"`
	Limits []zhipuLimitItem `json:"limits"`
}

type zhipuLimitItem struct {
	Type          string          `json:"type"`
	Percentage    json.RawMessage `json:"percentage"`
	NextResetTime json.RawMessage `json:"nextResetTime"`
	Unit          json.RawMessage `json:"unit"`
	Number        json.RawMessage `json:"number"`
}

// zhipuWindow 智谱 TOKENS_LIMIT 条目按 unit 字段的显式窗口分类。
type zhipuWindow int

const (
	zhipuWindowUnknown zhipuWindow = iota
	zhipuWindowFiveHour
	zhipuWindowWeekly
)

// classifyZhipuWindow 按 unit 字段判定 TOKENS_LIMIT 条目所属窗口。实测形态:
// - unit:3 → 5 小时滚动窗口(老/新套餐均有)
// - unit:6 → 每周窗口(unit:6 与 number 取值不绑定)
// unit 缺失或值不认识返回 Unknown,由调用方走重置时间启发式兜底。
func classifyZhipuWindow(unit int64) zhipuWindow {
	switch unit {
	case 3:
		return zhipuWindowFiveHour
	case 6:
		return zhipuWindowWeekly
	default:
		return zhipuWindowUnknown
	}
}

type zhipuTierEntry struct {
	resetTime  int64 // -1 表示缺失/非法
	percentage float64
	resetISO   *string
}

// parseZhipuTokenTiers 把智谱 data 里的 limits[] 解析成 tier 列表。
// 分类优先级:
//  1. 显式字段 unit 标识窗口类型(见 classifyZhipuWindow)。不能按 nextResetTime 排序
//     代替——周期末尾每周窗口会比 5 小时窗口更早重置(cc-switch issue #3036),时间
//     排序在该场景必然把两桶标反。
//  2. 兜底启发式:无 nextResetTime 的条目优先归 five_hour(5 小时桶在 0% 等状态下
//     可能没有 reset),其余按 reset 升序依次填入仍空缺的槽位。
func parseZhipuTokenTiers(data *zhipuQuotaData) []dto.CodingPlanTier {
	var fiveHour *zhipuTierEntry
	var weekly *zhipuTierEntry
	var unclassified []zhipuTierEntry

	for i := range data.Limits {
		item := &data.Limits[i]
		if !strings.EqualFold(item.Type, "TOKENS_LIMIT") {
			continue
		}
		entry := zhipuTierEntry{resetTime: -1, percentage: rawJSONFloat(item.Percentage, 0.0)}
		if resetMs := rawJSONInt(item.NextResetTime, -1); resetMs > 0 {
			entry.resetTime = resetMs
			iso := millisToRFC3339(resetMs)
			entry.resetISO = &iso
		}
		switch classifyZhipuWindow(rawJSONInt(item.Unit, 0)) {
		case zhipuWindowFiveHour:
			if fiveHour == nil {
				fiveHour = &entry
			} else {
				unclassified = append(unclassified, entry)
			}
		case zhipuWindowWeekly:
			if weekly == nil {
				weekly = &entry
			} else {
				unclassified = append(unclassified, entry)
			}
		default:
			unclassified = append(unclassified, entry)
		}
	}

	// 兜底:无 reset 的优先 five_hour,其余按 reset 升序填槽。
	sort.SliceStable(unclassified, func(i, j int) bool {
		ei, ej := unclassified[i], unclassified[j]
		if ei.resetTime == -1 && ej.resetTime != -1 {
			return true
		}
		if ei.resetTime != -1 && ej.resetTime == -1 {
			return false
		}
		return ei.resetTime < ej.resetTime
	})
	for _, e := range unclassified {
		if fiveHour == nil {
			fiveHour = &e
		} else if weekly == nil {
			weekly = &e
		}
		// 智谱当前最多两条 TOKENS_LIMIT,多余的忽略
	}

	tiers := make([]dto.CodingPlanTier, 0, 2)
	for _, slot := range []struct {
		name string
		e    *zhipuTierEntry
	}{{CodingPlanTierFiveHour, fiveHour}, {CodingPlanTierWeeklyLimit, weekly}} {
		if slot.e != nil {
			tiers = append(tiers, dto.CodingPlanTier{
				Name:        slot.name,
				Utilization: slot.e.percentage,
				ResetsAt:    slot.e.resetISO,
			})
		}
	}
	return tiers
}

func zhipuQuotaFromBody(body *zhipuQuotaResponse) *dto.CodingPlanQuota {
	if !body.Success {
		return failedCodingPlanQuota("API error: " + orDefault(body.Msg, "Unknown error"))
	}
	if body.Data == nil {
		return failedCodingPlanQuota("Missing 'data' field in response")
	}
	return &dto.CodingPlanQuota{
		Success:   true,
		Level:     body.Data.Level,
		Tiers:     parseZhipuTokenTiers(body.Data),
		QueriedAt: nowMillis(),
	}
}

func queryCodingPlanZhipu(ctx context.Context, provider CodingPlanProvider, apiKey string) (*dto.CodingPlanQuota, error) {
	host := "https://open.bigmodel.cn"
	if provider == CodingPlanProviderZhipuEn {
		host = "https://api.z.ai"
	}
	return queryCodingPlanZhipuAt(ctx, host, apiKey)
}

// queryCodingPlanZhipuAt 向指定 host 的 quota 端点查询(拆出 host 便于用本地 server 测试请求形状)。
func queryCodingPlanZhipuAt(ctx context.Context, host string, apiKey string) (*dto.CodingPlanQuota, error) {
	url := host + "/api/monitor/usage/quota/limit"

	statusCode, raw, err := codingPlanGet(ctx, url, func(req *http.Request) {
		req.Header.Set("Authorization", apiKey) // 智谱不加 Bearer 前缀
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept-Language", "en-US,en")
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
	var body zhipuQuotaResponse
	if err := common.Unmarshal(raw, &body); err != nil {
		return failedCodingPlanQuota(fmt.Sprintf("Failed to parse response: %s", err.Error())), nil
	}
	quota := zhipuQuotaFromBody(&body)
	// 重置卡是附加信息：查不到不影响余量展示（老账号/接口调整时不能让整张卡变红）。
	if quota.Success {
		if resets, err := queryZhipuResetsAt(ctx, host, apiKey); err == nil {
			quota.Resets = resets
		}
	}
	return quota, nil
}

// ── Kimi For Coding ──────────────────────────────────────────

// 端点: GET https://api.kimi.com/coding/v1/usages,Bearer 认证。
// 响应 limits[].detail 为 5 小时窗口,usage 为每周限额。

type kimiLimitDetail struct {
	Limit     json.Number `json:"limit"`
	Remaining json.Number `json:"remaining"`
	ResetTime json.Number `json:"resetTime"`
}

type kimiUsageResponse struct {
	Limits []struct {
		Detail kimiLimitDetail `json:"detail"`
	} `json:"limits"`
	Usage *kimiLimitDetail `json:"usage"`
}

// parseKimiTiers 把 Kimi usages 响应解析成 tier 列表。
func parseKimiTiers(body *kimiUsageResponse) []dto.CodingPlanTier {
	mk := func(name string, detail *kimiLimitDetail) dto.CodingPlanTier {
		limitF := jsonNumF64(detail.Limit, 1.0)
		remainingF := jsonNumF64(detail.Remaining, 0.0)
		tier := dto.CodingPlanTier{
			Name:        name,
			Utilization: utilizationPercent(limitF, remainingF),
			ResetsAt:    jsonNumToRFC3339Ptr(detail.ResetTime),
			Limit:       jsonNumF64(detail.Limit, 0),
			Remaining:   jsonNumF64(detail.Remaining, 0),
		}
		// 原始数值仅在 limit 有效时给出;used 下限 0,避免上游异常导致负值。
		if tier.Limit > 0 {
			tier.Used = tier.Limit - tier.Remaining
			if tier.Used < 0 {
				tier.Used = 0
			}
		}
		return tier
	}

	tiers := make([]dto.CodingPlanTier, 0, 4)
	for i := range body.Limits {
		tiers = append(tiers, mk(CodingPlanTierFiveHour, &body.Limits[i].Detail))
	}
	if usage := body.Usage; usage != nil {
		tiers = append(tiers, mk(CodingPlanTierWeeklyLimit, usage))
	}
	return tiers
}

func queryCodingPlanKimi(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	const url = "https://api.kimi.com/coding/v1/usages"
	statusCode, raw, err := codingPlanGet(ctx, url, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+apiKey)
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
	var body kimiUsageResponse
	if err := common.Unmarshal(raw, &body); err != nil {
		return failedCodingPlanQuota(fmt.Sprintf("Failed to parse response: %s", err.Error())), nil
	}
	return &dto.CodingPlanQuota{
		Success:   true,
		Tiers:     parseKimiTiers(&body),
		QueriedAt: nowMillis(),
	}, nil
}

// ── MiniMax Coding Plan ──────────────────────────────────────

// 端点: GET https://api.minimaxi.com|io/v1/api/openplatform/coding_plan/remains,
// Bearer 认证。响应 model_remains 里 model_name == "general" 的条目是编程套餐。
// 新接口语义: current_*_remaining_percent 是"剩余百分比",反转为已用百分比;
// 周桶仅当 current_weekly_status == 1 时激活(无周限额套餐该字段为 3,不展示)。

type minimaxModelRemain struct {
	ModelName                       string      `json:"model_name"`
	CurrentIntervalRemainingPercent json.Number `json:"current_interval_remaining_percent"`
	CurrentWeeklyRemainingPercent   json.Number `json:"current_weekly_remaining_percent"`
	CurrentIntervalStatus           int64       `json:"current_interval_status"`
	CurrentWeeklyStatus             int64       `json:"current_weekly_status"`
	EndTime                         int64       `json:"end_time"`
	WeeklyEndTime                   int64       `json:"weekly_end_time"`
}

type minimaxUsageResponse struct {
	BaseResp struct {
		StatusCode int    `json:"status_code"`
		StatusMsg  string `json:"status_msg"`
	} `json:"base_resp"`
	ModelRemains []minimaxModelRemain `json:"model_remains"`
}

// parseMiniMaxTiers 从 /coding_plan/remains 响应中解析 MiniMax 编程套餐的 tier。
func parseMiniMaxTiers(body *minimaxUsageResponse) []dto.CodingPlanTier {
	var item *minimaxModelRemain
	for i := range body.ModelRemains {
		if body.ModelRemains[i].ModelName == "general" {
			item = &body.ModelRemains[i]
			break
		}
	}
	if item == nil {
		return nil
	}

	tiers := make([]dto.CodingPlanTier, 0, 2)
	tiers = append(tiers, dto.CodingPlanTier{
		Name:        CodingPlanTierFiveHour,
		Utilization: remainingToUsedPercent(jsonNumF64(item.CurrentIntervalRemainingPercent, 0)),
		ResetsAt:    millisToRFC3339Ptr(item.EndTime),
	})
	if item.CurrentWeeklyStatus == 1 {
		tiers = append(tiers, dto.CodingPlanTier{
			Name:        CodingPlanTierWeeklyLimit,
			Utilization: remainingToUsedPercent(jsonNumF64(item.CurrentWeeklyRemainingPercent, 0)),
			ResetsAt:    millisToRFC3339Ptr(item.WeeklyEndTime),
		})
	}
	return tiers
}

func queryCodingPlanMiniMax(ctx context.Context, provider CodingPlanProvider, apiKey string) (*dto.CodingPlanQuota, error) {
	domain := "api.minimaxi.com"
	if provider == CodingPlanProviderMiniMaxEn {
		domain = "api.minimax.io"
	}
	url := "https://" + domain + "/v1/api/openplatform/coding_plan/remains"

	statusCode, raw, err := codingPlanGet(ctx, url, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+apiKey)
		req.Header.Set("Content-Type", "application/json")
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
	var body minimaxUsageResponse
	if err := common.Unmarshal(raw, &body); err != nil {
		return failedCodingPlanQuota(fmt.Sprintf("Failed to parse response: %s", err.Error())), nil
	}
	if body.BaseResp.StatusCode != 0 {
		return failedCodingPlanQuota(fmt.Sprintf("API error (code %d): %s", body.BaseResp.StatusCode, orDefault(body.BaseResp.StatusMsg, "Unknown error"))), nil
	}
	return &dto.CodingPlanQuota{
		Success:   true,
		Tiers:     parseMiniMaxTiers(&body),
		QueriedAt: nowMillis(),
	}, nil
}

// ── Command Code (commandcode.ai) ────────────────────────────

// 端点(官方 CLI 里用到的路由;/alpha/whoami 正是它校验 API key 的那条接口):
//
//	GET https://api.commandcode.ai/alpha/whoami?limits=1
//	GET https://api.commandcode.ai/alpha/billing/credits
//	GET https://api.commandcode.ai/alpha/billing/subscriptions
//
// 鉴权:Authorization: Bearer <API key —— 与推理共用同一把>。
//
// 口径(2026-09-21 实测 GOAT 套餐):
//   - 额度单位是 credits,绝大多数模型 1 credit = $1
//   - 三档窗口:任意 5 小时 / 任意 7 天 / 每月(官方 Usage Limits 页)
//   - credits 响应只给 5 小时与周窗口的 used/cap/resetAt(另有 limited/exceeded 标记);
//     月度窗口要自己算:上限 = 套餐月额度(planId 查表),已用 = 上限 - credits.monthlyCredits,
//     重置时间取订阅的 currentPeriodEnd
//   - 额外充值额度(purchasedCredits/freeCredits)不受窗口限制,本卡不展示
//
// 与其它厂商不同:套餐等级与月度重置时间只在 subscriptions 里,所以这里要打两个接口;
// 订阅查不到只影响月度窗口,不影响本次查询成败。
const (
	commandCodeAPIHost           = "https://api.commandcode.ai"
	commandCodeWhoamiPath        = "/alpha/whoami"
	commandCodeCreditsPath       = "/alpha/billing/credits"
	commandCodeSubscriptionsPath = "/alpha/billing/subscriptions"
)

// commandCodePlanMonthlyCredits 套餐 → 每月额度(credits)。取自官方 CLI 内置表
// (command-code dist/cli.mjs 的 PLAN_TOTAL_CREDITS);未知套餐不出月度窗口。
var commandCodePlanMonthlyCredits = map[string]float64{
	"individual-go":       10,
	"individual-goat":     70,
	"individual-pro":      30,
	"individual-pro-v1":   80,
	"individual-provider": 15,
	"individual-max":      150,
	"individual-ultra":    300,
	"teams-pro":           40,
}

// commandCodePlanLabels 套餐 → 展示名(余量卡上的等级徽标),同样取自官方 CLI。
var commandCodePlanLabels = map[string]string{
	"individual-go":       "Go",
	"individual-goat":     "GOAT",
	"individual-pro":      "Pro",
	"individual-pro-v1":   "Pro",
	"individual-provider": "Provider",
	"individual-max":      "Max",
	"individual-ultra":    "Ultra",
	"teams-pro":           "Teams Pro",
}

type commandCodeCredits struct {
	MonthlyCredits   json.Number `json:"monthlyCredits"`
	PurchasedCredits json.Number `json:"purchasedCredits"`
	FreeCredits      json.Number `json:"freeCredits"`
}

type commandCodeWindow struct {
	Used    json.Number `json:"used"`
	Cap     json.Number `json:"cap"`
	ResetAt json.Number `json:"resetAt"`
}

type commandCodeWindowLimits struct {
	FiveHour *commandCodeWindow `json:"fiveHour"`
	Weekly   *commandCodeWindow `json:"weekly"`
}

type commandCodeCreditsResponse struct {
	Credits      *commandCodeCredits      `json:"credits"`
	WindowLimits *commandCodeWindowLimits `json:"windowLimits"`
}

type commandCodeWhoamiResponse struct {
	Org *struct {
		ID string `json:"id"`
	} `json:"org"`
}

type commandCodeSubscriptionResponse struct {
	Data *struct {
		PlanID           string `json:"planId"`
		Status           string `json:"status"`
		CurrentPeriodEnd string `json:"currentPeriodEnd"`
	} `json:"data"`
}

// parseCommandCodeTiers 组装三档窗口;缺哪一档就不出哪一档。
// 额度是小数 credits,照原样下发(DTO 自 2026-09-21 起是小数,前端按 2 位小数展示)。
func parseCommandCodeTiers(body *commandCodeCreditsResponse, planID string, periodEnd string) []dto.CodingPlanTier {
	if body == nil || body.Credits == nil {
		return nil
	}
	tiers := make([]dto.CodingPlanTier, 0, 3)

	appendWindow := func(name string, w *commandCodeWindow) {
		if w == nil {
			return
		}
		capacity := jsonNumF64(w.Cap, 0)
		used := jsonNumF64(w.Used, 0)
		if capacity <= 0 || used < 0 {
			return
		}
		remaining := capacity - used
		if remaining < 0 {
			remaining = 0
		}
		tiers = append(tiers, dto.CodingPlanTier{
			Name:        name,
			Utilization: utilizationPercent(capacity, remaining),
			ResetsAt:    millisToRFC3339Ptr(jsonNumInt64(w.ResetAt, 0)),
			Limit:       capacity,
			Remaining:   remaining,
			Used:        capacity - remaining,
		})
	}
	if body.WindowLimits != nil {
		appendWindow(CodingPlanTierFiveHour, body.WindowLimits.FiveHour)
		appendWindow(CodingPlanTierWeeklyLimit, body.WindowLimits.Weekly)
	}

	// 月度窗口:上游不给,用套餐月额度 + 剩余 monthlyCredits 反推。
	if capacity, ok := commandCodePlanMonthlyCredits[strings.TrimSpace(planID)]; ok && capacity > 0 {
		remaining := jsonNumF64(body.Credits.MonthlyCredits, 0)
		if remaining < 0 {
			remaining = 0
		}
		if remaining > capacity {
			// 促销加成 / 额外额度不计入本窗口,按满额处理
			remaining = capacity
		}
		tier := dto.CodingPlanTier{
			Name:        CodingPlanTierMonthlyLimit,
			Utilization: utilizationPercent(capacity, remaining),
			Limit:       capacity,
			Remaining:   remaining,
			Used:        capacity - remaining,
		}
		if iso := strings.TrimSpace(periodEnd); iso != "" {
			tier.ResetsAt = &iso
		}
		tiers = append(tiers, tier)
	}
	return tiers
}

// commandCodeExtraCredits 窗口外额度(额外购买 + 赠送的 credits)。两者都为 0 时返回 nil
// ——「有额外额度」才有展示价值,平时别在卡上多挂一行 0。
func commandCodeExtraCredits(body *commandCodeCreditsResponse) *dto.CodingPlanExtraCredits {
	if body == nil || body.Credits == nil {
		return nil
	}
	purchased := jsonNumF64(body.Credits.PurchasedCredits, 0)
	free := jsonNumF64(body.Credits.FreeCredits, 0)
	if purchased <= 0 && free <= 0 {
		return nil
	}
	if purchased < 0 {
		purchased = 0
	}
	if free < 0 {
		free = 0
	}
	return &dto.CodingPlanExtraCredits{Purchased: purchased, Free: free}
}

// commandCodeFetch 打一个 /alpha 接口并做统一错误映射:
// 瞬时错误(网络/超时/读体中断)返回 err;确定性失败返回 failed(此时 raw 为 nil)。
func commandCodeFetch(ctx context.Context, host, path, apiKey string) ([]byte, *dto.CodingPlanQuota, error) {
	statusCode, raw, err := codingPlanGet(ctx, host+path, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+apiKey)
		req.Header.Set("Content-Type", "application/json")
	})
	if err != nil {
		return nil, nil, err
	}
	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		return nil, failedCodingPlanQuota(fmt.Sprintf("Authentication failed (HTTP %d)", statusCode)), nil
	}
	if statusCode < 200 || statusCode >= 300 {
		return nil, failedCodingPlanQuota(fmt.Sprintf("API error (HTTP %d): %s", statusCode, truncateStr(string(raw), 300))), nil
	}
	return raw, nil, nil
}

func queryCodingPlanCommandCode(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	return queryCodingPlanCommandCodeAt(ctx, commandCodeAPIHost, apiKey)
}

// queryCodingPlanCommandCodeAt 拆出 host 便于用本地 server 测试请求形状。
func queryCodingPlanCommandCodeAt(ctx context.Context, host string, apiKey string) (*dto.CodingPlanQuota, error) {
	// 1) whoami:有组织时额度按 orgId 查(官方 CLI 同款行为,个人号 org 为 null)
	rawWhoami, failed, err := commandCodeFetch(ctx, host, commandCodeWhoamiPath+"?limits=1", apiKey)
	if err != nil || failed != nil {
		return failed, err
	}
	var whoami commandCodeWhoamiResponse
	if err := common.Unmarshal(rawWhoami, &whoami); err != nil {
		return failedCodingPlanQuota(fmt.Sprintf("Failed to parse response: %s", err.Error())), nil
	}
	orgID := ""
	if whoami.Org != nil {
		orgID = strings.TrimSpace(whoami.Org.ID)
	}
	scoped := func(path string) string {
		if orgID == "" {
			return path
		}
		return path + "?orgId=" + url.QueryEscape(orgID)
	}

	// 2) 额度与三档窗口
	rawCredits, failed, err := commandCodeFetch(ctx, host, scoped(commandCodeCreditsPath), apiKey)
	if err != nil || failed != nil {
		return failed, err
	}
	var body commandCodeCreditsResponse
	if err := common.Unmarshal(rawCredits, &body); err != nil {
		return failedCodingPlanQuota(fmt.Sprintf("Failed to parse response: %s", err.Error())), nil
	}
	if body.Credits == nil {
		return failedCodingPlanQuota("Missing 'credits' field in response"), nil
	}

	// 3) 订阅:只补套餐等级与月度重置时间,查不到就不出月度窗口(不影响本次成败)
	planID, periodEnd := "", ""
	if rawSubs, failedSubs, errSubs := commandCodeFetch(ctx, host, scoped(commandCodeSubscriptionsPath), apiKey); errSubs == nil && failedSubs == nil {
		var subs commandCodeSubscriptionResponse
		if common.Unmarshal(rawSubs, &subs) == nil && subs.Data != nil &&
			strings.EqualFold(strings.TrimSpace(subs.Data.Status), "active") {
			planID = strings.TrimSpace(subs.Data.PlanID)
			periodEnd = strings.TrimSpace(subs.Data.CurrentPeriodEnd)
		}
	}

	level := strings.TrimSpace(planID)
	if label, ok := commandCodePlanLabels[level]; ok {
		level = label
	}
	return &dto.CodingPlanQuota{
		Success:   true,
		Level:     level,
		Tiers:     parseCommandCodeTiers(&body, planID, periodEnd),
		Extra:     commandCodeExtraCredits(&body),
		QueriedAt: nowMillis(),
	}, nil
}

// ── 数值解析 helper ──────────────────────────────────────────

// rawJSONFloat 解析 json.RawMessage 为 f64,兼容数字、字符串(如 "100")与 null;
// 缺失/非法回落 fallback。
func rawJSONFloat(raw json.RawMessage, fallback float64) float64 {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return fallback
	}
	if trimmed[0] == '"' {
		var s string
		if common.Unmarshal(trimmed, &s) == nil {
			if f, err := strconv.ParseFloat(s, 64); err == nil {
				return f
			}
		}
		return fallback
	}
	var f float64
	if common.Unmarshal(trimmed, &f) == nil {
		return f
	}
	return fallback
}

// rawJSONInt 解析 json.RawMessage 为 int64,兼容数字、字符串与 null;
// 缺失/非法回落 fallback。
func rawJSONInt(raw json.RawMessage, fallback int64) int64 {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return fallback
	}
	if trimmed[0] == '"' {
		var s string
		if common.Unmarshal(trimmed, &s) == nil {
			if n, err := strconv.ParseInt(s, 10, 64); err == nil {
				return n
			}
		}
		return fallback
	}
	var n int64
	if common.Unmarshal(trimmed, &n) == nil {
		return n
	}
	return fallback
}

// jsonNumF64 解析 json.Number,缺失/非法时回落 fallback。
func jsonNumF64(n json.Number, fallback float64) float64 {
	if f, err := n.Float64(); err == nil {
		return f
	}
	return fallback
}

// jsonNumInt64 解析 json.Number 为 int64,缺失/非法时回落 fallback。
func jsonNumInt64(n json.Number, fallback int64) int64 {
	if v, err := n.Int64(); err == nil {
		return v
	}
	return fallback
}

// utilizationPercent 已用百分比 = (limit - remaining) / limit * 100,下限 0。
func utilizationPercent(limit, remaining float64) float64 {
	used := limit - remaining
	if used < 0 {
		used = 0
	}
	if limit <= 0 {
		return 0
	}
	return used / limit * 100
}

// remainingToUsedPercent 剩余百分比 → 已用百分比。
func remainingToUsedPercent(remainingPercent float64) float64 {
	return 100 - remainingPercent
}

// jsonNumToRFC3339Ptr 把秒/毫秒时间戳数值转 RFC3339;非法/缺失返回 nil。
func jsonNumToRFC3339Ptr(n json.Number) *string {
	v, err := n.Int64()
	if err != nil || v <= 0 {
		return nil
	}
	iso := millisToRFC3339(v)
	return &iso
}

// millisToRFC3339Ptr 毫秒时间戳转 RFC3339;<=0 返回 nil。
func millisToRFC3339Ptr(ms int64) *string {
	if ms <= 0 {
		return nil
	}
	iso := millisToRFC3339(ms)
	return &iso
}

// ── OpenRouter 免费档 (:free) ────────────────────────────────

// 端点: GET https://openrouter.ai/api/v1/key,Bearer 认证。
// 只取 free_model_daily_requests —— 免费模型($0/token)的日额度。
// 口径要点(2026-09-19 实测):
//   - 全免费模型**共用一个桶**,不是每个模型各一份;UTC 日界重置
//   - 档位由账号「历史累计充值」决定:<$10 → 50/天,≥$10 → 1000/天;RPM 固定 20
//   - 免费模型不消耗 credit ⇒ 账户余额与本窗口无关,本窗口只看「次数」
//   - 官方有 ~60s 缓存,刚发出的请求不会立刻反映到 used
//
// 另:key 级花费上限(即便设成 $0.001)不会拦免费模型,可放心用它锁死「只跑免费」。
type openRouterKeyResponse struct {
	Data struct {
		IsFreeTier     bool    `json:"is_free_tier"`
		Limit          float64 `json:"limit"`
		LimitRemaining float64 `json:"limit_remaining"`
		Usage          float64 `json:"usage"`
		FreeModelDaily struct {
			Used      int64 `json:"used"`
			Limit     int64 `json:"limit"`
			Remaining int64 `json:"remaining"`
		} `json:"free_model_daily_requests"`
	} `json:"data"`
}

func queryCodingPlanOpenRouter(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	const url = "https://openrouter.ai/api/v1/key"
	statusCode, raw, err := codingPlanGet(ctx, url, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+apiKey)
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
	var body openRouterKeyResponse
	if err := common.Unmarshal(raw, &body); err != nil {
		return failedCodingPlanQuota(fmt.Sprintf("Failed to parse response: %s", err.Error())), nil
	}

	return openRouterQuotaFromBody(&body), nil
}

// openRouterQuotaFromBody 把 /api/v1/key 响应映射成通用余量结构。
func openRouterQuotaFromBody(body *openRouterKeyResponse) *dto.CodingPlanQuota {
	free := body.Data.FreeModelDaily
	tier := dto.CodingPlanTier{
		Name:        CodingPlanTierDailyLimit,
		Utilization: utilizationPercent(float64(free.Limit), float64(free.Remaining)),
		ResetsAt:    openRouterDailyResetAt(),
	}
	// 仅在额度有效时下发原始值(前端有原始值就优先按 已用/总量 展示,否则回退百分比)。
	if free.Limit > 0 {
		tier.Limit = float64(free.Limit)
		tier.Remaining = float64(free.Remaining)
		tier.Used = float64(free.Used)
		if tier.Used < 0 {
			tier.Used = 0
		}
	}

	// is_free_tier=false ⇒ 账号买过 credits ⇒ 已进 1000/天 档。
	level := "free tier (50/day)"
	if !body.Data.IsFreeTier {
		level = "$10+ lifetime credits (1000/day)"
	}
	return &dto.CodingPlanQuota{
		Success:   true,
		Level:     level,
		Tiers:     []dto.CodingPlanTier{tier},
		QueriedAt: nowMillis(),
	}
}

// openRouterDailyResetAt 下一个 UTC 零点(RFC3339) —— 免费额度的重置时刻。
func openRouterDailyResetAt() *string {
	next := time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	s := next.Format(time.RFC3339)
	return &s
}

// ── 智谱 GLM 额度重置卡 ───────────────────────────────────────
//
// 走官网「用量统计」页那一套 /api/biz 接口（**不是** ZCode 客户端的
// /api/v1/coding-plan/reset，那条要两个登录态 JWT）：
//
//	GET  {host}/api/biz/customer-package-reset/list?targetType=PERSONAL
//	POST {host}/api/biz/customer-package-reset/use
//
// 认证同 quota/limit：Authorization: <api_key>，不加 Bearer。
// list 实测（2026-10-22）：
//
//	{code:200, success:true, data:{fiveHourResets:[{recordId,grantType,expireTime,available}],
//	 weekResets:[], lastFiveHourResetTime:"2026-09-05 19:32:06", lastWeekResetTime:null}}
//
// expireTime 是「2026-12-22 23:59:59」形态、不带时区 ⇒ 按北京时间解析后再转 RFC3339。

const zhipuResetListPath = "/api/biz/customer-package-reset/list?targetType=PERSONAL"
const zhipuResetUsePath = "/api/biz/customer-package-reset/use"

// CodingPlanResetType 重置哪一条额度。
type CodingPlanResetType string

const (
	// CodingPlanResetFiveHour 5 小时滚动窗口的重置卡
	CodingPlanResetFiveHour CodingPlanResetType = "five_hour"
	// CodingPlanResetWeek 周窗口的重置卡（用它会连带把 5 小时窗口回满）
	CodingPlanResetWeek CodingPlanResetType = "week"
)

var (
	zhipuResetTimeLayout = "2006-01-02 15:04:05"
	// 智谱的时间字段一律是北京时间且不带时区，用固定 +08:00 解析，避免依赖宿主机 tzdata。
	zhipuResetZone = time.FixedZone("CST", 8*3600)
)

type zhipuResetCard struct {
	RecordID   json.RawMessage `json:"recordId"`
	GrantType  string          `json:"grantType"`
	ExpireTime string          `json:"expireTime"`
	Available  bool            `json:"available"`
}

type zhipuResetData struct {
	FiveHourResets        []zhipuResetCard `json:"fiveHourResets"`
	WeekResets            []zhipuResetCard `json:"weekResets"`
	LastFiveHourResetTime *string          `json:"lastFiveHourResetTime"`
	LastWeekResetTime     *string          `json:"lastWeekResetTime"`
}

type zhipuResetResponse struct {
	Success bool            `json:"success"`
	Code    json.RawMessage `json:"code"`
	Msg     string          `json:"msg"`
	Data    *zhipuResetData `json:"data"`
}

// zhipuResetTypeCode 本站口径 → 智谱接口口径。
func zhipuResetTypeCode(t CodingPlanResetType) (string, bool) {
	switch t {
	case CodingPlanResetFiveHour:
		return "FIVE_HOUR", true
	case CodingPlanResetWeek:
		return "WEEK", true
	default:
		return "", false
	}
}

// zhipuRawIDString recordId 既可能是数字也可能是字符串，统一成字符串给前端；
// 用卡时要把原始形态原样送回，所以两边都从 RawMessage 取。
func zhipuRawIDString(raw json.RawMessage) string {
	v := strings.TrimSpace(string(raw))
	if v == "" || v == "null" {
		return ""
	}
	return strings.Trim(v, `"`)
}

// zhipuResetTimeRFC3339 「2026-12-22 23:59:59」(北京时间) → RFC3339；解析不了就原样返回。
func zhipuResetTimeRFC3339(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	t, err := time.ParseInLocation(zhipuResetTimeLayout, raw, zhipuResetZone)
	if err != nil {
		return raw
	}
	return t.Format(time.RFC3339)
}

// zhipuResetsFromBody 只保留**仍可用**的卡（厂商列表里带 available=false 的历史记录），
// 并按过期时间升序 —— 与官网「先用最早获得的那张」一致，前端第一条就是下一个会被用掉的卡。
func zhipuResetsFromBody(body *zhipuResetResponse) (*dto.CodingPlanResets, error) {
	if !body.Success {
		return nil, fmt.Errorf("API error: %s", orDefault(body.Msg, "Unknown error"))
	}
	if body.Data == nil {
		return nil, fmt.Errorf("missing 'data' field in response")
	}
	toCards := func(raw []zhipuResetCard) []dto.CodingPlanResetCard {
		cards := make([]dto.CodingPlanResetCard, 0, len(raw))
		for _, item := range raw {
			if !item.Available {
				continue
			}
			id := zhipuRawIDString(item.RecordID)
			if id == "" {
				continue
			}
			cards = append(cards, dto.CodingPlanResetCard{
				ID:        id,
				GrantType: item.GrantType,
				ExpiresAt: zhipuResetTimeRFC3339(item.ExpireTime),
			})
		}
		sort.SliceStable(cards, func(i, j int) bool { return cards[i].ExpiresAt < cards[j].ExpiresAt })
		return cards
	}
	resets := &dto.CodingPlanResets{
		FiveHour: toCards(body.Data.FiveHourResets),
		Week:     toCards(body.Data.WeekResets),
	}
	if body.Data.LastFiveHourResetTime != nil && strings.TrimSpace(*body.Data.LastFiveHourResetTime) != "" {
		v := zhipuResetTimeRFC3339(*body.Data.LastFiveHourResetTime)
		resets.LastFiveHourUsedAt = &v
	}
	if body.Data.LastWeekResetTime != nil && strings.TrimSpace(*body.Data.LastWeekResetTime) != "" {
		v := zhipuResetTimeRFC3339(*body.Data.LastWeekResetTime)
		resets.LastWeekUsedAt = &v
	}
	return resets, nil
}

// queryZhipuResetsAt 查重置卡持仓（拆出 host 便于用本地 server 测请求形状）。
func queryZhipuResetsAt(ctx context.Context, host, apiKey string) (*dto.CodingPlanResets, error) {
	statusCode, raw, err := codingPlanGet(ctx, host+zhipuResetListPath, func(req *http.Request) {
		req.Header.Set("Authorization", apiKey) // 智谱不加 Bearer 前缀
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept-Language", "en-US,en")
	})
	if err != nil {
		return nil, err
	}
	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		return nil, fmt.Errorf("authentication failed (HTTP %d)", statusCode)
	}
	if statusCode < 200 || statusCode >= 300 {
		return nil, fmt.Errorf("API error (HTTP %d): %s", statusCode, truncateStr(string(raw), 300))
	}
	var body zhipuResetResponse
	if err := common.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("failed to parse response: %s", err.Error())
	}
	return zhipuResetsFromBody(&body)
}

// useZhipuResetAt 用掉一张卡。requestId 是厂商侧的幂等键，由调用方生成。
func useZhipuResetAt(ctx context.Context, host, apiKey string, resetType CodingPlanResetType, card zhipuResetCard, requestID string) error {
	typeCode, ok := zhipuResetTypeCode(resetType)
	if !ok {
		return fmt.Errorf("unknown reset type: %s", resetType)
	}
	payload := map[string]any{
		"targetType": "PERSONAL",
		"resetType":  typeCode,
		"recordId":   card.RecordID,
		"grantType":  card.GrantType,
		"requestId":  requestID,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, codingPlanHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+zhipuResetUsePath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "en-US,en")
	resp, err := GetHttpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("authentication failed (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("API error (HTTP %d): %s", resp.StatusCode, truncateStr(string(raw), 300))
	}
	var result struct {
		Success bool            `json:"success"`
		Code    json.RawMessage `json:"code"`
		Msg     string          `json:"msg"`
	}
	if err := common.Unmarshal(raw, &result); err != nil {
		return fmt.Errorf("failed to parse response: %s", err.Error())
	}
	if !result.Success {
		return fmt.Errorf("API error: %s", orDefault(result.Msg, "Unknown error"))
	}
	return nil
}

// ApplyCodingPlanReset 用掉一张额度重置卡，并返回用卡后的持仓（前端据此直接刷新显示）。
// 只对智谱生效；其他厂商返回明确的错误，不做静默空操作。
func ApplyCodingPlanReset(ctx context.Context, provider CodingPlanProvider, apiKey, baseURL string, resetType CodingPlanResetType, recordID string) (*dto.CodingPlanResets, error) {
	var host string
	switch provider {
	case CodingPlanProviderZhipu:
		host = "https://open.bigmodel.cn"
	case CodingPlanProviderZhipuEn:
		host = "https://api.z.ai"
	default:
		return nil, fmt.Errorf("provider %s does not support quota reset", provider)
	}
	return applyCodingPlanResetAt(ctx, host, apiKey, resetType, recordID)
}

// applyCodingPlanResetAt 与 ApplyCodingPlanReset 同逻辑，但 host 由调用方给（便于用本地
// server 测「先查持仓再动手」的顺序与请求形状）。
func applyCodingPlanResetAt(ctx context.Context, host, apiKey string, resetType CodingPlanResetType, recordID string) (*dto.CodingPlanResets, error) {
	recordID = strings.TrimSpace(recordID)
	if recordID == "" {
		return nil, fmt.Errorf("reset card id is required")
	}
	if _, ok := zhipuResetTypeCode(resetType); !ok {
		return nil, fmt.Errorf("unknown reset type: %s", resetType)
	}
	cards, err := queryZhipuResetsAt(ctx, host, apiKey)
	if err != nil {
		return nil, err
	}
	pool := cards.FiveHour
	if resetType == CodingPlanResetWeek {
		pool = cards.Week
	}
	var picked *dto.CodingPlanResetCard
	for i := range pool {
		if pool[i].ID == recordID {
			picked = &pool[i]
			break
		}
	}
	if picked == nil {
		return nil, fmt.Errorf("reset card %s is not available anymore", recordID)
	}
	raw := zhipuResetCard{RecordID: json.RawMessage(recordID), GrantType: picked.GrantType}
	if err := useZhipuResetAt(ctx, host, apiKey, resetType, raw, uuid.NewString()); err != nil {
		return nil, err
	}
	// 回读一次持仓。读失败不算用卡失败（卡已经花掉了），把刚用的那张从返回值里剔掉。
	refreshed, err := queryZhipuResetsAt(ctx, host, apiKey)
	if err != nil {
		return removeZhipuResetCard(cards, resetType, recordID), nil
	}
	return refreshed, nil
}

// removeZhipuResetCard 本地剔除一张卡（回读失败时的兜底）。
func removeZhipuResetCard(cards *dto.CodingPlanResets, resetType CodingPlanResetType, recordID string) *dto.CodingPlanResets {
	if cards == nil {
		return &dto.CodingPlanResets{}
	}
	filter := func(in []dto.CodingPlanResetCard) []dto.CodingPlanResetCard {
		out := make([]dto.CodingPlanResetCard, 0, len(in))
		for _, c := range in {
			if c.ID == recordID {
				continue
			}
			out = append(out, c)
		}
		return out
	}
	if resetType == CodingPlanResetWeek {
		cards.Week = filter(cards.Week)
	} else {
		cards.FiveHour = filter(cards.FiveHour)
	}
	return cards
}

// ── OpenDesign Cloud ─────────────────────────────────────────
//
// 端点(云 console 自己用的那条):
//
//	GET https://amr-api.open-design.ai/api/v1/workspaces/{workspaceId}/billing/coding-plan-usage
//	    Cookie: __Secure-better-auth.session_token=<token>
//	    x-vela-workspace-id: <workspaceId>
//
// 响应(2026-10-22 实测,go 档):
//
//	{eligible:true, tier:"go", windows:[
//	  {durationSeconds:18000,  usedCredits:"1", limitCredits:"50000",  remainingCredits:"49999",  resetsAt:"..."},
//	  {durationSeconds:604800, usedCredits:"1", limitCredits:"150000", remainingCredits:"149999", resetsAt:"..."}]}
//
// ⚠️ 鉴权是 better-auth 的**会话 Cookie**：sk-amr-… 这类模型 key 打这个接口一律 401
// （实测 Bearer / x-api-key 都不行）。会话有有效期，过期后这里返回鉴权失败，
// 需要用户重新登录 console 取一次 token。

const openDesignBaseURL = "https://amr-api.open-design.ai"

type openDesignUsageWindow struct {
	DurationSeconds  int64  `json:"durationSeconds"`
	UsedCredits      string `json:"usedCredits"`
	LimitCredits     string `json:"limitCredits"`
	RemainingCredits string `json:"remainingCredits"`
	ResetsAt         string `json:"resetsAt"`
}

type openDesignUsageResponse struct {
	Eligible bool                    `json:"eligible"`
	Tier     string                  `json:"tier"`
	Windows  []openDesignUsageWindow `json:"windows"`
}

// parseOpenDesignCredential key 字段 = `<session token>|<workspace id>`。
//
// workspace 允许省略（只有 token）：探测阶段后端会用 token 去换 workspace，再拼成完整形态
// 回填。查询阶段则必须带 workspace —— 少了它不知道该查哪个工作区。
func parseOpenDesignCredential(raw string) (token, workspaceID string, err error) {
	parts := strings.Split(strings.TrimSpace(raw), "|")
	if len(parts) > 2 {
		return "", "", errors.New(`OpenDesign credential must be "<session token>|<workspace id>"`)
	}
	token = strings.TrimSpace(parts[0])
	if token == "" {
		return "", "", errors.New("OpenDesign session token is required")
	}
	if len(parts) == 2 {
		workspaceID = strings.TrimSpace(parts[1])
	}
	return token, workspaceID, nil
}

// openDesignTierName 窗口时长 → 前端已内置的窗口名(five_hour / weekly_limit / …)。
func openDesignTierName(seconds int64) string {
	switch seconds {
	case 18000:
		return CodingPlanTierFiveHour
	case 86400:
		return CodingPlanTierDailyLimit
	case 604800:
		return CodingPlanTierWeeklyLimit
	case 2592000, 2678400:
		return CodingPlanTierMonthlyLimit
	default:
		return CodingPlanTierCustom
	}
}

func openDesignCredits(raw string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 0
	}
	return v
}

func openDesignQuotaFromBody(body *openDesignUsageResponse) *dto.CodingPlanQuota {
	tiers := make([]dto.CodingPlanTier, 0, len(body.Windows))
	for _, w := range body.Windows {
		limit := openDesignCredits(w.LimitCredits)
		remaining := openDesignCredits(w.RemainingCredits)
		used := openDesignCredits(w.UsedCredits)
		if used == 0 && limit > 0 && remaining > 0 {
			used = limit - remaining
		}
		utilization := 0.0
		if limit > 0 {
			utilization = used / limit * 100
		}
		tier := dto.CodingPlanTier{
			Name:        openDesignTierName(w.DurationSeconds),
			Utilization: utilization,
			Limit:       limit,
			Remaining:   remaining,
			Used:        used,
		}
		if strings.TrimSpace(w.ResetsAt) != "" {
			resetsAt := w.ResetsAt
			tier.ResetsAt = &resetsAt
		}
		tiers = append(tiers, tier)
	}
	quota := &dto.CodingPlanQuota{
		Success:   true,
		Level:     body.Tier,
		Tiers:     tiers,
		QueriedAt: nowMillis(),
	}
	return quota
}

func queryCodingPlanOpenDesign(ctx context.Context, apiKey string) (*dto.CodingPlanQuota, error) {
	return queryCodingPlanOpenDesignAt(ctx, openDesignBaseURL, apiKey)
}

// queryCodingPlanOpenDesignAt 拆出 host 便于用本地 server 测请求形状。
func queryCodingPlanOpenDesignAt(ctx context.Context, host, credential string) (*dto.CodingPlanQuota, error) {
	token, workspaceID, err := parseOpenDesignCredential(credential)
	if err != nil {
		return failedCodingPlanQuota(err.Error()), nil
	}
	if workspaceID == "" {
		return failedCodingPlanQuota(`OpenDesign credential must be "<session token>|<workspace id>"`), nil
	}
	url := host + "/api/v1/workspaces/" + url.PathEscape(workspaceID) + "/billing/coding-plan-usage"
	statusCode, raw, err := codingPlanGet(ctx, url, func(req *http.Request) {
		// 会话凭据按浏览器同形发送：Cookie 原样（含 URL 编码），另外带 workspace 头。
		req.Header.Set("Cookie", "__Secure-better-auth.session_token="+token)
		req.Header.Set("x-vela-workspace-id", workspaceID)
		req.Header.Set("Origin", "https://open-design.ai")
	})
	if err != nil {
		return nil, err
	}
	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		return failedCodingPlanQuota(fmt.Sprintf("Authentication failed (HTTP %d) — the console session may have expired", statusCode)), nil
	}
	if statusCode < 200 || statusCode >= 300 {
		return failedCodingPlanQuota(fmt.Sprintf("API error (HTTP %d): %s", statusCode, truncateStr(string(raw), 300))), nil
	}
	var body openDesignUsageResponse
	if err := common.Unmarshal(raw, &body); err != nil {
		return failedCodingPlanQuota(fmt.Sprintf("Failed to parse response: %s", err.Error())), nil
	}
	return openDesignQuotaFromBody(&body), nil
}

// openDesignSession 云账号会话（/api/auth/get-session 的子集）。
type openDesignSession struct {
	Session *struct {
		ExpiresAt string `json:"expiresAt"`
	} `json:"session"`
	User *struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"user"`
}

// fetchOpenDesignSession 用会话 Cookie 读「这是谁、什么时候过期」。
// 探测阶段用它给用户看清楚授权的是哪个账号、几天后失效。
func fetchOpenDesignSession(ctx context.Context, host, token string) (*openDesignSession, error) {
	statusCode, raw, err := codingPlanGet(ctx, host+"/api/auth/get-session", func(req *http.Request) {
		req.Header.Set("Cookie", "__Secure-better-auth.session_token="+token)
	})
	if err != nil {
		return nil, err
	}
	if statusCode < 200 || statusCode >= 300 {
		return nil, fmt.Errorf("session check failed (HTTP %d)", statusCode)
	}
	var body openDesignSession
	if err := common.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("failed to parse session: %s", err.Error())
	}
	if body.Session == nil || body.Session.ExpiresAt == "" {
		return nil, errors.New("session is invalid or expired")
	}
	return &body, nil
}

// fetchOpenDesignWorkspaceID 当前会话的默认工作区（console 的 workspaces/current）。
func fetchOpenDesignWorkspaceID(ctx context.Context, host, token string) (string, error) {
	statusCode, raw, err := codingPlanGet(ctx, host+"/api/v1/workspaces/current", func(req *http.Request) {
		req.Header.Set("Cookie", "__Secure-better-auth.session_token="+token)
	})
	if err != nil {
		return "", err
	}
	if statusCode < 200 || statusCode >= 300 {
		return "", fmt.Errorf("workspace lookup failed (HTTP %d)", statusCode)
	}
	var body struct {
		WorkspaceID string `json:"workspaceId"`
	}
	if err := common.Unmarshal(raw, &body); err != nil {
		return "", fmt.Errorf("failed to parse workspace: %s", err.Error())
	}
	if body.WorkspaceID == "" {
		return "", errors.New("workspace not found for this session")
	}
	return body.WorkspaceID, nil
}

// ProbeCodingPlanCredential 用一组还没落库的凭证做一次校验（账户抽屉的「授权」流程）。
// 只读：不发任何会用掉额度的请求。
func ProbeCodingPlanCredential(ctx context.Context, provider CodingPlanProvider, credential string) (*dto.CodingPlanProbe, error) {
	if !IsKnownCodingPlanProvider(string(provider)) {
		return &dto.CodingPlanProbe{Success: false, Error: "Unknown coding plan provider"}, nil
	}
	if provider != CodingPlanProviderOpenDesign {
		quota, err := QueryCodingPlanQuota(ctx, provider, credential, "")
		if err != nil {
			return nil, err
		}
		probe := &dto.CodingPlanProbe{Success: quota.Success, Error: quota.Error, Quota: quota}
		if quota.Success {
			probe.Credential = credential
			probe.Level = quota.Level
		}
		return probe, nil
	}

	return probeOpenDesignAt(ctx, openDesignBaseURL, credential)
}

// probeOpenDesignAt 与上面的 OpenDesign 分支同逻辑，host 由调用方给（便于用本地 server 测）。
func probeOpenDesignAt(ctx context.Context, host, credential string) (*dto.CodingPlanProbe, error) {
	token, workspaceID, err := parseOpenDesignCredential(credential)
	if err != nil {
		return &dto.CodingPlanProbe{Success: false, Error: err.Error()}, nil
	}
	session, err := fetchOpenDesignSession(ctx, host, token)
	if err != nil {
		return &dto.CodingPlanProbe{Success: false, Error: err.Error()}, nil
	}
	if workspaceID == "" {
		workspaceID, err = fetchOpenDesignWorkspaceID(ctx, host, token)
		if err != nil {
			return &dto.CodingPlanProbe{Success: false, Error: err.Error()}, nil
		}
	}
	probe := &dto.CodingPlanProbe{
		Success:          true,
		Credential:       token + "|" + workspaceID,
		WorkspaceID:      workspaceID,
		SessionExpiresAt: &session.Session.ExpiresAt,
	}
	if session.User != nil {
		if session.User.Email != "" {
			probe.Account = session.User.Email
		} else {
			probe.Account = session.User.Name
		}
	}
	quota, qerr := queryCodingPlanOpenDesignAt(ctx, host, probe.Credential)
	if qerr != nil {
		// 会话本身有效，余量查不到只是降级：不因此判定凭证无效。
		probe.Quota = failedCodingPlanQuota(qerr.Error())
		return probe, nil
	}
	probe.Quota = quota
	probe.Level = quota.Level
	if !quota.Success {
		probe.Success = false
		probe.Error = quota.Error
	}
	return probe, nil
}
