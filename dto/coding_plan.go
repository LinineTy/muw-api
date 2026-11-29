package dto

// CodingPlanTier 单个额度窗口(如 5 小时滚动窗 / 每周窗 / 每月窗)。
type CodingPlanTier struct {
	// Name 窗口标识:five_hour(5 小时滚动窗) | weekly_limit(每周窗) |
	// monthly_limit(每月窗) | daily_limit(每日窗)
	Name string `json:"name"`
	// Utilization 已用百分比(0-100)
	Utilization float64 `json:"utilization"`
	// ResetsAt 重置时间(RFC3339);未知时为空
	ResetsAt *string `json:"resets_at"`

	// 原始数值(仅厂商返回时才有;Kimi 给 limit/remaining,智谱/MiniMax 只有百分比
	// → 缺省为 0,omitempty 省略,前端据此回退成百分比展示)。
	// 2026-09-21 起为小数:credits 类厂商(Command Code)的额度就是小数(13.93),
	// 之前用 int64 只能取整显示,与百分比对不上。
	Limit     float64 `json:"limit,omitempty"`     // 窗口额度
	Remaining float64 `json:"remaining,omitempty"` // 剩余
	Used      float64 `json:"used,omitempty"`      // 已用 = Limit - Remaining(下限 0)

	// 自有站(muw-api)专用的附加信息,厂商类不填:
	//
	// WindowUnit / WindowValue 是窗口的「时长」本身(hour/day/week/month × value)。自家站套餐的
	// 窗口个数与时长都不固定,名字没法在 adapter 里拼死,交给前端按语言渲染("6 小时")。
	WindowUnit  string `json:"window_unit,omitempty"`
	WindowValue int    `json:"window_value,omitempty"`
	// QuotaUnits = Limit/Remaining/Used 是站点原始 quota 计数,展示前要按 QuotaPerUnit
	// 折算成金额(厂商类的额度本来就是钱/credits,不带这个标记)。
	QuotaUnits bool `json:"quota_units,omitempty"`
	// IsCap = 封顶窗口:窗口时长超过订阅剩余期,订阅内不再重置,limit 就是本订阅的总上限
	// (下一期续费才重新开始)。前端据此显示「总上限」,而不是「12 个月 + 重置 —」。
	IsCap bool `json:"is_cap,omitempty"`
}

// CodingPlanExtraCredits 窗口外额度(不受任何滚动窗口限制)的剩余量。
// Command Code 这类订阅套餐既有月度额度,也有额外购买/赠送的 credits(永久有效、可结转)。
type CodingPlanExtraCredits struct {
	// Purchased 额外购买部分
	Purchased float64 `json:"purchased,omitempty"`
	// Free 厂商赠送部分
	Free float64 `json:"free,omitempty"`
}

// CodingPlanResetCard 一张额度重置卡。用掉后额度直接回满，卡的持有与过期由厂商侧记录，
// 本站只做展示与「用一张」的转发。
type CodingPlanResetCard struct {
	// ID 厂商侧的记录 id（用卡时原样带回）
	ID string `json:"id"`
	// GrantType 发放渠道（如 GLOBAL）；用卡时原样带回，不解释
	GrantType string `json:"grant_type,omitempty"`
	// ExpiresAt 过期时间（RFC3339）；过期即作废
	ExpiresAt string `json:"expires_at"`
}

// CodingPlanResets 额度重置卡持仓。目前只有智谱 GLM Coding Plan 有这个概念，
// 其他厂商为 nil（前端据此不显示这一块）。
type CodingPlanResets struct {
	// FiveHour 可用的 5 小时额度重置卡；按过期时间升序（先过期的排在前面）
	FiveHour []CodingPlanResetCard `json:"five_hour"`
	// Week 可用的周额度重置卡
	Week []CodingPlanResetCard `json:"week"`
	// LastFiveHourUsedAt / LastWeekUsedAt 最近一次用卡时间（RFC3339）；没用过为 nil
	LastFiveHourUsedAt *string `json:"last_five_hour_used_at,omitempty"`
	LastWeekUsedAt     *string `json:"last_week_used_at,omitempty"`
}

// CodingPlanQuota 编码套餐余量查询结果。
type CodingPlanQuota struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
	// Level 套餐等级(如智谱的 max / Command Code 的 GOAT);部分厂商无此概念
	Level string           `json:"level,omitempty"`
	Tiers []CodingPlanTier `json:"tiers"`
	// Extra 窗口外剩余额度;厂商没有这个概念(或没有)时省略
	Extra *CodingPlanExtraCredits `json:"extra,omitempty"`
	// Resets 额度重置卡持仓;厂商没有这个概念(或查不到)时省略
	Resets *CodingPlanResets `json:"resets,omitempty"`
	// QueriedAt 查询时间(Unix 毫秒)
	QueriedAt int64 `json:"queried_at"`
}

// CodingPlanProbe 用一组还没落库的凭证做的一次校验结果（前端「授权」流程用）。
//
// 与 CodingPlanQuota 的区别：这里除了能不能查，还要回答「这是谁的凭证、什么时候过期、
// 凭证该以什么形态保存」——会话型厂商（OpenDesign）需要拿 token 换出 workspace 再拼成
// `<token>|<workspaceId>`，所以多一个 Credential 回填字段。
type CodingPlanProbe struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
	// Credential 规范化后的凭证；调用方应把它当作账户的 coding_plan_key 保存
	Credential string `json:"credential,omitempty"`
	// Account 账号标识（邮箱优先，其次用户名）；厂商没这个概念时为空
	Account string `json:"account,omitempty"`
	// WorkspaceID 会话绑定的工作区（仅会话型厂商）
	WorkspaceID string `json:"workspace_id,omitempty"`
	// SessionExpiresAt 会话凭证的到期时间（RFC3339）；非会话型凭证为空
	SessionExpiresAt *string `json:"session_expires_at,omitempty"`
	// Level 套餐档位（能查到才有）
	Level string `json:"level,omitempty"`
	// Quota 是附带查询的余量信息，前端可直接展示
	Quota *CodingPlanQuota `json:"quota,omitempty"`
}
