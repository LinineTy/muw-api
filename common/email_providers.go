// @muw-owned
package common

import (
	"encoding/json"
	"strings"
)

// EmailProvidersOptionKey 保存发信通道清单（JSON 数组）。
// 清单为空时按既有的 EmailProvider / ResendApiKey / ResendFrom 合成，
// 老部署不需要迁移数据，也不会出现两套真相。
const EmailProvidersOptionKey = "EmailProviders"

const (
	// EmailProviderTypeSMTP 自建 SMTP：凭据沿用 SMTP* 这一组既有配置，条目本身不带密钥。
	EmailProviderTypeSMTP = "smtp"
	// EmailProviderTypeResend Resend API：密钥与发件地址记在条目自己身上。
	EmailProviderTypeResend = "resend"
)

// EmailProviderEntry 是一条发信通道。同一时间只有 active 那条发信：
// 这里不做失败转移或负载均衡——超时的语义是「不确定有没有发出去」，
// 再换一条重发会让收件人拿到两份验证码/重置链接。
type EmailProviderEntry struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Active bool   `json:"active"`
	// Resend 用 api_key；SMTP 用 server/port/account/token。
	// 两者都用 from 作为发件地址。
	APIKey             string `json:"api_key,omitempty"`
	From               string `json:"from,omitempty"`
	Server             string `json:"server,omitempty"`
	Port               int    `json:"port,omitempty"`
	Account            string `json:"account,omitempty"`
	Token              string `json:"token,omitempty"`
	SSLEnabled         bool   `json:"ssl_enabled,omitempty"`
	StartTLSEnabled    bool   `json:"start_tls_enabled,omitempty"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify,omitempty"`
	ForceAuthLogin     bool   `json:"force_auth_login,omitempty"`
}

// SMTPConfig 把一条 SMTP 通道转成发信参数；未填发件地址时退回账号。
func (entry EmailProviderEntry) SMTPConfig() smtpConfig {
	from := entry.From
	if from == "" {
		from = entry.Account
	}
	return smtpConfig{
		Server:             entry.Server,
		Port:               entry.Port,
		Account:            entry.Account,
		Token:              entry.Token,
		From:               from,
		SSLEnabled:         entry.SSLEnabled,
		StartTLSEnabled:    entry.StartTLSEnabled,
		InsecureSkipVerify: entry.InsecureSkipVerify,
		ForceAuthLogin:     entry.ForceAuthLogin,
	}
}

// EmailProviderDisplay 是返回给前端的形态：密钥只说明「配没配」，值不出库。
type EmailProviderDisplay struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Type               string `json:"type"`
	Active             bool   `json:"active"`
	From               string `json:"from,omitempty"`
	APIKeyConfigured   bool   `json:"api_key_configured"`
	TokenConfigured    bool   `json:"token_configured"`
	Server             string `json:"server,omitempty"`
	Port               int    `json:"port,omitempty"`
	Account            string `json:"account,omitempty"`
	SSLEnabled         bool   `json:"ssl_enabled,omitempty"`
	StartTLSEnabled    bool   `json:"start_tls_enabled,omitempty"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify,omitempty"`
	ForceAuthLogin     bool   `json:"force_auth_login,omitempty"`
	Configured         bool   `json:"configured"`
}

// displayOf 统一出一份不含密钥的展示数据。
func displayOf(entry EmailProviderEntry) EmailProviderDisplay {
	return EmailProviderDisplay{
		ID:                 entry.ID,
		Name:               entry.Name,
		Type:               entry.Type,
		Active:             entry.Active,
		From:               entry.From,
		APIKeyConfigured:   entry.APIKey != "",
		TokenConfigured:    entry.Token != "",
		Server:             entry.Server,
		Port:               entry.Port,
		Account:            entry.Account,
		SSLEnabled:         entry.SSLEnabled,
		StartTLSEnabled:    entry.StartTLSEnabled,
		InsecureSkipVerify: entry.InsecureSkipVerify,
		ForceAuthLogin:     entry.ForceAuthLogin,
		Configured:         EmailProviderIsConfigured(entry),
	}
}

