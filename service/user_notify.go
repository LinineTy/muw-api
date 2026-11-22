package service

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/notification_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

// NotifyRootUser 给 root 用户发一条通知（：账户恢复探测告警在用）。
func NotifyRootUser(t string, subject string, content string) {
	user := model.GetRootUser()
	if user == nil {
		return
	}
	err := NotifyUser(user.Id, user.NotificationEmail(), user.GetSetting(), dto.NewNotify(t, subject, content, nil))
	if err != nil {
		common.SysLog(common.LogText("failed to notify root user: %s", err.Error()))
	}
}

// NotifyChannelWatchers sends a channel notice (a channel disabled or enabled
// automatically, or a test of all channels finished) to every administrator
// who receives channel notices. Until they choose, the root user receives them
// and other administrators do not. render builds the subject and content in
// the recipient's saved language; an empty language means DEFAULT_LANGUAGE.
func NotifyChannelWatchers(notifyType string, vars map[string]string, render func(lang string) (subject string, content string)) {
	notifyAdmins(notifyType, vars, func(role int, setting dto.UserSetting) bool {
		if setting.ChannelNotifyEnabled != nil {
			return *setting.ChannelNotifyEnabled
		}
		return role == common.RoleRootUser
	}, render)
}

// NotifyUpstreamModelUpdateWatchers sends the upstream model update notice to
// every administrator who enabled it. render builds the subject and content in
// the recipient's saved language; an empty language means DEFAULT_LANGUAGE.
func NotifyUpstreamModelUpdateWatchers(render func(lang string) (subject string, content string)) {
	sentCount := notifyAdmins(dto.NotifyTypeChannelUpdate, nil, func(_ int, setting dto.UserSetting) bool {
		return setting.UpstreamModelUpdateNotifyEnabled
	}, render)
	common.SysLog(common.LogText("upstream model update notifications sent: %d", sentCount))
}

// notifyAdmins sends a notice to each enabled administrator for whom receives
// returns true, and returns how many notices it sent.
func notifyAdmins(notifyType string, vars map[string]string, receives func(role int, setting dto.UserSetting) bool, render func(lang string) (subject string, content string)) int {
	var users []model.User
	if err := model.DB.
		Select("id", "email", "notify_email", "role", "status", "setting").
		Where("status = ? AND role >= ?", common.UserStatusEnabled, common.RoleAdminUser).
		Find(&users).Error; err != nil {
		common.SysLog(common.LogText("failed to query administrators to notify: %s", err.Error()))
		return 0
	}

	sentCount := 0
	for _, user := range users {
		userSetting := user.GetSetting()
		if !receives(user.Role, userSetting) {
			continue
		}
		subject, content := render(userSetting.Language)
		if err := NotifyUser(user.Id, user.NotificationEmail(), userSetting, dto.NewNotify(notifyType, subject, content, nil).WithVars(vars)); err != nil {
			common.SysLog(common.LogText("failed to send notice %s to user %d: %s", notifyType, user.Id, err.Error()))
			continue
		}
		sentCount++
	}
	return sentCount
}

// NotifyAdmins 给所有启用中的管理员各发一条。站内消息由 NotifyUser 无条件落库，
// 外部通道按各自设置走 —— 用于"账户恢复探测持续失败"这类运维告警。
// 返回成功投递的人数（含被个人频控挡下的，那些人站内消息仍在库）。
func NotifyAdmins(notifyType string, subject string, content string) int {
	return NotifyAdminsVars(notifyType, nil, subject, content)
}

