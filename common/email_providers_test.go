// @muw-owned
package common

import (
	"encoding/json"
	"strconv"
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

func itoa(value int) string { return strconv.Itoa(value) }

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
	// 多条 SMTP 现在允许：每条自带凭据
	require.NoError(t, ValidateEmailProviders(`[{"id":"a","type":"smtp","server":"smtp.a.example","account":"a@a.example"},{"id":"b","type":"smtp","server":"smtp.b.example","account":"b@b.example"}]`), "可以有多条 SMTP")

	bothActive := `[{"id":"a","type":"resend","api_key":"re_1","from":"a@b.co","active":true},{"id":"b","type":"resend","api_key":"re_2","from":"a@b.co","active":true}]`
	require.Error(t, ValidateEmailProviders(bothActive), "只能有一条在用")

	require.Error(t, ValidateEmailProviders(`[{"id":"a","type":"resend","from":"a@b.co","active":true}]`), "在用的 Resend 缺密钥")
	require.Error(t, ValidateEmailProviders(`[{"id":"a","type":"resend","api_key":"re_1","from":"bad","active":true}]`), "发件地址不合法")
	require.Error(t, ValidateEmailProviders(`[{"id":"a","type":"smtp","active":true}]`), "在用的 SMTP 还没配")

	// 在用的 SMTP 只看条目自己的 server/account，不看站点级选项
	require.NoError(t, ValidateEmailProviders(`[{"id":"a","type":"smtp","server":"smtp.example.com","account":"a@example.com","active":true}]`))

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

// 多 SMTP 的核心保证：发信读的是在用那条条目自己的服务器与账号，
// 站点级的 SMTP* 变量此时完全不该参与。
func TestSendEmailUsesActiveSMTPEntryInsteadOfGlobalOptions(t *testing.T) {
	server := newFakeSMTPServer(t)
	defer server.close()
	withSMTPSettings(t)
	withEmailProviderOptions(t)

	// 全局指向一个不存在的服务器：如果实现回落到全局，这里就会失败
	SMTPServer = "127.0.0.1"
	SMTPPort = 1
	SMTPAccount = "legacy@example.com"
	SMTPToken = "legacy"
	SMTPFrom = "legacy@example.com"
	SystemName = "New API"

	setEmailProvidersJSON(t, `[{"id":"smtp-main","name":"主 SMTP","type":"smtp","active":true,`+
		`"server":"`+server.host+`","port":`+itoa(server.port)+`,"account":"sender@example.com",`+
		`"token":"secret","from":"sender@example.com","start_tls_enabled":true,"insecure_skip_verify":true}]`)

	err := SendEmail("Verification", "receiver@example.com", "<p>123456</p>")
	require.NoError(t, err)
	require.True(t, EmailDeliveryConfigured())
}

// 老配置落库的形态：只搬真正配过的通道，不在用的不动。
func TestMaterializableEmailProviders(t *testing.T) {
	withSMTPSettings(t)
	withEmailProviderOptions(t)

	// 什么都没配：不落库，设置页该显示空清单
	setEmailProvidersJSON(t, "")
	require.Nil(t, MaterializableEmailProviders())

	// 老口径的 Resend 配置：落成一条，仍在用
	setEmailProvidersJSON(t, "")
	OptionMap["EmailProvider"] = EmailProviderTypeResend
	OptionMap["ResendApiKey"] = "re_legacy"
	OptionMap["ResendFrom"] = "system@example.com"
	entries := MaterializableEmailProviders()
	require.Len(t, entries, 1, "空的 SMTP 条目不该被搬进去")
	require.Equal(t, EmailProviderTypeResend, entries[0].Type)
	require.True(t, entries[0].Active)
	require.Equal(t, "re_legacy", entries[0].APIKey)
	OptionMap["ResendApiKey"] = ""
	OptionMap["ResendFrom"] = ""

	// 老口径的 SMTP 配置：搬服务器与账号，仍在用
	setEmailProvidersJSON(t, "")
	OptionMap["EmailProvider"] = EmailProviderTypeSMTP
	SMTPServer = "smtp.example.com"
	SMTPPort = 587
	SMTPAccount = "sender@example.com"
	SMTPToken = "secret"
	SMTPServer = "smtp.example.com"
	entries = MaterializableEmailProviders()
	require.Len(t, entries, 1)
	require.Equal(t, EmailProviderTypeSMTP, entries[0].Type)
	require.Equal(t, "smtp.example.com", entries[0].Server)
	require.True(t, entries[0].Active)
}

// 「有通道就有一条在用」：删掉在用的那条之后，不能留下一条都不在用的清单。
func TestNormalizeEmailProvidersKeepsOneActive(t *testing.T) {
	entries := []EmailProviderEntry{
		{ID: "draft", Type: EmailProviderTypeResend},
		{ID: "ready", Type: EmailProviderTypeResend, APIKey: "re_x", From: "a@example.com"},
	}
	out, changed := NormalizeEmailProviders(entries)
	require.True(t, changed)
	require.False(t, out[0].Active, "没配好的不该被选中")
	require.True(t, out[1].Active)

	_, changed = NormalizeEmailProviders([]EmailProviderEntry{{ID: "a", Active: true}})
	require.False(t, changed, "已有在用就不动")

	_, changed = NormalizeEmailProviders(nil)
	require.False(t, changed, "空清单不动")

	// 读路径也要补齐：库里存着 active:false 时，发信与展示都按「在用」理解
	withSMTPSettings(t)
	withEmailProviderOptions(t)
	setEmailProvidersJSON(t, `[{"id":"ready","type":"resend","active":false,"api_key":"re_x","from":"a@example.com"}]`)
	require.True(t, EmailDeliveryConfigured(), "清单里唯一配好的那条应当算在用")
}