// ParseEmailProviders 解析清单。空串表示还没建过清单，交由合成逻辑处理。
func ParseEmailProviders(raw string) ([]EmailProviderEntry, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" || raw == "[]" {
		return nil, nil
	}
	var entries []EmailProviderEntry
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		return nil, NewMessage("Email provider list is malformed")
	}
	out := make([]EmailProviderEntry, 0, len(entries))
	for _, entry := range entries {
		entry.ID = strings.TrimSpace(entry.ID)
		entry.Name = strings.TrimSpace(entry.Name)
		entry.Type = strings.TrimSpace(entry.Type)
		entry.APIKey = strings.TrimSpace(entry.APIKey)
		entry.From = strings.TrimSpace(entry.From)
		entry.Server = strings.TrimSpace(entry.Server)
		entry.Account = strings.TrimSpace(entry.Account)
		entry.Token = strings.TrimSpace(entry.Token)
		if entry.ID == "" {
			return nil, NewMessage("Email provider list is malformed")
		}
		if entry.Type != EmailProviderTypeSMTP && entry.Type != EmailProviderTypeResend {
			return nil, NewMessage("Email provider type must be SMTP or Resend")
		}
		out = append(out, entry)
	}
	return out, nil
}

// ValidateEmailProviders 校验清单：ID 唯一、SMTP 至多一条、至多一条在用，
// 且「在用」那条必须真的发得出去 —— 保存时就拦住，不留「看着启用其实发不出」的状态。
func ValidateEmailProviders(raw string) error {
	entries, err := ParseEmailProviders(raw)
	if err != nil {
		return err
	}
	seen := make(map[string]bool, len(entries))
	activeCount := 0
	var active *EmailProviderEntry
	for i := range entries {
		entry := &entries[i]
		if seen[entry.ID] {
			return NewMessage("Email provider id must be unique")
		}
		seen[entry.ID] = true
		if entry.Active {
			activeCount++
			active = entry
		}
	}
	if activeCount > 1 {
		return NewMessage("Only one email provider can be active")
	}
	if active == nil {
		return nil
	}
	switch active.Type {
	case EmailProviderTypeResend:
		return ValidateResendConfiguration(active.APIKey, active.From)
	case EmailProviderTypeSMTP:
		if active.Server == "" && active.Account == "" {
			return NewMessage("SMTP server is not configured")
		}
	}
	return nil
}

// EffectiveEmailProviders 返回当前生效的清单；清单为空时按既有口径合成。
func EffectiveEmailProviders() []EmailProviderEntry {
	OptionMapRWMutex.RLock()
	raw := OptionMap[EmailProvidersOptionKey]
	provider := OptionMap["EmailProvider"]
	resendKey := strings.TrimSpace(OptionMap["ResendApiKey"])
	resendFrom := strings.TrimSpace(OptionMap["ResendFrom"])
	OptionMapRWMutex.RUnlock()
	// SMTP 那组是包级变量，不在 OptionMap 里
	legacyServer := SMTPServer
	legacyPort := SMTPPort
	legacyAccount := SMTPAccount
	legacyToken := SMTPToken
	legacyFrom := SMTPFrom
	if legacyFrom == "" {
		legacyFrom = legacyAccount
	}

	if entries, err := ParseEmailProviders(raw); err == nil && len(entries) > 0 {
		// 读的时候也补齐：库里可能存着「一条都没在用」（删掉在用那条留下的）
		entries, _ = NormalizeEmailProviders(entries)
		return entries
	}

	entries := make([]EmailProviderEntry, 0, 2)
	if provider == EmailProviderTypeResend || resendKey != "" || resendFrom != "" {
		entries = append(entries, EmailProviderEntry{
			ID:     "resend-legacy",
			Name:   "Resend",
			Type:   EmailProviderTypeResend,
			Active: provider == EmailProviderTypeResend,
			APIKey: resendKey,
			From:   resendFrom,
		})
	}
	entries = append(entries, EmailProviderEntry{
		ID:                 "smtp-legacy",
		Name:               "SMTP",
		Type:               EmailProviderTypeSMTP,
		Active:             provider != EmailProviderTypeResend,
		From:               legacyFrom,
		Server:             legacyServer,
		Port:               legacyPort,
		Account:            legacyAccount,
		Token:              legacyToken,
		SSLEnabled:         SMTPSSLEnabled,
		StartTLSEnabled:    SMTPStartTLSEnabled,
		InsecureSkipVerify: SMTPInsecureSkipVerify,
		ForceAuthLogin:     SMTPForceAuthLogin,
	})
	return entries
}

