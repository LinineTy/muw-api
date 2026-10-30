// @muw-owned
// 投递失败留痕。
//
// 邮件 / Webhook / Bark / Gotify 发不出去时原先只写一行日志：设置页显示「最近
// 发送」一切正常，实际上邮件通道可能早就坏了。这里把最近的失败留在内存里，
// 设置页直接展示「哪一类通知、走哪条通道、什么原因」，不需要翻容器日志。
package notification_setting

import (
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// maxDeliveryFailures 只在内存里留最近这么多条，够看出问题就行。
const maxDeliveryFailures = 50

// DeliveryFailure 一次投递失败的记录。
type DeliveryFailure struct {
	At      int64  `json:"at"`
	Type    string `json:"type"`
	Channel string `json:"channel"`
	Reason  string `json:"reason"`
}

var (
	deliveryFailureMu sync.Mutex
	deliveryFailures  = make([]DeliveryFailure, 0, maxDeliveryFailures)
)

func init() {
	// 邮件是单入口发出去的（验证码、绑定、告警、通知都走 SendEmail），
	// 在这里挂一个回调就能把「所有邮件失败」一次收齐，不用逐个发信点去改。
	common.SetEmailFailureReporter(func(_, _ string, err error) {
		RecordDeliveryFailure("mail", "email", err.Error())
	})
}

// RecordDeliveryFailure 记一条投递失败（新的在前）。
func RecordDeliveryFailure(notifyType, channel, reason string) {
	deliveryFailureMu.Lock()
	defer deliveryFailureMu.Unlock()
	entry := DeliveryFailure{
		At:      time.Now().Unix(),
		Type:    notifyType,
		Channel: channel,
		Reason:  truncateRunes(reason, 300),
	}
	deliveryFailures = append([]DeliveryFailure{entry}, deliveryFailures...)
	if len(deliveryFailures) > maxDeliveryFailures {
		deliveryFailures = deliveryFailures[:maxDeliveryFailures]
	}
}

// RecentDeliveryFailures 返回最近的失败记录（新的在前）。
func RecentDeliveryFailures() []DeliveryFailure {
	deliveryFailureMu.Lock()
	defer deliveryFailureMu.Unlock()
	out := make([]DeliveryFailure, len(deliveryFailures))
	copy(out, deliveryFailures)
	return out
}

// ClearDeliveryFailuresForTest 清空（单测用）。
func ClearDeliveryFailuresForTest() {
	deliveryFailureMu.Lock()
	deliveryFailures = make([]DeliveryFailure, 0, maxDeliveryFailures)
	deliveryFailureMu.Unlock()
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
