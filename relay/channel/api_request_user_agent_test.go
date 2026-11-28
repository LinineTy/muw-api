// @muw-owned
package channel

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// applyDefaultUpstreamUserAgent 只在请求头里没有 UA 时兜底，且不能覆盖
// adaptor / Header Override / 客户端透传写进来的值。
func TestApplyDefaultUpstreamUserAgent(t *testing.T) {
	original := operation_setting.GetGeneralSetting().UpstreamUserAgent
	t.Cleanup(func() {
		operation_setting.GetGeneralSetting().UpstreamUserAgent = original
	})

	operation_setting.GetGeneralSetting().UpstreamUserAgent = "muw-api/{version}"

	header := http.Header{}
	applyDefaultUpstreamUserAgent(header)
	assert.Equal(t, "muw-api/"+common.Version, header.Get("User-Agent"))

	headerWithClient := http.Header{}
	headerWithClient.Set("User-Agent", "OpenAI/Python 1.55.3")
	applyDefaultUpstreamUserAgent(headerWithClient)
	assert.Equal(t, "OpenAI/Python 1.55.3", headerWithClient.Get("User-Agent"))

	operation_setting.GetGeneralSetting().UpstreamUserAgent = "  "
	empty := http.Header{}
	applyDefaultUpstreamUserAgent(empty)
	assert.Empty(t, empty.Get("User-Agent"))

	operation_setting.GetGeneralSetting().UpstreamUserAgent = "muw-api\r\nX-Injected: 1"
	sanitized := http.Header{}
	applyDefaultUpstreamUserAgent(sanitized)
	assert.Equal(t, "muw-apiX-Injected: 1", sanitized.Get("User-Agent"))
}
