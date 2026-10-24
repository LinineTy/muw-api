// @muw-owned
package operation_setting

import (
	"github.com/QuantumNous/new-api/setting/config"
)

// ProbeGuardSetting 测活检测（探活防护）配置。
//
// 判定形态 = "同一句极短话术在时间窗内跨多个模型"（拿站当模型可用性测试器，
// 《服务协议》禁止的测活/压测/刷量）。默认只打标：命中落一条待处置记录并可选
// 站内通知 root，不做任何自动处置 —— 是否升级成冻结/停用由 Action 显式指定。
type ProbeGuardSetting struct {
	Enabled         bool   `json:"enabled"`          // 总开关
	WindowMinutes   int    `json:"window_minutes"`   // 滑动窗口长度（分钟）
	MinModels       int    `json:"min_models"`       // 窗口内至少跨多少个模型才判命中
	MaxPromptChars  int    `json:"max_prompt_chars"` // 只对"极短话术"生效（归一化后字符数上限）
	Action          string `json:"action"`           // tag（只打标，默认）/ disable（命中即停用）
	NotifyRoot      bool   `json:"notify_root"`      // 命中时站内通知 root
	CooldownMinutes int    `json:"cooldown_minutes"` // 同一用户同一话术的重复落表冷却（分钟）

	// 第二条判据：行为节律（单模型 + 极少数话术 + 机器节律的长时间探活）。
	// 与上面的"同一话术跨多个模型"并列生效、互不替代；两者命中都落同一张 probe_flags。
	CadenceEnabled            bool `json:"cadence_enabled"`              // 行为节律判据开关
	CadenceMinSpanMinutes     int  `json:"cadence_min_span_minutes"`     // 连续活跃时长下限（分钟）
	CadenceMaxGapMinutes      int  `json:"cadence_max_gap_minutes"`      // 相邻两次请求的最大间隔（分钟；超过即视为离席、换窗）
	CadenceMinRequests        int  `json:"cadence_min_requests"`         // 窗口内请求数下限
	CadenceMaxDistinctPrompts int  `json:"cadence_max_distinct_prompts"` // 去重话术数上限
	CadenceMaxModels          int  `json:"cadence_max_models"`           // 用到模型数上限
	CadenceMinNonStreamPct    int  `json:"cadence_min_non_stream_pct"`   // 非流式请求占比下限（%，加分项与展示用）
}

// 默认值按"高精度优先"取：宁可漏掉，也不把翻译用户/agent 系统提示词误判成测活。
// min_models 取 4：实测真探活常见"一轮打 4 个模型"（如 2026-10 那对同主机双号），
// 阈值定 8 会整轮漏掉；配合"归一化话术 ≤32 字"这条，30 天回放只多出个位数命中、
// 且都是已知灰区（客户端回退/一次性比对），没有打翻译与 agent 用户。
var probeGuardSetting = ProbeGuardSetting{
	Enabled:         true,
	WindowMinutes:   30,
	MinModels:       4,
	MaxPromptChars:  32,
	Action:          "tag",
	NotifyRoot:      true,
	CooldownMinutes: 180,

	// 节律判据默认值来自 14 天生产 logs 回测："连续 ≥3 小时且间隔从不 >15 分钟"
	// 在 14 天全量数据上只命中过真正的探活账号，真实编码/翻译用户全都有离席间隙。
	CadenceEnabled:            true,
	CadenceMinSpanMinutes:     180,
	CadenceMaxGapMinutes:      15,
	CadenceMinRequests:        20,
	CadenceMaxDistinctPrompts: 12,
	CadenceMaxModels:          2,
	CadenceMinNonStreamPct:    80,
}

// 兜底常量：配置项被写成 0/负值时回落到默认，避免"0 分钟窗口"这类会让检测静默失效的值。
const (
	defaultProbeWindowMinutes   = 30
	defaultProbeMinModels       = 4
	defaultProbeMaxPromptChars  = 32
	defaultProbeCooldownMinutes = 180

	defaultCadenceMinSpanMinutes     = 180
	defaultCadenceMaxGapMinutes      = 15
	defaultCadenceMinRequests        = 20
	defaultCadenceMaxDistinctPrompts = 12
	defaultCadenceMaxModels          = 2
	defaultCadenceMinNonStreamPct    = 80
)

func (s *ProbeGuardSetting) EffectiveWindowMinutes() int {
	if s == nil || s.WindowMinutes <= 0 {
		return defaultProbeWindowMinutes
	}
	return s.WindowMinutes
}

func (s *ProbeGuardSetting) EffectiveMinModels() int {
	if s == nil || s.MinModels <= 0 {
		return defaultProbeMinModels
	}
	return s.MinModels
}

func (s *ProbeGuardSetting) EffectiveMaxPromptChars() int {
	if s == nil || s.MaxPromptChars <= 0 {
		return defaultProbeMaxPromptChars
	}
	return s.MaxPromptChars
}

func (s *ProbeGuardSetting) EffectiveCooldownMinutes() int {
	if s == nil || s.CooldownMinutes < 0 {
		return defaultProbeCooldownMinutes
	}
	return s.CooldownMinutes
}

func (s *ProbeGuardSetting) EffectiveCadenceMinSpanMinutes() int {
	if s == nil || s.CadenceMinSpanMinutes <= 0 {
		return defaultCadenceMinSpanMinutes
	}
	return s.CadenceMinSpanMinutes
}

func (s *ProbeGuardSetting) EffectiveCadenceMaxGapMinutes() int {
	if s == nil || s.CadenceMaxGapMinutes <= 0 {
		return defaultCadenceMaxGapMinutes
	}
	return s.CadenceMaxGapMinutes
}

func (s *ProbeGuardSetting) EffectiveCadenceMinRequests() int {
	if s == nil || s.CadenceMinRequests <= 0 {
		return defaultCadenceMinRequests
	}
	return s.CadenceMinRequests
}

func (s *ProbeGuardSetting) EffectiveCadenceMaxDistinctPrompts() int {
	if s == nil || s.CadenceMaxDistinctPrompts <= 0 {
		return defaultCadenceMaxDistinctPrompts
	}
	return s.CadenceMaxDistinctPrompts
}

func (s *ProbeGuardSetting) EffectiveCadenceMaxModels() int {
	if s == nil || s.CadenceMaxModels <= 0 {
		return defaultCadenceMaxModels
	}
	return s.CadenceMaxModels
}

func (s *ProbeGuardSetting) EffectiveCadenceMinNonStreamPct() int {
	if s == nil || s.CadenceMinNonStreamPct <= 0 {
		return defaultCadenceMinNonStreamPct
	}
	return s.CadenceMinNonStreamPct
}

func init() {
	config.GlobalConfig.Register("probe_guard_setting", &probeGuardSetting)
}

func GetProbeGuardSetting() *ProbeGuardSetting {
	return &probeGuardSetting
}