// NotifyAdminsVars 同 NotifyAdmins，额外带上命名占位符，供站点级模板覆盖使用。
func NotifyAdminsVars(notifyType string, vars map[string]string, subject string, content string) int {
	var users []model.User
	if err := model.DB.
		Select("id", "email", "notify_email", "role", "status", "setting").
		Where("status = ? AND role >= ?", common.UserStatusEnabled, common.RoleAdminUser).
		Find(&users).Error; err != nil {
		common.SysLog(common.LogText("failed to query admin users for notification: %s", err.Error()))
		return 0
	}
	sent := 0
	for _, user := range users {
		setting := user.GetSetting()
		// 运维告警必须能在网页消息窗口看到：管理员就算没勾「站内消息」也强制带上
		effective := setting.EffectiveNotifyTypes()
		hasWeb := false
		for _, typ := range effective {
			if typ == dto.NotifyTypeWeb {
				hasWeb = true
				break
			}
		}
		if !hasWeb {
			setting.NotifyTypes = append(append([]string{}, effective...), dto.NotifyTypeWeb)
		}
		if err := NotifyUser(user.Id, user.NotificationEmail(), setting,
			dto.NewNotify(notifyType, subject, content, nil).WithVars(vars)); err != nil {
			common.SysLog(common.LogText("failed to notify admin %d: %s", user.Id, err.Error()))
			continue
		}
		sent++
	}
	return sent
}

