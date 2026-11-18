// @muw-owned
// 站点级「通知类型 × 通道」：哪一类通知允许走哪些通道。
//
// 用户侧还有一层自己的渠道勾选（个人设置 → 通知方式），投递时两层取交集，
// 站点这里决定的是"这类通知至多能走哪些通道"。
//
// 站内消息不参与限制：它是事后回溯通知内容的唯一入口，任何类型都会留档。
package notification_setting

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/relaykit/dto"
)

// TypeChannelsOptionKey 是「类型 × 通道」的 options 键。
const TypeChannelsOptionKey = "notify.type_channels"

var (
	typeChannelsMu sync.RWMutex
	typeChannels   = map[string][]string{}
)

// ParseTypeChannels 解析 {"类型": ["web","email"]}。空串/缺省表示所有类型都走全部通道。
func ParseTypeChannels(value string) (map[string][]string, error) {
	out := map[string][]string{}
	value = strings.TrimSpace(value)
	if value == "" || value == "null" {
		return out, nil
	}
	raw := map[string][]string{}
	if err := json.Unmarshal([]byte(value), &raw); err != nil {
		return nil, fmt.Errorf("通知类型通道不是合法 JSON：%v", err)
	}
	for notifyType, channels := range raw {
		notifyType = strings.TrimSpace(notifyType)
		if notifyType == "" {
			return nil, fmt.Errorf("通知类型不能为空")
		}
		clean := make([]string, 0, len(channels))
		for _, channel := range channels {
			channel = strings.TrimSpace(channel)
			if !IsChannel(channel) {
				return nil, fmt.Errorf("未知的通知通道“%s”", channel)
			}
			if !slices.Contains(clean, channel) {
				clean = append(clean, channel)
			}
		}
		out[notifyType] = clean
	}
	return out, nil
}

// SetTypeChannelsFromJSONString 解析并替换当前配置（options 加载与保存共用）。
func SetTypeChannelsFromJSONString(value string) error {
	parsed, err := ParseTypeChannels(value)
	if err != nil {
		return err
	}
	typeChannelsMu.Lock()
	typeChannels = parsed
	typeChannelsMu.Unlock()
	return nil
}

func snapshotTypeChannels() map[string][]string {
	typeChannelsMu.RLock()
	defer typeChannelsMu.RUnlock()
	out := make(map[string][]string, len(typeChannels))
	for key, channels := range typeChannels {
		out[key] = slices.Clone(channels)
	}
	return out
}

// TypeChannelsSnapshot 返回全部「类型 → 通道」配置，供设置页回显。
func TypeChannelsSnapshot() map[string][]string {
	return snapshotTypeChannels()
}

// TypeChannelsFor 返回某个类型允许的通道。
// 没单独配过的类型 = 站点开着的全部通道（等价于旧行为，不需要迁移）。
func TypeChannelsFor(notifyType string) []string {
	configured := snapshotTypeChannels()
	if channels, ok := configured[strings.TrimSpace(notifyType)]; ok {
		return channels
	}
	if category := dto.NotifyCategory(notifyType); category != notifyType {
		if channels, ok := configured[category]; ok {
			return channels
		}
	}
	// 没配过且目录把它标成默认关：等价于一个通道都不勾（整类停发）。
	if descriptor, ok := DescriptorFor(notifyType); ok {
		if descriptor.DefaultDisabled {
			return []string{}
		}
		if descriptor.DefaultChannels != nil {
			out := make([]string, 0, len(descriptor.DefaultChannels))
			for _, key := range descriptor.DefaultChannels {
				if IsChannel(key) {
					out = append(out, key)
				}
			}
			return out
		}
	}
	out := make([]string, 0, 5)
	for _, channel := range Channels() {
		out = append(out, channel.Key)
	}
	return out
}

// TypeChannelAllowed 报告某条通道能不能用于这个类型。
// 站内消息也在此列：管理员可以整类关掉（一个通道都不勾 = 这类不发），
// 这与"用户侧不能自己去关站内"是两回事 —— 用户那层是渠道总闸，这里是站点按类型分的路由。
func TypeChannelAllowed(notifyType string, channel string) bool {
	return slices.Contains(TypeChannelsFor(notifyType), channel)
}
