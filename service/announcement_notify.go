// @muw-owned
package service

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/console_setting"

	"github.com/bytedance/gopkg/util/gopool"
)

var announcementDispatchRunning atomic.Bool

// StartAnnouncementNotifier 启动公告群发检查：首次运行先把现有公告记为“已发”，
// 避免升级后把历史公告全站重发一遍；之后每分钟检查一次有没有到点的新公告。
func StartAnnouncementNotifier() {
	gopool.Go(func() {
		seedAnnouncementBaseline()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			DispatchDueAnnouncements()
		}
	})
}

// seedAnnouncementBaseline 在首次部署时把当前公告全部标记为已处理（不发通知）。
func seedAnnouncementBaseline() {
	count, err := model.CountAnnouncementDispatches()
	if err != nil || count > 0 {
		return
	}
	for _, item := range console_setting.GetAnnouncements() {
		hash, ok := announcementHash(item)
		if !ok {
			continue
		}
		_, _ = model.ReserveAnnouncementDispatch(hash)
	}
}

// DispatchDueAnnouncements 把已到发布时间、尚未群发的公告发给所有启用用户。
func DispatchDueAnnouncements() {
	if !announcementDispatchRunning.CompareAndSwap(false, true) {
		return
	}
	defer announcementDispatchRunning.Store(false)

	now := time.Now()
	for _, item := range console_setting.GetAnnouncements() {
		hash, ok := announcementHash(item)
		if !ok {
			continue
		}
		content, _ := item["content"].(string)
		publishDate, _ := item["publishDate"].(string)
		published, err := time.Parse(time.RFC3339, publishDate)
		if err != nil || published.After(now) {
			continue
		}
		reserved, err := model.ReserveAnnouncementDispatch(hash)
		if err != nil {
			common.SysLog(common.LogText("failed to reserve announcement dispatch: %s", err.Error()))
			continue
		}
		if !reserved {
			continue
		}
		broadcastAnnouncement(hash, content, item, published)
	}
}

func announcementHash(item map[string]any) (string, bool) {
	content, _ := item["content"].(string)
	publishDate, _ := item["publishDate"].(string)
	kind, _ := item["type"].(string)
	if strings.TrimSpace(content) == "" || strings.TrimSpace(publishDate) == "" {
		return "", false
	}
	sum := sha256.Sum256([]byte(content + "|" + publishDate + "|" + kind))
	return fmt.Sprintf("%x", sum)[:32], true
}

func broadcastAnnouncement(hash, content string, item map[string]any, published time.Time) {
	note, _ := item["extra"].(string)
	body := strings.TrimSpace(content)
	if note != "" {
		body += "\n\n" + strings.TrimSpace(note)
	}
	date := published.Format("2006-01-02")
	title := "站点公告（" + date + "）"
	ids, err := model.ListEnabledUserIds()
	if err != nil {
		common.SysLog(common.LogText("failed to list users for announcement %s: %s", hash, err.Error()))
		return
	}
	vars := map[string]string{"title": title, "content": body, "date": date}
	for _, id := range ids {
		_ = NotifyUserEvent(id, dto.NotifyTypeAnnouncement, "站点公告："+date, body, vars, "announcement:"+hash)
	}
	common.SysLog(common.LogText("announcement %s dispatched to %d users", hash, len(ids)))
}

// NotifyApiDomainsChanged 站点专属 API 母域变化时通知所有有前缀的用户。
// 只在主地址（第一个域名）变化时发送，避免只是追加备用域也全站打扰。
func NotifyApiDomainsChanged(oldDomains, newDomains []string) {
	oldPrimary := ""
	if len(oldDomains) > 0 {
		oldPrimary = strings.TrimSpace(oldDomains[0])
	}
	newPrimary := ""
	if len(newDomains) > 0 {
		newPrimary = strings.TrimSpace(newDomains[0])
	}
	if oldPrimary == newPrimary {
		return
	}
	users, err := model.ListApiLabelUsers()
	if err != nil {
		common.SysLog(common.LogText("failed to list api label users: %s", err.Error()))
		return
	}
	now := time.Now().Format("2006-01-02 15:04")
	for _, u := range users {
		oldAddress := ""
		if oldPrimary != "" {
			oldAddress = u.ApiLabel + "." + oldPrimary
		}
		newAddress := ""
		if newPrimary != "" {
			newAddress = u.ApiLabel + "." + newPrimary
		}
		body := fmt.Sprintf("站点专属 API 母域已于 %s 变更。\n原地址：%s\n新地址：%s\n请及时更新客户端配置；旧地址可能已停止服务。", now, oldAddress, newAddress)
		_ = NotifyUserEvent(u.Id, dto.NotifyTypeApiDomainChange, "专属 API 地址已变更", body,
			map[string]string{"old_address": oldAddress, "new_address": newAddress, "time": now},
			fmt.Sprintf("api-domain:%s:%s:", oldPrimary, newPrimary)+u.ApiLabel)
	}
}
