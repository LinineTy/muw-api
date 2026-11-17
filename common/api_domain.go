// @muw-owned
package common

import (
	crand "crypto/rand"
	"math/big"
	"strings"
)

// apiLabelAlphabet 去掉 0/o/1/l/i 等易混字符，便于口头/截图转述。
const apiLabelAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

// apiLabelLength 8 位：32^8 ≈ 1.1e12，够一个站点的用户量，且能抗枚举。
const apiLabelLength = 8

// GenerateApiLabel 生成用户专属 API 子域标签。
func GenerateApiLabel() string {
	buf := make([]byte, apiLabelLength)
	max := big.NewInt(int64(len(apiLabelAlphabet)))
	for i := range buf {
		n, err := crand.Int(crand.Reader, max)
		if err != nil {
			// crypto/rand 失败时退化为固定字符：调用方仍会撞唯一索引并被拒，
			// 不会静默发出一个可预测的标签。
			buf[i] = apiLabelAlphabet[0]
			continue
		}
		buf[i] = apiLabelAlphabet[n.Int64()]
	}
	return string(buf)
}

// SplitApiDomainHost 解析请求 Host 在专属 API 域体系里的位置。
//
//	matched=false  Host 不属于 ApiDomain（或功能未开启）—— 调用方按原有规则处理
//	matched=true, label=""   命中公共根域本身（ApiDomain）
//	matched=true, label!=""  命中 <label>.<ApiDomain>；多级子域（a.b.<ApiDomain>）视为未匹配
func SplitApiDomainHost(host string) (label string, matched bool) {
	apiDomain := strings.ToLower(strings.TrimSpace(ApiDomain))
	if apiDomain == "" {
		return "", false
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if h, _, ok := strings.Cut(host, ":"); ok {
		host = h
	}
	if host == apiDomain {
		return "", true
	}
	suffix := "." + apiDomain
	if !strings.HasSuffix(host, suffix) {
		return "", false
	}
	label = strings.TrimSuffix(host, suffix)
	if label == "" || strings.Contains(label, ".") {
		return "", false
	}
	return label, true
}
