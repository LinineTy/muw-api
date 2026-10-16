// @muw-owned
package controller

import (
	"fmt"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 探测靶子解析顺序：账户 base_url → 账户绑定渠道的 base_url → 渠道类型默认上游。
// ⚠️ 2026-10-17 生产反馈"mihomo 节点全是探测失败"：当时只看账户 base_url，而
// OpenCode Zen 账户不填 base_url ⇒ 这些出口永远没靶子（手动探测报错、定时探测跳过）。
func TestProxyProbeTarget(t *testing.T) {
	previous := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Proxy{}, &model.Account{}, &model.Channel{}, &model.ChannelAccount{}))
	model.DB = db
	t.Cleanup(func() { model.DB = previous })

	// 每条出口给不同端口：GetAccountsByProxy 还会按地址 key 兜底匹配，同址会互相串味
	portSeq := 7900
	newProxy := func(name string) *model.Proxy {
		portSeq++
		proxy := &model.Proxy{Name: name, Type: "http", Host: "10.0.0.1", Port: portSeq, Enabled: true}
		require.NoError(t, model.CreateProxy(proxy))
		return proxy
	}
	newAccount := func(name string, proxyId int, baseURL string) *model.Account {
		setting := fmt.Sprintf(`{"proxy_id":%d}`, proxyId)
		account := &model.Account{Name: name, Type: constant.ChannelTypeOpenCodeZen, Status: 1, Setting: &setting}
		if baseURL != "" {
			account.BaseURL = &baseURL
		}
		require.NoError(t, model.DB.Create(account).Error)
		return account
	}
	newChannel := func(name, baseURL string, accountId int) {
		channel := &model.Channel{Name: name, Type: constant.ChannelTypeOpenCodeZen, Key: ""}
		if baseURL != "" {
			channel.BaseURL = &baseURL
		}
		require.NoError(t, model.DB.Create(channel).Error)
		if accountId > 0 {
			require.NoError(t, model.DB.Create(&model.ChannelAccount{
				ChannelId: channel.Id, AccountId: accountId, Enabled: true,
			}).Error)
		}
	}

	t.Run("账户自己的 base_url 优先", func(t *testing.T) {
		proxy := newProxy("p-own")
		newAccount("acc-own", proxy.Id, "https://own.example/v1")
		assert.Equal(t, "https://own.example/v1", proxyProbeTarget(proxy))
	})

	t.Run("账户没配时退到渠道类型默认上游（Zen 场景）", func(t *testing.T) {
		proxy := newProxy("p-zen")
		account := newAccount("acc-zen", proxy.Id, "")
		newChannel("zen-default", "", account.Id)
		assert.Equal(t, "https://opencode.ai/inference", proxyProbeTarget(proxy))
	})

	t.Run("渠道自己配了 base_url 就用渠道的", func(t *testing.T) {
		proxy := newProxy("p-channel")
		account := newAccount("acc-channel", proxy.Id, "")
		newChannel("zen-custom", "https://zen.mirror.example/v1", account.Id)
		assert.Equal(t, "https://zen.mirror.example/v1", proxyProbeTarget(proxy))
	})

	t.Run("没有任何账户/渠道可解析时返回空", func(t *testing.T) {
		// 出口没被任何账户引用
		assert.Empty(t, proxyProbeTarget(newProxy("p-empty")))

		// 账户引用了出口，但既没配 base_url、也没绑任何渠道
		lone := newProxy("p-lone")
		newAccount("acc-lone", lone.Id, "")
		assert.Empty(t, proxyProbeTarget(lone))
	})
}
