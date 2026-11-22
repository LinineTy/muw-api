// @muw-owned
// 管理员自定义通知投递：选人 → 写标题正文 → 走站内 / 邮件。
//
// 默认尊重用户自己的通知设置（只发用户开着的通道），可选择强制忽略；
// 未激活账号默认不在发信范围，必须显式勾选才会覆盖。
package service

import (
	"fmt"
	"html"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/notification_setting"
)

const (
	// AdminNoticeType 是管理员自定义通知的落库类型（站内消息按它分类）。
	AdminNoticeType = "admin_notice"
	// AdminNoticeMaxRecipients 单次投递的人数上限：邮件是串行发的，再大就会顶到网关超时。
	AdminNoticeMaxRecipients = 100
	adminNoticeMaxTitleRunes = 120
	adminNoticeMaxBodyRunes  = 5000
	adminNoticeMaxReported   = 50
)

// AdminNoticeRequest 是一次自定义投递的入参。
type AdminNoticeRequest struct {
	UserIds            []int    `json:"user_ids"`
	Title              string   `json:"title"`
	Body               string   `json:"body"`
	Channels           []string `json:"channels"`
	Force              bool     `json:"force"`
	IncludeUnactivated bool     `json:"include_unactivated"`
}

// AdminNoticeSkip 是被跳过的用户及原因。
type AdminNoticeSkip struct {
	UserId   int    `json:"user_id"`
	Username string `json:"username"`
	Reason   string `json:"reason"`
}

// AdminNoticeResult 汇总一次投递的结果；Skipped 只回前若干条，计数看 SkippedTotal。
type AdminNoticeResult struct {
	Requested   int `json:"requested"`
	Delivered   int `json:"delivered"`
	Web         int `json:"web"`
	Email       int `json:"email"`
	WebFailed   int `json:"web_failed"`
	EmailFailed int `json:"email_failed"`
	// Channels 是这次实际生效的通道（去重后），审计按它记录。
	Channels     []string          `json:"channels"`
	SkippedTotal int               `json:"skipped_total"`
	Skipped      []AdminNoticeSkip `json:"skipped"`
}

// DeliverAdminNotice 给指定用户投递一条自定义通知。
func DeliverAdminNotice(req AdminNoticeRequest) (*AdminNoticeResult, error) {
	title := strings.TrimSpace(req.Title)
	body := strings.TrimSpace(req.Body)
	if title == "" || body == "" {
		return nil, common.NewMessage("标题和正文不能为空")
	}
	if utf8.RuneCountInString(title) > adminNoticeMaxTitleRunes {
		return nil, common.NewMessage(fmt.Sprintf("标题不能超过 %d 个字符", adminNoticeMaxTitleRunes))
	}
	if utf8.RuneCountInString(body) > adminNoticeMaxBodyRunes {
		return nil, common.NewMessage(fmt.Sprintf("正文不能超过 %d 个字符", adminNoticeMaxBodyRunes))
	}

	channels, err := normalizeAdminNoticeChannels(req.Channels)
	if err != nil {
		return nil, err
	}

	ids := make([]int, 0, len(req.UserIds))
	seen := make(map[int]bool, len(req.UserIds))
	for _, id := range req.UserIds {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, common.NewMessage("请至少选择一个用户")
	}
	if len(ids) > AdminNoticeMaxRecipients {
		return nil, common.NewMessage(fmt.Sprintf("单次最多投递 %d 个用户", AdminNoticeMaxRecipients))
	}

	var users []model.User
	if err := model.DB.
		Select("id", "username", "display_name", "email", "notify_email", "role", "setting", "status", "activated").
		Where("id IN ?", ids).
		Find(&users).Error; err != nil {
		return nil, err
	}
	found := make(map[int]model.User, len(users))
	for _, user := range users {
		found[user.Id] = user
	}

	result := &AdminNoticeResult{
		Requested: len(ids),
		Channels:  channels,
		Skipped:   make([]AdminNoticeSkip, 0, 4),
	}
	skip := func(userId int, username string, reason string) {
		result.SkippedTotal++
		if len(result.Skipped) < adminNoticeMaxReported {
			result.Skipped = append(result.Skipped, AdminNoticeSkip{UserId: userId, Username: username, Reason: reason})
		}
	}

	siteEmail := notification_setting.ChannelEnabled(dto.NotifyTypeEmail)

	for _, id := range ids {
		user, ok := found[id]
		if !ok {
			skip(id, "", "not_found")
			continue
		}
		if user.Status != common.UserStatusEnabled {
			skip(user.Id, user.Username, "disabled")
			continue
		}
		if user.Activated != 1 && !req.IncludeUnactivated {
			skip(user.Id, user.Username, "unactivated")
			continue
		}

		setting := user.GetSetting()
		allowed := make(map[string]bool, 2)
		if req.Force {
			for _, channel := range channels {
				allowed[channel] = true
			}
		} else {
			for _, channel := range setting.EffectiveChannels(AdminNoticeType) {
				allowed[channel] = true
			}
		}

		delivered := false
		reason := ""
		markSkip := func(r string) {
			if reason == "" {
				reason = r
			}
		}
		if containsChannel(channels, dto.NotifyTypeWeb) && allowed[dto.NotifyTypeWeb] {
			if err := model.CreateUserNotification(user.Id, AdminNoticeType, title, body); err != nil {
				common.SysError(fmt.Sprintf("[AdminNotice] failed to store in-app notice for user %d: %s", user.Id, err.Error()))
				result.WebFailed++
				markSkip("web_failed")
			} else {
				result.Web++
				delivered = true
			}
		}
		if containsChannel(channels, dto.NotifyTypeEmail) && allowed[dto.NotifyTypeEmail] {
			address := strings.TrimSpace(setting.NotificationEmail)
			if address == "" {
				address = strings.TrimSpace(user.NotificationEmail())
			}
			switch {
			case !siteEmail:
				markSkip("site_email_disabled")
			case address == "":
				markSkip("email_missing")
			default:
				if err := common.SendEmail(title, address, adminNoticeBodyHTML(body)); err != nil {
					common.SysError(fmt.Sprintf("[AdminNotice] failed to send email to user %d: %s", user.Id, err.Error()))
					result.EmailFailed++
					markSkip("email_failed")
				} else {
					result.Email++
					delivered = true
				}
			}
		}
		if delivered {
			result.Delivered++
			continue
		}
		if reason == "" {
			reason = "channel_preference"
		}
		skip(user.Id, user.Username, reason)
	}
	return result, nil
}

// adminNoticeBodyHTML 把纯文本正文转成邮件 HTML：先转义再保留换行，
// 否则管理员写的多行通知在邮件里会挤成一段。
func adminNoticeBodyHTML(body string) string {
	escaped := html.EscapeString(strings.ReplaceAll(body, "\r\n", "\n"))
	return "<p>" + strings.ReplaceAll(escaped, "\n", "<br>") + "</p>"
}

func normalizeAdminNoticeChannels(input []string) ([]string, error) {
	out := make([]string, 0, 2)
	seen := map[string]bool{}
	for _, channel := range input {
		channel = strings.TrimSpace(channel)
		if channel != dto.NotifyTypeWeb && channel != dto.NotifyTypeEmail {
			continue
		}
		if seen[channel] {
			continue
		}
		seen[channel] = true
		out = append(out, channel)
	}
	if len(out) == 0 {
		return nil, common.NewMessage("请至少选择一条通道（站内消息或邮件）")
	}
	return out, nil
}

func containsChannel(channels []string, target string) bool {
	for _, channel := range channels {
		if channel == target {
			return true
		}
	}
	return false
}
