// @muw-owned
package controller

import (
	"context"
	"fmt"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 一条出口下挂多个账户时，探测只按出口做一次：结果落在出口上，账户只是被联动停/恢复。
func TestProxyHealthProbesEachProxyOnce(t *testing.T) {
	previous := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Proxy{}, &model.Account{}, &model.Channel{}, &model.ChannelAccount{}))
	model.DB = db
	t.Cleanup(func() { model.DB = previous })

	proxy := &model.Proxy{Name: "probe-once", Type: "http", Host: "10.20.30.77", Port: 17990, Enabled: true, ProbeMethod: "http"}
	require.NoError(t, model.CreateProxy(proxy))
	for i := 0; i < 3; i++ {
		setting := fmt.Sprintf(`{"proxy_id":%d}`, proxy.Id)
		require.NoError(t, db.Create(&model.Account{
			Name: fmt.Sprintf("probe-once-%d", i), Type: constant.ChannelTypeOpenCodeZen, Status: 1, Setting: &setting,
		}).Error)
	}

	probed := map[int]int{}
	original := proxyHealthProbe
	proxyHealthProbe = func(ctx context.Context, p *model.Proxy) (bool, string, string, int64, bool, []proxyProbeResult) {
		probed[p.Id]++
		return true, "", "https://example.com", 5, false, nil
	}
	t.Cleanup(func() { proxyHealthProbe = original })

	stats, err := runProxyHealthCheck(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, probed[proxy.Id], "出口下挂 3 个账户，本轮只应探测 1 次")
	assert.Equal(t, 1, stats["checked"])
}
