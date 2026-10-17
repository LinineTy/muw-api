// @muw-owned
package model

import "github.com/QuantumNous/new-api/common"

// GetRootUser 返回 root 用户。上游在通知开关那次重构里删掉了这个辅助函数，
// 本项目 的探活告警（service/probe_guard.go）与风控判定仍在用，故在本文件保留。
func GetRootUser() (user *User) {
	DB.Where("role = ?", common.RoleRootUser).First(&user)
	return user
}