// MarshalEmailProviders 序列化成存储形态。
func MarshalEmailProviders(entries []EmailProviderEntry) (string, error) {
	data, err := json.Marshal(entries)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// NormalizeEmailProviders 维持一条不变式：清单里有通道，就有一条在用。
// 删掉原来在用的那条之后清单会一条都不在用，此时页面每条都写着「已配置」，
// 而整体状态是「未配置发信」—— 两边自相矛盾。这里把第一条已配置的设为在用。
// 返回是否发生了变化，调用方据此决定要不要写库。
func NormalizeEmailProviders(entries []EmailProviderEntry) ([]EmailProviderEntry, bool) {
	if len(entries) == 0 {
		return entries, false
	}
	for _, entry := range entries {
		if entry.Active {
			return entries, false
		}
	}
	for i := range entries {
		if EmailProviderIsConfigured(entries[i]) {
			entries[i].Active = true
			return entries, true
		}
	}
	return entries, false
}

// MaterializableEmailProviders 是「老配置 → 清单」一次性落库用的形态：
// 只保留真正配过的通道（没配过的条目本来也没有密钥），一条都不剩就返回 nil，
// 让设置页如实显示「还没有通道」。
// 原来在用的那条如果没配过，不替用户改选别的通道 —— 迁移只搬数据，不改发信行为。
func MaterializableEmailProviders() []EmailProviderEntry {
	entries := EffectiveEmailProviders()
	kept := make([]EmailProviderEntry, 0, len(entries))
	for _, entry := range entries {
		if EmailProviderIsConfigured(entry) {
			kept = append(kept, entry)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	return kept
}

// ActiveEmailProvider 取当前在用的那条通道；没有选中就返回 nil。
func ActiveEmailProvider() *EmailProviderEntry {
	entries := EffectiveEmailProviders()
	for i := range entries {
		if entries[i].Active {
			return &entries[i]
		}
	}
	return nil
}

// EmailProviderIsConfigured 判断单条通道是否配齐。SMTP 看 SMTP* 那组既有配置，
// Resend 看自己的密钥与发件地址。
func EmailProviderIsConfigured(entry EmailProviderEntry) bool {
	switch entry.Type {
	case EmailProviderTypeResend:
		return ValidateResendConfiguration(entry.APIKey, entry.From) == nil
	case EmailProviderTypeSMTP:
		return entry.Server != "" || entry.Account != ""
	default:
		return false
	}
}

// EmailProviderEntriesForDisplay 去掉密钥，只留「配没配」与是否在用。
func EmailProviderEntriesForDisplay() []EmailProviderDisplay {
	entries := EffectiveEmailProviders()
	out := make([]EmailProviderDisplay, 0, len(entries))
	for _, entry := range entries {
		out = append(out, displayOf(entry))
	}
	return out
}

// MaskEmailProvidersJSON 把清单换成不含密钥的 JSON，options 接口直接返回它。
func MaskEmailProvidersJSON(raw string) string {
	entries, err := ParseEmailProviders(raw)
	if err != nil || len(entries) == 0 {
		return raw
	}
	display := make([]EmailProviderDisplay, 0, len(entries))
	for _, entry := range entries {
		display = append(display, displayOf(entry))
	}
	masked, err := json.Marshal(display)
	if err != nil {
		return "[]"
	}
	return string(masked)
}

// MergeEmailProviderSecrets 实现「留空即保留原密钥」：前端永远拿不到明文，
// 只改名称或发件地址时不该把已有密钥冲掉。
func MergeEmailProviderSecrets(incomingRaw string, storedRaw string) (string, error) {
	incoming, err := ParseEmailProviders(incomingRaw)
	if err != nil {
		return "", err
	}
	if len(incoming) == 0 {
		return incomingRaw, nil
	}
	stored, _ := ParseEmailProviders(storedRaw)
	apiKeys := make(map[string]string, len(stored))
	tokens := make(map[string]string, len(stored))
	for _, entry := range stored {
		if entry.APIKey != "" {
			apiKeys[entry.ID] = entry.APIKey
		}
		if entry.Token != "" {
			tokens[entry.ID] = entry.Token
		}
	}
	for i := range incoming {
		switch incoming[i].Type {
		case EmailProviderTypeResend:
			if incoming[i].APIKey == "" {
				if key := apiKeys[incoming[i].ID]; key != "" {
					incoming[i].APIKey = key
				}
			}
		case EmailProviderTypeSMTP:
			if incoming[i].Token == "" {
				if token := tokens[incoming[i].ID]; token != "" {
					incoming[i].Token = token
				}
			}
		}
	}
	merged, err := json.Marshal(incoming)
	if err != nil {
		return "", NewMessage("Email provider list is malformed")
	}
	return string(merged), nil
}
