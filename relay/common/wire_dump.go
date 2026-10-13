// @muw-owned
package common

import (
	"os"
	"strconv"
	"strings"
)

// 出站请求诊断（MUW_OC_WIRE_DUMP）：线上只在需要时、只对个别渠道，把真正发出去的字节记下来
// —— 免费档/上游形态类问题只有看字节才能定位。三个旋钮：
//
//	MUW_OC_WIRE_DUMP=1              总开关（不设即完全无副作用）
//	MUW_OC_WIRE_DUMP_CHANNELS=21,25 只 dump 这些渠道（留空 = 所有渠道）
//	MUW_OC_WIRE_DUMP_LIMIT=4000     单段字符数上限（默认 2000）
//
// body 一律按「头 + 尾」两段记：tools / 参数这类关键字段都在 JSON 末尾，只留头部会漏掉。
const (
	wireDumpEnv          = "MUW_OC_WIRE_DUMP"
	wireDumpChannelsEnv  = "MUW_OC_WIRE_DUMP_CHANNELS"
	wireDumpLimitEnv     = "MUW_OC_WIRE_DUMP_LIMIT"
	defaultWireDumpLimit = 2000
)

// WireDumpEnabled 出站 dump 总开关。
func WireDumpEnabled() bool {
	return strings.TrimSpace(os.Getenv(wireDumpEnv)) == "1"
}

// WireDumpChannelAllowed 该渠道是否在 dump 白名单里（没配白名单 ⇒ 全允许）。
func WireDumpChannelAllowed(channelId int) bool {
	if !WireDumpEnabled() {
		return false
	}
	spec := strings.TrimSpace(os.Getenv(wireDumpChannelsEnv))
	if spec == "" {
		return true
	}
	for _, part := range strings.Split(spec, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && n == channelId {
			return true
		}
	}
	return false
}

// WireDumpLimit 单段字符数上限。
func WireDumpLimit() int {
	if raw := strings.TrimSpace(os.Getenv(wireDumpLimitEnv)); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return defaultWireDumpLimit
}

// WireDumpBody 把出站体压成「头 + 尾」两段；太短就原样返回。
func WireDumpBody(raw []byte) string {
	limit := WireDumpLimit()
	s := string(raw)
	if len(s) <= limit*2 {
		return s
	}
	return s[:limit] + "\n...(中略 " + strconv.Itoa(len(s)-limit*2) + " 字符)...\n" + s[len(s)-limit:]
}

// WireDumpHeaderValue 头诊断用：密钥类头只留长度与前缀。
func WireDumpHeaderValue(name string, values []string) string {
	joined := strings.Join(values, ",")
	if strings.EqualFold(name, "Authorization") || strings.EqualFold(name, "X-Api-Key") {
		prefix := joined
		if len(prefix) > 12 {
			prefix = prefix[:12]
		}
		return "len:" + strconv.Itoa(len(joined)) + ",prefix:" + prefix
	}
	return joined
}
