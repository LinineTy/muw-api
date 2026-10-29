// @muw-owned
// 通知通道注册表与「整条通道」的站点级开关。
//
// 用户侧有一套「类型 × 通道」的矩阵（个人设置），站点侧只有一层更粗的闸门：
// 管理员可以整条掐掉某个通道，掐掉后该通道对所有类型、所有用户都不再投递，
// 用户侧的勾选保留但不生效（恢复通道后按原样继续）。
package notification_setting

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/relaykit/dto"
)

// ChannelsOptionKey 是整条通道站点开关的 options 键。
const ChannelsOptionKey = "notify.channels"

// ChannelInfo 描述一条投递通道，也就是用户矩阵里的一列。
// Locked=true 表示用户侧不可关闭（站内消息：零配置、必然可达）。
type ChannelInfo struct {
	Key    string `json:"key"`
	Locked bool   `json:"locked"`
}

var channels = []ChannelInfo{
	{Key: dto.NotifyTypeWeb, Locked: true},
	{Key: dto.NotifyTypeEmail},
	{Key: dto.NotifyTypeWebhook},
	{Key: dto.NotifyTypeBark},
	{Key: dto.NotifyTypeGotify},
}

var (
	channelMu     sync.RWMutex
	channelStates = map[string]bool{}
)

// Channels 返回全部通道（顺序固定，界面列顺序以此为准）。
func Channels() []ChannelInfo {
	out := make([]ChannelInfo, len(channels))
	copy(out, channels)
	return out
}

// IsChannel 报告 key 是否为受支持的通道。
func IsChannel(key string) bool {
	for _, ch := range channels {
		if ch.Key == key {
			return true
		}
	}
	return false
}

// ParseChannelStates 解析站点通道开关。缺省即开启，只有显式 false 才是关闭。
func ParseChannelStates(value string) (map[string]bool, error) {
	out := map[string]bool{}
	value = strings.TrimSpace(value)
	if value == "" || value == "null" {
		return out, nil
	}
	if err := json.Unmarshal([]byte(value), &out); err != nil {
		return nil, fmt.Errorf("通知通道开关不是合法 JSON：%v", err)
	}
	for key := range out {
		if !IsChannel(key) {
			return nil, fmt.Errorf("未知的通知通道“%s”", key)
		}
	}
	return out, nil
}

// SetChannelStatesFromJSONString 解析并替换当前通道开关（options 加载与保存共用）。
func SetChannelStatesFromJSONString(value string) error {
	parsed, err := ParseChannelStates(value)
	if err != nil {
		return err
	}
	channelMu.Lock()
	channelStates = parsed
	channelMu.Unlock()
	return nil
}

// ChannelEnabled 报告某条通道在站点层面是否仍然开放。
func ChannelEnabled(key string) bool {
	channelMu.RLock()
	defer channelMu.RUnlock()
	if enabled, ok := channelStates[key]; ok {
		return enabled
	}
	return true
}

// ChannelStates 返回全部通道的开关状态（含未显式配置的默认 true）。
func ChannelStates() map[string]bool {
	snapshot := snapshotChannelStates()
	out := make(map[string]bool, len(channels))
	for _, ch := range channels {
		enabled, ok := snapshot[ch.Key]
		if !ok {
			enabled = true
		}
		out[ch.Key] = enabled
	}
	return out
}

func snapshotChannelStates() map[string]bool {
	channelMu.RLock()
	defer channelMu.RUnlock()
	out := make(map[string]bool, len(channelStates))
	for k, v := range channelStates {
		out[k] = v
	}
	return out
}

// EncodeChannelStates 序列化通道开关；全部开启时存空对象，等价于默认。
func EncodeChannelStates(m map[string]bool) (string, error) {
	cleaned := map[string]bool{}
	for key, enabled := range m {
		if !IsChannel(key) {
			return "", fmt.Errorf("未知的通知通道“%s”", key)
		}
		if !enabled {
			cleaned[key] = false
		}
	}
	if len(cleaned) == 0 {
		return "{}", nil
	}
	raw, err := json.Marshal(cleaned)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// ChannelLocked 报告通道是否被站点锁定为「用户不可关闭」。
func ChannelLocked(key string) bool {
	for _, ch := range channels {
		if ch.Key == key {
			return ch.Locked
		}
	}
	return false
}
