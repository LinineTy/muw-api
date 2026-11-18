// @muw-owned
package service

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

// observeLoginDevice 记录网页登录设备；首次出现的 (IP, UA) 组合发一次新设备提醒。
// 同一组合只提醒一次（幂等键含设备摘要），第一次登录时不提醒。
func observeLoginDevice(userId int, ip, userAgent string) {
	ip = strings.TrimSpace(ip)
	ua := strings.TrimSpace(userAgent)
	if userId <= 0 || ip == "" || ua == "" {
		return
	}
	sum := sha256.Sum256([]byte(ua))
	uaHash := fmt.Sprintf("%x", sum)[:32]
	isNew, others, err := model.RecordLoginDevice(userId, ip, uaHash)
	if err != nil || !isNew || others <= 0 {
		return
	}
	device := summarizeUserAgent(ua)
	now := time.Now().Format("2006-01-02 15:04")
	content := fmt.Sprintf("你的账号于 %s 在新设备登录：%s，IP %s。\n如果是你本人，可以忽略这封通知；否则请立即修改密码。", now, device, ip)
	_ = NotifyUserEvent(userId, dto.NotifyTypeSecurityLogin, "新设备登录提醒", content,
		map[string]string{"time": now, "ip": ip, "device": device},
		fmt.Sprintf("login-device:%s:%s", ip, uaHash))
}

// summarizeUserAgent 给出人能读的设备描述；识别不出就截断原始 UA。
func summarizeUserAgent(ua string) string {
	browser := ""
	switch {
	case strings.Contains(ua, "Edg/"):
		browser = "Edge"
	case strings.Contains(ua, "Chrome/"):
		browser = "Chrome"
	case strings.Contains(ua, "Firefox/"):
		browser = "Firefox"
	case strings.Contains(ua, "Safari/"):
		browser = "Safari"
	}
	system := ""
	switch {
	case strings.Contains(ua, "Windows"):
		system = "Windows"
	case strings.Contains(ua, "Android"):
		system = "Android"
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"):
		system = "iOS"
	case strings.Contains(ua, "Mac OS X"):
		system = "macOS"
	case strings.Contains(ua, "Linux"):
		system = "Linux"
	}
	switch {
	case browser != "" && system != "":
		return browser + " on " + system
	case browser != "":
		return browser
	case system != "":
		return system
	}
	if len(ua) > 80 {
		return ua[:80]
	}
	return ua
}
