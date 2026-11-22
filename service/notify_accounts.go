// @muw-owned
// 「按用户」通知视图：管理员要看的是「谁配了什么」，而不是「这条通道有谁」。
//
// 与 NotificationChannelUsers 的区别：那里按通道筛人，这里一行一个用户、
// 每行带全部通道的配置状态，并支持「已配置/未配置」「指定通道」两种筛选。
package service

import (
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

// NotifyAccountChannel 是某条通道在该用户身上的状态。
type NotifyAccountChannel struct {
	Configured bool `json:"configured"`
	// Detail 是打码后的收件地址/推送地址，没配为空。
	Detail string `json:"detail"`
}

// NotifyAccountRow 是「按用户」表格的一行。
type NotifyAccountRow struct {
	Id          int                             `json:"id"`
	Username    string                          `json:"username"`
	DisplayName string                          `json:"display_name"`
	Activated   bool                            `json:"activated"`
	Role        int                             `json:"role"`
	Channels    map[string]NotifyAccountChannel `json:"channels"`
}

// NotifyAccountsSummary 是筛选前的总体分布，供页面顶部展示。
type NotifyAccountsSummary struct {
	Total        int `json:"total"`
	Activated    int `json:"activated"`
	Unactivated  int `json:"unactivated"`
	EmailReady   int `json:"email_ready"`
	EmailMissing int `json:"email_missing"`
	AnyReady     int `json:"any_ready"`
	NoneReady    int `json:"none_ready"`
}

// NotifyAccountsQuery 是「按用户」视图的筛选条件。
type NotifyAccountsQuery struct {
	Keyword    string
	Activated  string // "1" 已激活 / "0" 未激活 / 其它 = 全部
	Channel    string // 只看某条通道；空 = 任意外发通道
	Configured string // "yes" / "no" / 其它 = 全部
	Page       int
	Size       int
}

// externalChannels 是需要用户自己配地址的通道；站内消息恒可用，不参与「是否配置」。
var externalChannels = []string{dto.NotifyTypeEmail, dto.NotifyTypeWebhook, dto.NotifyTypeBark, dto.NotifyTypeGotify}

func loadNotifyAccountsUsers() []model.User {
	var users []model.User
	if err := model.DB.
		Select("id", "username", "display_name", "email", "notify_email", "role", "setting", "activated").
		Where("status = ?", common.UserStatusEnabled).
		Order("id").
		Find(&users).Error; err != nil {
		common.SysLog(common.LogText("failed to load users for notification accounts: %s", err.Error()))
		return nil
	}
	return users
}

// NotificationAccounts 返回按用户的通知配置列表（分页）与筛选前的总体分布。
func NotificationAccounts(q NotifyAccountsQuery) (int, []NotifyAccountRow, NotifyAccountsSummary) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Size < 1 || q.Size > 100 {
		q.Size = 20
	}
	keyword := strings.ToLower(strings.TrimSpace(q.Keyword))
	q.Channel = strings.TrimSpace(q.Channel)
	q.Configured = strings.TrimSpace(q.Configured)

	summary := NotifyAccountsSummary{}
	matched := make([]NotifyAccountRow, 0, 64)
	for _, user := range loadNotifyAccountsUsers() {
		setting := user.GetSetting()
		if keyword != "" {
			haystack := strings.ToLower(strings.Join([]string{
				user.Username, user.DisplayName, user.Email, user.NotifyEmail, setting.NotificationEmail,
			}, " "))
			if !strings.Contains(haystack, keyword) {
				continue
			}
		}

		// 汇总在「激活 / 通道」筛选之前统计：页面顶部的分布不应随筛选条件跳变。
		emailReady := channelConfigured(dto.NotifyTypeEmail, user, setting)
		anyReady := false
		for _, channel := range externalChannels {
			if channelConfigured(channel, user, setting) {
				anyReady = true
				break
			}
		}
		summary.Total++
		if user.Activated == 1 {
			summary.Activated++
		} else {
			summary.Unactivated++
		}
		if emailReady {
			summary.EmailReady++
		} else {
			summary.EmailMissing++
		}
		if anyReady {
			summary.AnyReady++
		} else {
			summary.NoneReady++
		}

		if q.Activated == "1" && user.Activated != 1 {
			continue
		}
		if q.Activated == "0" && user.Activated == 1 {
			continue
		}

		row := NotifyAccountRow{
			Id:          user.Id,
			Username:    user.Username,
			DisplayName: user.DisplayName,
			Activated:   user.Activated == 1,
			Role:        user.Role,
			Channels:    map[string]NotifyAccountChannel{},
		}
		for _, channel := range externalChannels {
			configured := channelConfigured(channel, user, setting)
			detail := ""
			if configured {
				detail = maskNotifyEmail(emailForChannel(channel, user, setting))
			}
			row.Channels[channel] = NotifyAccountChannel{Configured: configured, Detail: detail}
		}

		// 通道筛选：选了具体通道就按该通道的配置状态过滤（「全部 + 邮件」= 有邮件地址
		// 的用户），否则单改通道筛选会变成空操作；没选通道时看「有没有任意一条外发通道」。
		if q.Channel != "" {
			configured := row.Channels[q.Channel].Configured
			switch q.Configured {
			case "yes":
				if !configured {
					continue
				}
			case "no":
				if configured {
					continue
				}
			default:
				if !configured {
					continue
				}
			}
		} else if q.Configured == "yes" || q.Configured == "no" {
			if (q.Configured == "yes") != anyReady {
				continue
			}
		}
		matched = append(matched, row)
	}

	sort.Slice(matched, func(i, j int) bool { return matched[i].Id < matched[j].Id })
	total := len(matched)
	start := (q.Page - 1) * q.Size
	if start >= total {
		return total, []NotifyAccountRow{}, summary
	}
	end := start + q.Size
	if end > total {
		end = total
	}
	return total, matched[start:end], summary
}

// emailForChannel 取某条通道的展示地址（仅邮件有地址）。
func emailForChannel(channel string, user model.User, setting dto.UserSetting) string {
	if channel != dto.NotifyTypeEmail {
		return ""
	}
	if addr := strings.TrimSpace(setting.NotificationEmail); addr != "" {
		return addr
	}
	return strings.TrimSpace(user.NotificationEmail())
}
