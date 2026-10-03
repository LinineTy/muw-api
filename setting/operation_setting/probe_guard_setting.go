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
}

// 默认值按"高精度优先"取：宁可漏掉，也不把翻译用户/agent 系统提示词误判成测活。
var probeGuardSetting = ProbeGuardSetting{
	Enabled:         true,
	WindowMinutes:   30,
	MinModels:       8,
	MaxPromptChars:  32,
	Action:          "tag",
	NotifyRoot:      true,
	CooldownMinutes: 180,
}

// 兜底常量：配置项被写成 0/负值时回落到默认，避免"0 分钟窗口"这类会让检测静默失效的值。
const (
	defaultProbeWindowMinutes   = 30
	defaultProbeMinModels       = 8
	defaultProbeMaxPromptChars  = 32
	defaultProbeCooldownMinutes = 180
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

func init() {
	config.GlobalConfig.Register("probe_guard_setting", &probeGuardSetting)
}

func GetProbeGuardSetting() *ProbeGuardSetting {
	return &probeGuardSetting
}
