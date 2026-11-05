// @muw-owned
package service

import "github.com/QuantumNous/new-api/model"

// fallback 到英文原文：上游报错、relay 失败原因这类动态字符串不在表里。
var statusReasonTexts = map[string]string{
	CodingPlanExhaustedReason:                    "编码套餐额度耗尽",
	CodingPlanRecoveredReason:                    "编码套餐额度已恢复",
	model.ChannelStatusReasonAllKeysDisabled:     "全部密钥均被禁用",
	model.ChannelStatusReasonManualRuleMatched:   "命中手动停用规则",
	model.ChannelStatusReasonManualRuleRecovered: "手动停用规则已恢复",
	model.ChannelStatusReasonProxyUnreachable:    "代理不可达",
}

// StatusReasonText 把落库的原因标记换成管理员看得懂的中文。
// 标记本身是对外契约（状态判定、来源迁移、恢复条件都按原字符串比较），只在拼文案时翻译；
// 表里没有的（例如 relay 返回的原始报错）原样返回。
func StatusReasonText(reason string) string {
	if text, ok := statusReasonTexts[reason]; ok {
		return text
	}
	return reason
}
