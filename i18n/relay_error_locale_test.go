package i18n

import (
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// relayErrorLocaleKeys 读某个语言文件里全部 relay_error.* 词条的 key。
func relayErrorLocaleKeys(t *testing.T, lang string) map[string]string {
	t.Helper()
	raw, err := localeFS.ReadFile("locales/" + lang + ".yaml")
	require.NoError(t, err)
	var messages map[string]string
	require.NoError(t, yaml.Unmarshal(raw, &messages))
	out := make(map[string]string, len(messages))
	for key, value := range messages {
		if strings.HasPrefix(key, "relay_error.") {
			out[key] = value
		}
	}
	return out
}

// 中继错误文案是给 API 调用方看的，7 种语言都得有。任何一条漏翻，那个语言的
// 用户就会看到英文（或者 key 本身），所以这里把「7 语言 × 全部 relay_error 词条」
// 钉成回归用例：既查条数一致，也查渲染结果不是 key。
func TestRelayErrorMessagesCoverEveryLanguage(t *testing.T) {
	require.NoError(t, Init())

	reference := relayErrorLocaleKeys(t, LangEn)
	require.NotEmpty(t, reference, "no relay_error.* keys in en.yaml")

	keys := make([]string, 0, len(reference))
	for key := range reference {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, lang := range SupportedLanguages() {
		translated := relayErrorLocaleKeys(t, lang)
		assert.Len(t, translated, len(reference), "language %s has a different number of relay_error keys", lang)
		for _, key := range keys {
			assert.NotEmpty(t, translated[key], "language %s is missing %s", lang, key)
			rendered := Translate(lang, key)
			assert.NotEqual(t, key, rendered, "language %s does not resolve %s", lang, key)
		}
	}
}