func NotifyUser(userId int, userEmail string, userSetting dto.UserSetting, data dto.Notify) error {
	// 站点级开关与模板覆盖都在这里收口：调用点不需要各自判断，新增通道也不会漏掉。
	rendered, disabled := notification_setting.Apply(data)
	if disabled {
		common.SysLog(common.LogText("notify type %s is disabled site-wide, skipped user %d", data.Type, userId))
		return nil
	}
	data = rendered
	// 站点「类型 × 通道」与用户渠道取交集之前，先把原始类型留住：
	// 下面 data.Type 会被收敛成分类，按分类算就分不出「探测」和「渠道测试」了。
	rawType := data.Type
	// 用户侧矩阵先收敛成这个类型的渠道集合，再按站点整条通道开关过滤
	notifyTypes := userSetting.EffectiveChannels(data.Type)

	// Check notification limit
	canSend, err := CheckNotificationLimit(userId, data.Type)
	if err != nil {
		common.SysLog(common.LogText("failed to check notification limit: %s", err.Error()))
		return err
	}
	if !canSend {
		return fmt.Errorf("notification limit exceeded for user %d with types %v", userId, notifyTypes)
	}
	// 频控已经按原始类型算过（渠道通知按「渠道 + 状态」分别计数），
	// 往下投递统一收敛成分类，站内消息、Webhook 与邮件看到的是同一种类型。
	data.Type = notification_setting.Category(data.Type)

	// 逐通道投递：站点整条掐掉的通道一律不发（用户侧无权覆盖，勾选保留）
	deliver := make([]string, 0, len(notifyTypes))
	for _, notifyType := range notifyTypes {
		if !notification_setting.ChannelEnabled(notifyType) {
			continue
		}
		// 站点可以按类型挑通道：探测只走站内、余额提醒只走邮件，都在这层拦
		if !notification_setting.TypeChannelAllowed(rawType, notifyType) {
			continue
		}
		deliver = append(deliver, notifyType)
	}
	if len(deliver) == 0 {
		common.SysLog(common.LogText("all channels for notify type %s are disabled site-wide, skipped user %d", data.Type, userId))
		return nil
	}

	// 缺配置的通道记日志跳过，单个通道失败不影响其它通道，返回第一个错误供调用方记日志。
	var firstErr error
	for _, notifyType := range deliver {
		if notifyType == dto.NotifyTypeWeb {
			// 站内消息恒在投递集合里（用户不可关闭，EffectiveChannels 会补回来）；落库失败不连累其它通道
			if err := model.CreateUserNotification(userId, data.Type, data.Title, renderPlainTextNotify(data)); err != nil {
				common.SysLog(common.LogText("failed to store in-app notification for user %d: %s", userId, err.Error()))
				if firstErr == nil {
					firstErr = err
				}
			}
			continue
		}
		if err := sendNotifyViaChannel(notifyType, userId, userEmail, userSetting, data); err != nil {
			common.SysLog(common.LogText("notify user %d via %s failed: %s", userId, notifyType, err.Error()))
			// 设置页要看得到「哪一类通知、走哪条通道、什么原因」没发出去
			notification_setting.RecordDeliveryFailure(data.Type, notifyType, err.Error())
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// sendNotifyViaChannel 按单个外部通道投递（email / webhook / bark / gotify）。
// 缺配置不算错误：用户可能刚勾上还没填，记日志后跳过。
func sendNotifyViaChannel(notifyType string, userId int, userEmail string, userSetting dto.UserSetting, data dto.Notify) error {
	switch notifyType {
	case dto.NotifyTypeEmail:
		// 优先使用设置中的通知邮箱，如果为空则使用用户的默认邮箱
		emailToUse := userSetting.NotificationEmail
		if emailToUse == "" {
			emailToUse = userEmail
		}
		if emailToUse == "" {
			common.SysLog(common.LogText("user %d has no email, skip sending email", userId))
			return nil
		}
		return sendEmailNotify(emailToUse, data)
	case dto.NotifyTypeWebhook:
		webhookURLStr := userSetting.WebhookUrl
		if webhookURLStr == "" {
			common.SysLog(common.LogText("user %d has no webhook url, skip sending webhook", userId))
			return nil
		}
		return SendWebhookNotify(webhookURLStr, userSetting.WebhookSecret, data)
	case dto.NotifyTypeBark:
		barkURL := userSetting.BarkUrl
		if barkURL == "" {
			common.SysLog(common.LogText("user %d has no bark url, skip sending bark", userId))
			return nil
		}
		return sendBarkNotify(barkURL, data)
	case dto.NotifyTypeGotify:
		gotifyUrl := userSetting.GotifyUrl
		gotifyToken := userSetting.GotifyToken
		if gotifyUrl == "" || gotifyToken == "" {
			common.SysLog(common.LogText("user %d has no gotify url or token, skip sending gotify", userId))
			return nil
		}
		return sendGotifyNotify(gotifyUrl, gotifyToken, userSetting.GotifyPriority, data)
	}
	return nil
}

// notifyLineBreak / notifyHTMLTag 把通知模板里的行内 HTML 收敛成纯文本：
// 站内消息的正文按纯文本渲染，模板带的 <br/> 与 <a href> 不能原样落库。
var (
	notifyLineBreak = strings.NewReplacer("<br/>", "\n", "<br />", "\n", "<br>", "\n")
	notifyHTMLTag   = regexp.MustCompile(`<[^>]*>`)
)

// renderNotifyPlaceholders 按出现顺序把 {{value}} 换成对应值（各通道共用同一套模板约定）。
func renderNotifyPlaceholders(data dto.Notify) string {
	content := data.Content
	for _, value := range data.Values {
		content = strings.Replace(content, dto.ContentValueParam, fmt.Sprintf("%v", value), 1)
	}
	return content
}

// renderPlainTextNotify 渲染站内消息正文：替换占位符后把行内 HTML 收敛成纯文本。
func renderPlainTextNotify(data dto.Notify) string {
	content := notifyLineBreak.Replace(renderNotifyPlaceholders(data))
	content = notifyHTMLTag.ReplaceAllString(content, "")
	return strings.TrimSpace(content)
}

func sendEmailNotify(userEmail string, data dto.Notify) error {
	return common.SendEmail(data.Title, userEmail, renderNotifyPlaceholders(data))
}

func sendBarkNotify(barkURL string, data dto.Notify) error {
	// 处理占位符
	content := data.Content
	for _, value := range data.Values {
		content = strings.Replace(content, dto.ContentValueParam, fmt.Sprintf("%v", value), 1)
	}

	// 替换模板变量
	finalURL := strings.ReplaceAll(barkURL, "{{title}}", url.QueryEscape(data.Title))
	finalURL = strings.ReplaceAll(finalURL, "{{content}}", url.QueryEscape(content))

	// 发送GET请求到Bark
	var req *http.Request
	var resp *http.Response
	var err error

	if system_setting.EnableWorker() {
		// 使用worker发送请求
		workerReq := &WorkerRequest{
			URL:    finalURL,
			Key:    system_setting.WorkerValidKey,
			Method: http.MethodGet,
			Headers: map[string]string{
				"User-Agent": "OneAPI-Bark-Notify/1.0",
			},
		}

		resp, err = DoWorkerRequest(workerReq)
		if err != nil {
			return fmt.Errorf("failed to send bark request through worker: %v", err)
		}
		defer resp.Body.Close()

		// 检查响应状态
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("bark request failed with status code: %d", resp.StatusCode)
		}
	} else {
		// SSRF防护：验证Bark URL（非Worker模式）
		if err := ValidateSSRFProtectedFetchURL(finalURL); err != nil {
			return fmt.Errorf("request reject: %v", err)
		}

		// 直接发送请求
		req, err = http.NewRequest(http.MethodGet, finalURL, nil)
		if err != nil {
			return fmt.Errorf("failed to create bark request: %v", err)
		}

		// 设置User-Agent
		req.Header.Set("User-Agent", "OneAPI-Bark-Notify/1.0")

		// 发送请求
		client := GetSSRFProtectedHTTPClient()
		resp, err = client.Do(req)
		if err != nil {
			return fmt.Errorf("failed to send bark request: %v", err)
		}
		defer resp.Body.Close()

		// 检查响应状态
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("bark request failed with status code: %d", resp.StatusCode)
		}
	}

	return nil
}

func sendGotifyNotify(gotifyUrl string, gotifyToken string, priority int, data dto.Notify) error {
	// 处理占位符
	content := data.Content
	for _, value := range data.Values {
		content = strings.Replace(content, dto.ContentValueParam, fmt.Sprintf("%v", value), 1)
	}

	// 构建完整的 Gotify API URL
	// 确保 URL 以 /message 结尾
	finalURL := strings.TrimSuffix(gotifyUrl, "/") + "/message?token=" + url.QueryEscape(gotifyToken)

	// Gotify优先级范围0-10，如果超出范围则使用默认值5
	if priority < 0 || priority > 10 {
		priority = 5
	}

	// 构建 JSON payload
	type GotifyMessage struct {
		Title    string `json:"title"`
		Message  string `json:"message"`
		Priority int    `json:"priority"`
	}

	payload := GotifyMessage{
		Title:    data.Title,
		Message:  content,
		Priority: priority,
	}

	// 序列化为 JSON
	payloadBytes, err := common.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal gotify payload: %v", err)
	}

	var req *http.Request
	var resp *http.Response

	if system_setting.EnableWorker() {
		// 使用worker发送请求
		workerReq := &WorkerRequest{
			URL:    finalURL,
			Key:    system_setting.WorkerValidKey,
			Method: http.MethodPost,
			Headers: map[string]string{
				"Content-Type": "application/json; charset=utf-8",
				"User-Agent":   "OneAPI-Gotify-Notify/1.0",
			},
			Body: payloadBytes,
		}

		resp, err = DoWorkerRequest(workerReq)
		if err != nil {
			return fmt.Errorf("failed to send gotify request through worker: %v", err)
		}
		defer resp.Body.Close()

		// 检查响应状态
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("gotify request failed with status code: %d", resp.StatusCode)
		}
	} else {
		// SSRF防护：验证Gotify URL（非Worker模式）
		if err := ValidateSSRFProtectedFetchURL(finalURL); err != nil {
			return fmt.Errorf("request reject: %v", err)
		}

		// 直接发送请求
		req, err = http.NewRequest(http.MethodPost, finalURL, bytes.NewBuffer(payloadBytes))
		if err != nil {
			return fmt.Errorf("failed to create gotify request: %v", err)
		}

		// 设置请求头
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		req.Header.Set("User-Agent", "NewAPI-Gotify-Notify/1.0")

		// 发送请求
		client := GetSSRFProtectedHTTPClient()
		resp, err = client.Do(req)
		if err != nil {
			return fmt.Errorf("failed to send gotify request: %v", err)
		}
		defer resp.Body.Close()

		// 检查响应状态
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("gotify request failed with status code: %d", resp.StatusCode)
		}
	}

	return nil
}
