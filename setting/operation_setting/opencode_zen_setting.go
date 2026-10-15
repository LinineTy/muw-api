// @muw-owned
package operation_setting

import (
	"github.com/QuantumNous/new-api/setting/config"
)

// OpenCodeZenSetting OpenCode Zen（渠道类型 62）免费档的请求形态适配。
//
// 免费档上游按"工具名"判定带 tools 的请求是不是 CLI 发来的；2026-10-15 实测出的最小
// 集只是小写 read 一个名字，因此默认只补 read。上游再收紧时（历史上出现过要求工具参数
// schema 非空的变体）把 PadAllTools 打开：改回补全 CLI 的 11 个工具，用来分辨"上游又加严"
// 还是"上游换了判据"。
type OpenCodeZenSetting struct {
	PadAllTools bool `json:"pad_all_tools"`
}

// 默认只补 read（上游当前判据的最小集）。
var openCodeZenSetting = OpenCodeZenSetting{PadAllTools: false}

func init() {
	config.GlobalConfig.Register("opencode_zen_setting", &openCodeZenSetting)
}

func GetOpenCodeZenSetting() *OpenCodeZenSetting {
	return &openCodeZenSetting
}
