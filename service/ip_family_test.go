// @muw-owned
package service

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/relaykit/dto"

	"github.com/stretchr/testify/require"
)

func TestNormalizeHTTPTransportPolicyIPFamily(t *testing.T) {
	require.Equal(t, dto.IPFamilyOnlyV6,
		NormalizeHTTPTransportPolicy(dto.ChannelSettings{IPFamily: " ONLY_V6 "}).IPFamily)
	require.Equal(t, dto.IPFamilyPreferV4,
		NormalizeHTTPTransportPolicy(dto.ChannelSettings{IPFamily: dto.IPFamilyPreferV4}).IPFamily)
	require.Equal(t, "", NormalizeHTTPTransportPolicy(dto.ChannelSettings{IPFamily: "nonsense"}).IPFamily,
		"不认识的值回落成不干预")
	require.Equal(t, "", NormalizeHTTPTransportPolicy(dto.ChannelSettings{}).IPFamily)
}

// only_* / prefer_* 的真实拨号行为：拿一个只监听 v4 的本地口当靶子。
func TestIPFamilyDialerBehaviour(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	addr := ln.Addr().String()

	dial := func(family string) error {
		fn := ipFamilyDialer(family)
		require.NotNil(t, fn)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		conn, err := fn(ctx, "tcp", addr)
		if err != nil {
			return err
		}
		return conn.Close()
	}

	require.NoError(t, dial(dto.IPFamilyOnlyV4), "only_v4 → v4 靶子连得上")
	require.Error(t, dial(dto.IPFamilyOnlyV6), "only_v6 → v4 靶子连不上")
	require.NoError(t, dial(dto.IPFamilyPreferV4), "prefer_v4 → 直接连上")
	require.NoError(t, dial(dto.IPFamilyPreferV6), "prefer_v6 → v6 失败后回落 v4")

	require.Nil(t, ipFamilyDialer(""), "空值 = 不干预")
	require.Nil(t, ipFamilyDialer("nonsense"), "不认识的值 = 不干预")
}

func TestApplyHTTPTransportPolicyWiresIPFamilyDialer(t *testing.T) {
	withFamily := &http.Transport{}
	applyHTTPTransportPolicy(withFamily, HTTPTransportPolicy{
		Protocol: dto.HTTPProtocolHTTP1, Shards: 1, IPFamily: dto.IPFamilyOnlyV4,
	})
	require.NotNil(t, withFamily.DialContext, "http1 分支也要挂上协议族拨号")

	plain := &http.Transport{}
	applyHTTPTransportPolicy(plain, HTTPTransportPolicy{Protocol: dto.HTTPProtocolHTTP1, Shards: 1})
	require.Nil(t, plain.DialContext, "没配偏好就不动 DialContext")
}
