// @muw-owned
package controller

import (
	"fmt"
	"net"
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// 探测探测源：账户 base_url → 账户绑定渠道的 base_url → 渠道类型默认上游；都没有才退通用兜底探测源。
// ⚠️ 两条都来自 2026-10-17 的生产反馈：
//   - "mihomo 节点全是探测失败"：当时只看账户 base_url，而 OpenCode Zen 账户不填 base_url
//     ⇒ 这些出口永远没探测源（手动探测报错、定时探测跳过）；
//   - 兜底只能探活、不能替代真上游：出口 73 打 microsoft/apple/github 全 200，打 zen 却 000。
func TestProxyProbeSource(t *testing.T) {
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
		target, fallback := proxyProbeSource(proxy)
		assert.Equal(t, "https://own.example/v1", target)
		assert.False(t, fallback)
	})

	t.Run("账户没配时退到渠道类型默认上游（Zen 场景）", func(t *testing.T) {
		proxy := newProxy("p-zen")
		account := newAccount("acc-zen", proxy.Id, "")
		newChannel("zen-default", "", account.Id)
		target, fallback := proxyProbeSource(proxy)
		assert.Equal(t, "https://opencode.ai/inference", target)
		assert.False(t, fallback, "解析出真上游就不该用兜底探测源")
	})

	t.Run("渠道自己配了 base_url 就用渠道的", func(t *testing.T) {
		proxy := newProxy("p-channel")
		account := newAccount("acc-channel", proxy.Id, "")
		newChannel("zen-custom", "https://zen.mirror.example/v1", account.Id)
		target, _ := proxyProbeSource(proxy)
		assert.Equal(t, "https://zen.mirror.example/v1", target)
	})

	t.Run("解析不出上游时退通用兜底探测源并标记", func(t *testing.T) {
		require.NotEmpty(t, probeFallbackSources)

		// 出口没被任何账户引用
		target, fallback := proxyProbeSource(newProxy("p-empty"))
		assert.Equal(t, probeFallbackSources[0], target)
		assert.True(t, fallback)

		// 账户引用了出口，但既没配 base_url、也没绑任何渠道
		lone := newProxy("p-lone")
		newAccount("acc-lone", lone.Id, "")
		target, fallback = proxyProbeSource(lone)
		assert.Equal(t, probeFallbackSources[0], target)
		assert.True(t, fallback)
	})

	t.Run("兜底探测源要是境外也明确可达的大厂地址", func(t *testing.T) {
		for _, target := range probeFallbackSources {
			assert.Contains(t, target, "https://", target)
		}
		assert.Contains(t, probeFallbackSources[0], "microsoft.com")
	})
}

// 纯 TCP 那一档：端口活着要报 ok + 耗时；端口关掉要报 not ok。
func TestProbeProxyTCP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	_, portText, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)

	ok, ms := probeProxyTCP(&model.Proxy{Host: "127.0.0.1", Port: port})
	assert.True(t, ok, "监听着的端口应该报通")
	assert.GreaterOrEqual(t, ms, int64(0))

	require.NoError(t, listener.Close())
	closedOk, _ := probeProxyTCP(&model.Proxy{Host: "127.0.0.1", Port: port})
	assert.False(t, closedOk, "关掉的端口应该报不通")
}
