// @muw-owned
package common

import (
	crand "crypto/rand"
	"math/big"
	"strings"
)

const apiLabelAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

const apiLabelLength = 8

// GenerateApiLabel 生成用户专属 API 子域标签。
func GenerateApiLabel() string {
	buf := make([]byte, apiLabelLength)
	max := big.NewInt(int64(len(apiLabelAlphabet)))
	for i := range buf {
		n, err := crand.Int(crand.Reader, max)
		if err != nil {
			buf[i] = apiLabelAlphabet[0]
			continue
		}
		buf[i] = apiLabelAlphabet[n.Int64()]
	}
	return string(buf)
}

// NormalizeApiDomain 归一化单个母域：去协议、去路径、转小写、去空白。
func NormalizeApiDomain(raw string) string {
	domain := strings.ToLower(strings.TrimSpace(raw))
	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimPrefix(domain, "http://")
	if idx := strings.Index(domain, "/"); idx >= 0 {
		domain = domain[:idx]
	}
	// 结尾的点是合法的 FQDN 写法：配置里带上它，请求 Host 归一化后就永远匹配不上。
	return strings.TrimSuffix(domain, ".")
}

// NormalizeApiDomains 清洗母域列表：保序、去重、丢弃空项。顺序即优先级，第一项为主域。
func NormalizeApiDomains(raw []string) []string {
	normalized := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		domain := NormalizeApiDomain(item)
		if domain == "" {
			continue
		}
		if _, ok := seen[domain]; ok {
			continue
		}
		seen[domain] = struct{}{}
		normalized = append(normalized, domain)
	}
	return normalized
}

// PrimaryApiDomain 返回母域列表第一项，供界面展示；未配置返回空。
func PrimaryApiDomain() string {
	if len(ApiDomains) == 0 {
		return ""
	}
	return ApiDomains[0]
}

// SplitApiDomainHost 解析请求 Host 在专属 API 域体系里的位置。
func SplitApiDomainHost(host string) (label string, matched bool) {
	if len(ApiDomains) == 0 {
		return "", false
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if h, _, ok := strings.Cut(host, ":"); ok {
		host = h
	}
	// 结尾的点是合法的 FQDN 写法（api.example.com.）：不归一化的话母域匹配不上，
	// ApiDomainEnforce 就等于被一个点绕过。
	host = strings.TrimSuffix(host, ".")
	// 先做裸域精确匹配：母域列表存在嵌套（如 api.example.com 与 eu.api.example.com）时，
	// 裸域必须优先于子域标签，否则 eu.api.example.com 会被当成 api.example.com 上的 label=eu。
	for _, domain := range ApiDomains {
		if host == domain {
			return "", true
		}
	}
	for _, domain := range ApiDomains {
		suffix := "." + domain
		if !strings.HasSuffix(host, suffix) {
			continue
		}
		sub := strings.TrimSuffix(host, suffix)
		if sub == "" || strings.Contains(sub, ".") {
			continue
		}
		return sub, true
	}
	return "", false
}
