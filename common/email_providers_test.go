// @muw-owned
package common

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func setEmailProvidersJSON(t *testing.T, raw string) {
	t.Helper()
	OptionMapRWMutex.Lock()
	defer OptionMapRWMutex.Unlock()
	if OptionMap == nil {
		OptionMap = map[string]string{}
	}
	OptionMap[EmailProvidersOptionKey] = raw
}

func TestParseEmailProvidersRejectsMalformedLists(t *testing.T) {
	_, err := ParseEmailProviders("{")
	require.Error(t, err)

	_, err = ParseEmailProviders(`[{"id":"","type":"resend"}]`)
	require.Error(t, err, "没有 ID 的条目无法在编辑时对上原密钥")

	_, err = ParseEmailProviders(`[{"id":"a","type":"sendgrid"}]`)
	require.Error(t, err, "只认 SMTP 与 Resend")

	entries, err := ParseEmailProviders(`[{"id":"a","type":"resend","name":" A ","api_key":" re_1 ","active":true}]`)
	require.NoError(t, err)
	require.Equal(t, "A", entries[0].Name)
	require.Equal(t, "re_1", entries[0].APIKey)

	// 空串表示还没建过清单，交给合成逻辑
	entries, err = ParseEmailProviders("")
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestValidateEmailProviders(t *testing.T) {
	withSMTPSettings(t)
	withEmailProviderOptions(t)
	setEmailProvidersJSON(t, "")
	SMTPServer = ""
	SMTPAccount = ""

	require.Error(t, ValidateEmailProviders(`[{"id":"a","type":"resend"},{"id":"a","type":"resend"}]`), "ID 不能重复")
	require.Error(t, ValidateEmailProviders(`[{"id":"a","type":"smtp"},{"id":"b","type":"smtp"}]`), "SMTP 只能一条")

	bothActive := `[{"id":"a","type":"resend","api_key":"re_1","from":"a@b.co","active":true},{"id":"b","type":"resend","api_key":"re_2","from":"a@b.co","active":true}]`
	require.Error(t, ValidateEmailProviders(bothActive), "只能有一条在用")

	require.Error(t, ValidateEmailProviders(`[{"id":"a","type":"resend","from":"a@b.co","active":true}]`), "在用的 Resend 缺密钥")
	require.Error(t, ValidateEmailProviders(`[{"id":"a","type":"resend","api_key":"re_1","from":"bad","active":true}]`), "发件地址不合法")
	require.Error(t, ValidateEmailProviders(`[{"id":"a","type":"smtp","active":true}]`), "在用的 SMTP 还没配")

	SMTPServer = "smtp.example.com"
	require.NoError(t, ValidateEmailProviders(`[{"id":"a","type":"smtp","active":true}]`))

	// 先建清单、还没挑用哪条，是合法中间态
	require.NoError(t, ValidateEmailProviders(`[{"id":"a","type":"resend","api_key":"re_1","from":"a@b.co"}]`))
}

func TestEffectiveEmailProvidersSynthesizesLegacySettings(t *testing.T) {
	withSMTPSettings(t)
	withEmailProviderOptions(t)
	setEmailProvidersJSON(t, "")
	SMTPServer = ""
	SMTPAccount = ""

	setEmailProviderOptions("resend", "re_legacy", "system@mail.example.com")
	entries := EffectiveEmailProviders()
	require.Len(t, entries, 2, "老的 Resend 配置要合成成一条通道，另一条留给 SMTP")
	require.Equal(t, EmailProviderTypeResend, entries[0].Type)
	require.True(t, entries[0].Active)
	require.Equal(t, EmailProviderTypeSMTP, entries[1].Type)
	require.False(t, entries[1].Active)

	// 清单一旦存在就以清单为准，不再看老字段
	setEmailProvidersJSON(t, `[{"id":"p1","type":"resend","name":"主","api_key":"re_new","from":"a@b.co","active":true}]`)
	entries = EffectiveEmailProviders()
	require.Len(t, entries, 1)
	require.Equal(t, "re_new", entries[0].APIKey)
	require.True(t, EmailDeliveryConfigured())
	require.True(t, EmailProviderIsConfigured(entries[0]))
}

func TestMergeEmailProviderSecretsKeepsStoredKey(t *testing.T) {
	stored := `[{"id":"p1","type":"resend","api_key":"re_old","from":"a@b.co","active":true}]`
	incoming := `[{"id":"p1","type":"resend","name":"改名了","from":"c@d.co","active":true}]`

	merged, err := MergeEmailProviderSecrets(incoming, stored)
	require.NoError(t, err)
	var entries []EmailProviderEntry
	require.NoError(t, json.Unmarshal([]byte(merged), &entries))
	require.Equal(t, "re_old", entries[0].APIKey, "前端拿不到明文，留空即保留原密钥")
	require.Equal(t, "改名了", entries[0].Name)
	require.Equal(t, "c@d.co", entries[0].From)

	incoming = `[{"id":"p2","type":"resend","from":"c@d.co","active":true}]`
	merged, err = MergeEmailProviderSecrets(incoming, stored)
	require.NoError(t, err)
	var second []EmailProviderEntry
	require.NoError(t, json.Unmarshal([]byte(merged), &second))
	require.Empty(t, second[0].APIKey, "新条目留空就是真的没配")
}

func TestMaskEmailProvidersJSONNeverLeaksKeys(t *testing.T) {
	raw := `[{"id":"p1","type":"resend","name":"主","api_key":"re_secret","from":"a@b.co","active":true}]`

	masked := MaskEmailProvidersJSON(raw)
	require.NotContains(t, masked, "re_secret")
	require.Contains(t, masked, `"api_key_configured":true`)

	var display []EmailProviderDisplay
	require.NoError(t, json.Unmarshal([]byte(masked), &display))
	require.True(t, display[0].Configured)
	require.True(t, display[0].Active)
}
