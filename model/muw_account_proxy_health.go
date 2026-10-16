// @muw-owned
package model

import (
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

// AccountProxyURL 返回账户当前实际在用的代理地址：proxy_id 优先（GetSetting 会解析成
// 地址），回退老 setting.proxy 字符串；都没有则空串。
func AccountProxyURL(account *Account) string {
	if account == nil {
		return ""
	}
	return trimSpace(account.GetSetting().Proxy)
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

// DisableAccountsForProxy 代理连续失败到阈值 ⇒ 停用该代理下的所有账户
// （status=3 + 原因 proxy unreachable，与「停用规则」共用状态位、靠原因区分）。
// 返回真正被停用的账户。
func DisableAccountsForProxy(proxy *Proxy, detail string) ([]*Account, error) {
	accounts, err := GetAccountsByProxy(proxy)
	if err != nil {
		return nil, err
	}
	now := common.GetTimestamp()
	disabled := make([]*Account, 0, len(accounts))
	for _, account := range accounts {
		if account == nil || account.Status != muwAccountStatusEnabled {
			continue
		}
		info := account.GetOtherInfo()
		info["status_reason"] = ChannelStatusReasonProxyUnreachable
		info["status_time"] = now
		info["proxy_last_error"] = detail
		info["proxy_checked_at"] = now
		account.SetOtherInfo(info)
		if err := DB.Model(&Account{}).Where("id = ?", account.Id).
			Updates(map[string]any{"status": muwAccountStatusAutoDisabled, "other_info": account.OtherInfo}).Error; err != nil {
			return disabled, err
		}
		account.Status = muwAccountStatusAutoDisabled
		disabled = append(disabled, account)
	}
	return disabled, nil
}

// RecoverAccountsForProxy 代理恢复 ⇒ 把因「代理不可达」停用的账户拉回启用（其它原因的
// 停用一概不碰）。返回真正恢复的账户。
func RecoverAccountsForProxy(proxy *Proxy) ([]*Account, error) {
	accounts, err := GetAccountsByProxy(proxy)
	if err != nil {
		return nil, err
	}
	now := common.GetTimestamp()
	recovered := make([]*Account, 0, len(accounts))
	for _, account := range accounts {
		if account == nil || account.Status != muwAccountStatusAutoDisabled {
			continue
		}
		info := account.GetOtherInfo()
		if fmt.Sprint(info["status_reason"]) != ChannelStatusReasonProxyUnreachable {
			continue
		}
		info["status_reason"] = ChannelStatusReasonManualRuleRecovered
		info["proxy_checked_at"] = now
		delete(info, "proxy_last_error")
		account.SetOtherInfo(info)
		if err := DB.Model(&Account{}).Where("id = ?", account.Id).
			Updates(map[string]any{"status": muwAccountStatusEnabled, "other_info": account.OtherInfo}).Error; err != nil {
			return recovered, err
		}
		account.Status = muwAccountStatusEnabled
		recovered = append(recovered, account)
	}
	return recovered, nil
}
