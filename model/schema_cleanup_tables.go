// @muw-owned
package model

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// deadTable 是一次性删除的历史表：模型里已无对应结构、代码里零引用，只剩库里的数据。
type deadTable struct {
	Table string
	Why   string
}

// deadTables 是确认可以整体丢弃的历史表。判定方法与 deadColumns 相同（逐表对模型 +
// 全仓确认零引用）；表里若有需要留档的数据，先手工导出一份再发版。
var deadTables = []deadTable{
	{"channel_test_records_bak_0831", "2026-08-31 手工快照的渠道测试记录（592 行），正式数据在 channel_test_records；代码零引用"},
}

// migrationDropDeadTables 一次性删除 deadTables，由 261021-drop-dead-tables 迁移调用。
// 幂等：表不存在即跳过。删除前把行数记进日志，事后可追查。
func migrationDropDeadTables(db *gorm.DB) error {
	for _, t := range deadTables {
		if !db.Migrator().HasTable(t.Table) {
			continue
		}
		var rows int64
		if err := db.Table(t.Table).Count(&rows).Error; err != nil {
			rows = -1
		}
		if err := db.Exec("DROP TABLE " + t.Table).Error; err != nil {
			return fmt.Errorf("drop table %s: %w", t.Table, err)
		}
		common.SysLog(fmt.Sprintf("dropped dead table %s (%d 行；依据：%s)", t.Table, rows, t.Why))
	}
	return nil
}
