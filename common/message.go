package common

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
)

// Message is text shown in the web console. Key is the English source text and
// also its key in web-next/src/i18n/locales; Params fill its {{name}} placeholders.
// The web console translates Key with Params, so the backend only renders the
// English text, for API callers and log fallbacks. Params carry display-ready
// values: format quota with logger.FormatQuota before passing it.
type Message struct {
	Key    string         `json:"key"`
	Params map[string]any `json:"params,omitempty"`
}

func NewMessage(key string, params ...map[string]any) *Message {
	message := &Message{Key: key}
	if len(params) > 0 {
		message.Params = params[0]
	}
	return message
}

// Error renders the English text, so a Message can be returned as an error and
// reach the web console through ApiError.
func (m *Message) Error() string {
	return renderMessage(m.Key, m.Params)
}

// LocalizedText 渲染 web 控制台要显示的文本：lang 为 zh 且表里有对应中文时用中文，
// 否则保持英文源文本。响应里的 message_key 不受影响（始终是英文源文本）。
func (m *Message) LocalizedText(lang string) string {
	template := m.Key
	if lang == "zh" {
		if zh, ok := webMessagesZH[m.Key]; ok {
			template = zh
		}
	}
	return renderMessage(template, m.Params)
}

func renderMessage(template string, params map[string]any) string {
	if len(params) == 0 {
		return template
	}
	// One pass, so a value that contains "{{name}}" stays as is.
	pairs := make([]string, 0, len(params)*2)
	for name, value := range params {
		pairs = append(pairs, "{{"+name+"}}", fmt.Sprint(value))
	}
	return strings.NewReplacer(pairs...).Replace(template)
}

// Fields returns the response fields the web console translates. Callers put
// the English text in the field their response shape already uses.
func (m *Message) Fields() gin.H {
	fields := gin.H{"message_key": m.Key}
	if len(m.Params) > 0 {
		fields["message_params"] = m.Params
	}
	return fields
}
