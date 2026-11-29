// @muw-owned
package model

import "github.com/QuantumNous/new-api/common"

// GetRootUser 返回 root 用户。上游重构时删掉了该辅助函数，
// 本项目 的探活告警（service/probe_guard.go）与风控判定仍在使用。
func GetRootUser() (user *User) {
	DB.Where("role = ?", common.RoleRootUser).First(&user)
	return user
}
