// @muw-owned
package model

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 使用日志默认不列「系统拦截」行：开关关着只返回普通行，打开才带上；
// other 为 NULL/空串的旧行必须照常返回。
func TestGetAllLogsSystemRejectFilter(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Log{}))
	prev, prevLog := DB, LOG_DB
	DB, LOG_DB = db, db
	t.Cleanup(func() { DB, LOG_DB = prev, prevLog })

	rows := []*Log{
		{Type: LogTypeConsume, Content: "consume row", CreatedAt: 1000},
		{Type: LogTypeError, Content: "upstream 400 content filter", Other: `{"status_code":400}`, CreatedAt: 1001},
		{Type: LogTypeError, Content: "user group rate limit", Other: `{"system_reject":true,"error_code":"rate_limit_exceeded"}`, CreatedAt: 1002},
		{Type: LogTypeError, Content: "context overflow", Other: `{"context_window_exceeded":true}`, CreatedAt: 1003},
		{Type: LogTypeError, Content: "legacy row", Other: "", CreatedAt: 1004},
	}
	require.NoError(t, db.Create(&rows).Error)
	// 允许 NULL 的旧行：显式写入 NULL 模拟历史数据。
	require.NoError(t, db.Exec("UPDATE logs SET other = NULL WHERE content = ?", "legacy row").Error)

	visible, total, err := GetAllLogs(LogFilter{}, 0, 50)
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	contents := make([]string, 0, len(visible))
	for _, row := range visible {
		contents = append(contents, row.Content)
	}
	require.ElementsMatch(t, []string{"consume row", "upstream 400 content filter", "legacy row"}, contents)

	all, totalAll, err := GetAllLogs(LogFilter{IncludeSystemReject: true}, 0, 50)
	require.NoError(t, err)
	require.Equal(t, int64(5), totalAll)
	require.Len(t, all, 5)
}
