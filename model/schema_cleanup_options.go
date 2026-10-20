// @muw-owned
package model

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// deadOptionKeys 是一次性删除的历史配置项：对应功能已从代码里移除，没有任何地方再读写
// 这些键。判定方法：把生产 options 表的 key 逐个在仓库里搜，零命中即候选；再确认不是被
// 前缀拼接动态生成（如 config manager 用 <prefix>.<field> 组装）。
// 注意：只要结构体字段还在（哪怕功能已下线），配置管理器仍会读写，不能算死键。
var deadOptionKeys = []string{
	"checkin_setting.enabled", // 签到设置：结构体与页面均已移除
	"checkin_setting.max_quota",
	"checkin_setting.min_quota",
}

// migrationDropDeadOptions 一次性删除 deadOptionKeys，由 261021-drop-dead-options 调用。
// 幂等：键不存在即删除 0 行。
func migrationDropDeadOptions(db *gorm.DB) error {
	if !db.Migrator().HasTable("options") {
		return nil
	}
	for _, key := range deadOptionKeys {
		res := db.Exec("DELETE FROM `options` WHERE `key` = ?", key)
		if res.Error != nil {
			return fmt.Errorf("delete option %s: %w", key, res.Error)
		}
		if res.RowsAffected > 0 {
			common.SysLog(fmt.Sprintf("dropped dead option %s (%d 行)", key, res.RowsAffected))
		}
	}
	return nil
}
