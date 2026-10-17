// @muw-owned
package controller

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 探测源文本归一：去空行、去重、保序；不是完整 URL 直接报错；超上限报错。
func TestNormalizeProbeSources(t *testing.T) {
	normalized, err := normalizeProbeSources("  https://a.example/health \n\nhttps://a.example/health\nhttps://b.example/ \n")
	require.NoError(t, err)
	assert.Equal(t, "https://a.example/health\nhttps://b.example/", normalized)

	_, err = normalizeProbeSources("a.example/health")
	assert.Error(t, err, "没写协议的探测源要拦住")

	_, err = normalizeProbeSources("")
	assert.NoError(t, err, "空值代表按绑定账户自动解析，是可以的")

	tooMany := make([]string, 0, maxProbeSources+1)
	for i := 0; i <= maxProbeSources; i++ {
		tooMany = append(tooMany, "https://t"+strings.Repeat("x", i)+".example/")
	}
	_, err = normalizeProbeSources(strings.Join(tooMany, "\n"))
	assert.Error(t, err, "超过上限要拦住")
}

// 探测方式归一：只认 tcp / http；空与其它值都按"两档都跑"。
func TestNormalizeProbeMethodName(t *testing.T) {
	assert.Equal(t, "both", normalizeProbeMethodName(""))
	assert.Equal(t, "both", normalizeProbeMethodName("  both "))
	assert.Equal(t, "tcp", normalizeProbeMethodName("TCP"))
	assert.Equal(t, "http", normalizeProbeMethodName("http"))
	assert.Equal(t, "both", normalizeProbeMethodName("junk"))
}

// 每一档跑不跑：'both' 两档都跑，'tcp' 不打探测源，'http' 不握手。
func TestProbeMethodGates(t *testing.T) {
	assert.True(t, probeMethodRunsTCP(""))
	assert.True(t, probeMethodRunsHTTP(""))
	assert.True(t, probeMethodRunsTCP("tcp"))
	assert.False(t, probeMethodRunsHTTP("tcp"))
	assert.False(t, probeMethodRunsTCP("http"))
	assert.True(t, probeMethodRunsHTTP("http"))
}

func TestSplitProbeSources(t *testing.T) {
	assert.Empty(t, splitProbeSources(""))
	assert.Empty(t, splitProbeSources("\n  \n"))
	assert.Equal(t,
		[]string{"https://a.example/", "https://b.example/"},
		splitProbeSources("https://a.example/\n\n https://b.example/ \nhttps://a.example/"))
}

// 出口自己配了探测源就不再按绑定账户解析，也不标 fallback。
func TestProxyProbeSourcesPrefersConfigured(t *testing.T) {
	proxy := &model.Proxy{ProbeSources: "https://aliyun.example/health\nhttps://zen.example/health"}
	targets, fallback := proxyProbeSources(proxy)
	assert.Equal(t, []string{"https://aliyun.example/health", "https://zen.example/health"}, targets)
	assert.False(t, fallback)

	// 没配的情况下走自动解析（这条出口没有任何账户引用 ⇒ 落到通用兜底并标记）
	require.NotEmpty(t, probeFallbackSources)
	empty := &model.Proxy{Id: 0, Host: "10.255.255.1", Port: 65530}
	emptyTargets, emptyFallback := proxyProbeSources(empty)
	require.Len(t, emptyTargets, 1)
	assert.True(t, emptyFallback)
}
