package i18n

import (
	"embed"
	"slices"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

const (
	LangZhCN    = "zh-CN"
	LangZhTW    = "zh-TW"
	LangEn      = "en"
	LangJa      = "ja"
	LangFr      = "fr"
	LangRu      = "ru"
	LangVi      = "vi"
	DefaultLang = LangEn // Fallback to English if language not supported
)

//go:embed locales/*.yaml
var localeFS embed.FS

var (
	bundle     *i18n.Bundle
	localizers = make(map[string]*i18n.Localizer)
	mu         sync.RWMutex
	initOnce   sync.Once
)

// Init initializes the i18n bundle and loads all translation files
func Init() error {
	var initErr error
	initOnce.Do(func() {
		bundle = i18n.NewBundle(language.Chinese)
		bundle.RegisterUnmarshalFunc("yaml", yaml.Unmarshal)

		// Load embedded translation files
		files := []string{
			"locales/zh-CN.yaml", "locales/zh-TW.yaml", "locales/en.yaml",
			"locales/ja.yaml", "locales/fr.yaml", "locales/ru.yaml", "locales/vi.yaml",
		}
		for _, file := range files {
			_, err := bundle.LoadMessageFileFS(localeFS, file)
			if err != nil {
				initErr = err
				return
			}
		}

		// Pre-create localizers for supported languages
		for _, lang := range SupportedLanguages() {
			// 每种语言都带上 DefaultLang 兜底：新增语言只翻了部分词条时，
			// 缺的那条回落英文，而不是回落成 key 本身。
			localizers[lang] = i18n.NewLocalizer(bundle, lang, DefaultLang)
		}

		// Set the TranslateMessage function in common package
		common.TranslateMessage = T
	})
	return initErr
}

// GetLocalizer returns a localizer for the specified language
func GetLocalizer(lang string) *i18n.Localizer {
	lang = normalizeLang(lang)

	mu.RLock()
	loc, ok := localizers[lang]
	mu.RUnlock()

	if ok {
		return loc
	}

	// Create new localizer for unknown language (fallback to default)
	mu.Lock()
	defer mu.Unlock()

	// Double-check after acquiring write lock
	if loc, ok = localizers[lang]; ok {
		return loc
	}

	loc = i18n.NewLocalizer(bundle, lang, DefaultLang)
	localizers[lang] = loc
	return loc
}

// T translates a message key in the language the reader of the request stated
func T(c *gin.Context, key string, args ...map[string]any) string {
	return Translate(StatedLang(c), key, args...)
}

// Translate translates a message key for the specified language. An empty
// language means the reader stated none and gets common.DefaultLanguage.
//
// 新增语言可以只翻一部分词条：本条语言里找不到时回落 DefaultLang（英文），
// 再找不到才把 key 原样返回。go-i18n 的 Localizer 不会跨语言回落（它只认第一个
// 标签），所以这里显式做一层。
func Translate(lang, key string, args ...map[string]any) string {
	if lang == "" {
		lang = common.DefaultLanguage
	}
	if msg, ok := localizeOne(lang, key, args...); ok {
		return msg
	}
	if normalizeLang(lang) != DefaultLang {
		if msg, ok := localizeOne(DefaultLang, key, args...); ok {
			return msg
		}
	}
	return key
}

// localizeOne 在当前语言的词条表里查一条，找不到返回 false。
func localizeOne(lang, key string, args ...map[string]any) (string, bool) {
	config := &i18n.LocalizeConfig{MessageID: key}
	if len(args) > 0 && args[0] != nil {
		config.TemplateData = args[0]
	}
	msg, err := GetLocalizer(lang).Localize(config)
	if err != nil {
		return "", false
	}
	return msg, true
}

// userLangLoaderFunc is a function that loads user language from database/cache
// It's set by the model package to avoid circular imports
var userLangLoaderFunc func(userId int) string

// SetUserLangLoader sets the function to load user language (called from model package)
func SetUserLangLoader(loader func(userId int) string) {
	userLangLoaderFunc = loader
}

// StatedLang returns the language the reader of a request stated, or "" when
// there is none. It checks multiple sources in priority order:
// 1. User settings (ContextKeyUserSetting) - if already loaded (e.g., by TokenAuth)
// 2. Lazy load user language from cache/DB using user ID, when step 1 found no settings
// 3. Language set by middleware (ContextKeyLanguage) - from Accept-Language header
// 4. The Accept-Language header
func StatedLang(c *gin.Context) string {
	if c == nil {
		return ""
	}

	// 1. Try to get language from user settings (if already loaded by TokenAuth or other middleware)
	userSetting, settingLoaded := common.GetContextKeyType[dto.UserSetting](c, constant.ContextKeyUserSetting)
	if settingLoaded && userSetting.Language != "" {
		normalized := normalizeLang(userSetting.Language)
		if IsSupported(normalized) {
			return normalized
		}
	}

	// 2. Lazy load user language using user ID (for session-based auth where full settings aren't loaded).
	// Loaded settings without a language mean the user saved none; loading the user again would cost
	// a cache or database read on every relay request.
	if !settingLoaded && userLangLoaderFunc != nil {
		if userId, exists := c.Get("id"); exists {
			if uid, ok := userId.(int); ok && uid > 0 {
				lang := userLangLoaderFunc(uid)
				if lang != "" {
					normalized := normalizeLang(lang)
					if IsSupported(normalized) {
						return normalized
					}
				}
			}
		}
	}

	// 3. Try to get language from context (set by I18n middleware from Accept-Language)
	if lang := c.GetString(string(constant.ContextKeyLanguage)); lang != "" {
		normalized := normalizeLang(lang)
		if IsSupported(normalized) {
			return normalized
		}
	}

	// 4. Try Accept-Language header directly (fallback if middleware didn't run)
	return ParseAcceptLanguage(c.GetHeader("Accept-Language"))
}

// ParseAcceptLanguage returns the first language of an Accept-Language header,
// or "" when the header is absent or states no preference ("*").
func ParseAcceptLanguage(header string) string {
	first, _, _ := strings.Cut(header, ",")
	first, _, _ = strings.Cut(first, ";")
	first = strings.TrimSpace(first)
	if first == "" || first == "*" {
		return ""
	}
	return normalizeLang(first)
}

// normalizeLang normalizes language code to supported format
func normalizeLang(lang string) string {
	lang = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(lang), "_", "-"))

	// Handle common variations. The web console saves its own codes zhCN and
	// zhTW, and maps zh-HK, zh-MO and zh-Hant to Traditional Chinese.
	switch {
	case lang == "zhtw" || strings.HasPrefix(lang, "zh-tw") || strings.HasPrefix(lang, "zh-hk") ||
		strings.HasPrefix(lang, "zh-mo") || strings.HasPrefix(lang, "zh-hant"):
		return LangZhTW
	case strings.HasPrefix(lang, "zh"):
		return LangZhCN
	case strings.HasPrefix(lang, "en"):
		return LangEn
	case strings.HasPrefix(lang, "ja"):
		return LangJa
	case strings.HasPrefix(lang, "fr"):
		return LangFr
	case strings.HasPrefix(lang, "ru"):
		return LangRu
	case strings.HasPrefix(lang, "vi"):
		return LangVi
	default:
		return DefaultLang
	}
}

// SupportedLanguages returns a list of supported language codes
func SupportedLanguages() []string {
	return []string{LangZhCN, LangZhTW, LangEn, LangJa, LangFr, LangRu, LangVi}
}

// IsSupported checks if a language code is supported
func IsSupported(lang string) bool {
	lang = normalizeLang(lang)
	return slices.Contains(SupportedLanguages(), lang)
}
