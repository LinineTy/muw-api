// @muw-owned
package common

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeApiDomains(t *testing.T) {
	// 结尾的点是合法 FQDN 写法，配置里带上它也要归一化掉，否则永远匹配不上请求 Host。
	got := NormalizeApiDomains([]string{" HTTPS://Api.Example.com/ ", "api.example.com", "", "eu.api.example.com", "https://eu.api.example.com.", "api.example.com."})
	assert.Equal(t, []string{"api.example.com", "eu.api.example.com"}, got)
	assert.Equal(t, []string{}, NormalizeApiDomains(nil))
}

func TestSplitApiDomainHost(t *testing.T) {
	prev := ApiDomains
	defer func() { ApiDomains = prev }()

	ApiDomains = nil
	_, matched := SplitApiDomainHost("abc.api.example.com")
	assert.False(t, matched, "未配置域名时一律不匹配")

	ApiDomains = []string{"api.example.com", "eu.api.example.com"}
	cases := []struct {
		host    string
		label   string
		matched bool
	}{
		{"api.example.com", "", true},
		{"API.Example.COM", "", true},
		{"abcdefgh.api.example.com", "abcdefgh", true},
		{"abcdefgh.api.example.com:443", "abcdefgh", true},
		{"abcdefgh.api.example.com.", "abcdefgh", true},
		{"api.example.com.", "", true},
		{"abcdefgh.eu.api.example.com", "abcdefgh", true},
		{"eu.api.example.com", "", true},
		{"a.b.api.example.com", "", false},
		{"api.example.com.evil.test", "", false},
		{"example.com", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		hostLabel, ok := SplitApiDomainHost(tc.host)
		assert.Equal(t, tc.matched, ok, tc.host)
		assert.Equal(t, tc.label, hostLabel, tc.host)
	}
}

func TestGenerateApiLabel(t *testing.T) {
	seen := make(map[string]struct{}, 200)
	for i := 0; i < 200; i++ {
		label := GenerateApiLabel()
		assert.Len(t, label, apiLabelLength)
		for _, r := range label {
			assert.True(t, strings.ContainsRune(apiLabelAlphabet, r), "unexpected rune %q", r)
		}
		seen[label] = struct{}{}
	}
	assert.Greater(t, len(seen), 190, "标签重复过多，随机性不足")
}
