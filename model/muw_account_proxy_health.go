// @muw-owned
package model

import (
	"encoding/json"
	"fmt"

	"github.com/QuantumNous/new-api/common"
)

// 账户 status 取值（与既有语义一致）：1 启用 / 2 自动停用 / 3 手动停用。
// 「自动停用」这个状态位同时被「停用规则」和「代理不可达」使用，靠 other_info.status_reason 区分。
const (
	muwAccountStatusEnabled      = 1
	muwAccountStatusAutoDisabled = 3
)

// GetAccountsWithProxy 取「配了代理、且归本任务管」的账户：
// 启用中的（要检查）+ 被本任务停用的（要复查恢复）。
func GetAccountsWithProxy() ([]*Account, error) {
	var accounts []*Account
	err := DB.Where("setting LIKE ? AND (status = ? OR (status = ? AND other_info LIKE ?))",
		`%"proxy"%`,
		muwAccountStatusEnabled,
		muwAccountStatusAutoDisabled,
		"%"+ChannelStatusReasonProxyUnreachable+"%").
		Order("id asc").Limit(200).Find(&accounts).Error
	return accounts, err
}

// AccountProxyURL 从账户 setting（自由 JSON）里取代理地址；没有就返回空串。
func AccountProxyURL(account *Account) string {
	if account == nil || account.Setting == nil || *account.Setting == "" {
		return ""
	}
	var parsed struct {
		Proxy string `json:"proxy"`
	}
	if err := json.Unmarshal([]byte(*account.Setting), &parsed); err != nil {
		return ""
	}
	return trimSpace(parsed.Proxy)
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\n' || s[0] == '\r' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 {
		c := s[len(s)-1]
		if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
			s = s[:len(s)-1]
			continue
		}
		break
	}
	return s
}

// AccountProxyFailStreak 连续失败次数（存在 other_info，无需迁移）。
func AccountProxyFailStreak(account *Account) int {
	info := account.GetOtherInfo()
	if v, ok := info["proxy_fail_streak"]; ok {
		switch n := v.(type) {
		case float64:
			return int(n)
		case int:
			return n
		}
	}
	return 0
}

// RecordAccountProxyResult 记录一次探测结果：
// 成功 ⇒ 清空失败计数；若当前是「代理不可达」停用态就恢复启用。
// 失败 ⇒ 累计计数；到阈值就停用该账户（只动状态与原因，不碰其它字段）。
func RecordAccountProxyResult(account *Account, ok bool, detail string, threshold int) (disabled bool, recovered bool) {
	info := account.GetOtherInfo()
	if ok {
		delete(info, "proxy_fail_streak")
		info["proxy_checked_at"] = common.GetTimestamp()
		if fmt.Sprint(info["status_reason"]) == ChannelStatusReasonProxyUnreachable {
			account.Status = muwAccountStatusEnabled
			info["status_reason"] = ChannelStatusReasonManualRuleRecovered
			recovered = true
		}
		account.SetOtherInfo(info)
		_ = DB.Model(&Account{}).Where("id = ?", account.Id).
			Updates(map[string]any{"status": account.Status, "other_info": account.OtherInfo}).Error
		return false, recovered
	}

	streak := AccountProxyFailStreak(account) + 1
	info["proxy_fail_streak"] = streak
	info["proxy_last_error"] = detail
	info["proxy_checked_at"] = common.GetTimestamp()
	if streak >= threshold && account.Status == muwAccountStatusEnabled {
		account.Status = muwAccountStatusAutoDisabled
		info["status_reason"] = ChannelStatusReasonProxyUnreachable
		info["status_time"] = common.GetTimestamp()
		disabled = true
	}
	account.SetOtherInfo(info)
	_ = DB.Model(&Account{}).Where("id = ?", account.Id).
		Updates(map[string]any{"status": account.Status, "other_info": account.OtherInfo}).Error
	return disabled, false
}
