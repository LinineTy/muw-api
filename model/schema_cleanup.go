// @muw-owned
package model

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// deadColumn 是一次性删除的历史列：模型里已无对应字段、代码里也搜不到引用，
// 只在数据库里留着一列（AutoMigrate 从不删列）。
type deadColumn struct {
	Table  string
	Column string
	Why    string
}

// deadColumns 是"已确认零读写方"的列清单。
//
// 判定方法：用 gorm schema.Parse 算出各模型应有的列，与生产 information_schema 逐表取
// 差集，再人工确认差集里每一列都没有裸 SQL / 老版本代码在读写。新增条目必须写清 Why，
// 拿不出依据的列不要加进来。
//
// ⚠️ DROP COLUMN 不可逆：执行后回滚到旧镜像会因 unknown column 直接起不来，只能靠升级前
// 的数据库备份还原。发版前确认有当天 dump。
var deadColumns = []deadColumn{
	{"channels", "coding_plan_provider", "编码套餐配置已迁到 accounts，渠道侧模型已无该字段"},
	{"channels", "coding_plan_key", "同上：套餐密钥挂在账户上"},
	{"channels", "coding_plan_auto_control", "同上：自动启停只读账户字段"},
	{"channels", "coding_plan_disable_threshold", "同上"},
	{"channels", "coding_plan_enable_threshold", "同上"},
	{"channels", "disable_keywords", "迁到 accounts.disable_keywords 后渠道侧残留"},
	{"channels", "disable_status_codes", "迁到 accounts.disable_status_codes 后渠道侧残留"},
	{"oidc_consents", "silent", "同意页每次都问，该「不再询问」字段已无读写方"},
}

// migrationDropDeadColumns 一次性删除 deadColumns，由 261021-drop-dead-columns 迁移调用。
// 幂等：列不存在即跳过——MySQL 的 DDL 隐式提交可能让部分列先落地，重跑时自动跳过已删的列。
func migrationDropDeadColumns(db *gorm.DB) error {
	for _, c := range deadColumns {
		exists, err := columnExistsRaw(db, c.Table, c.Column)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		// 先把"丢掉多少非空值"记下来，事后追查有据可依。
		var nonNull int64
		if err := db.Table(c.Table).Where(c.Column + " IS NOT NULL").Count(&nonNull).Error; err != nil {
			nonNull = -1
		}
		stmt := fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", c.Table, c.Column)
		if err := db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("drop %s.%s: %w", c.Table, c.Column, err)
		}
		common.SysLog(fmt.Sprintf("dropped dead column %s.%s (丢弃非空值 %d 行；依据：%s)",
			c.Table, c.Column, nonNull, c.Why))
	}
	return nil
}

// columnExistsRaw 判断列是否存在。不走 Migrator().HasColumn：目标列已从模型里删掉，
// 按字段名去问会让 gorm 先做字段解析。表不存在时返回 false（新库无需清理）。
func columnExistsRaw(db *gorm.DB, table, column string) (bool, error) {
	if db.Dialector.Name() == "mysql" {
		var n int64
		err := db.Raw(`SELECT COUNT(*) FROM information_schema.columns
			WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`,
			table, column).Scan(&n).Error
		if err != nil {
			return false, err
		}
		return n > 0, nil
	}
	var cols []struct {
		Name string `gorm:"column:name"`
	}
	if err := db.Raw("PRAGMA table_info(" + table + ")").Scan(&cols).Error; err != nil {
		return false, err
	}
	for _, c := range cols {
		if c.Name == column {
			return true, nil
		}
	}
	return false, nil
}
