// @muw-owned
package common

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// resendAPIBase 单独成变量，便于测试替换成本地服务。
var resendAPIBase = "https://api.resend.com"

// ResendUsage 是面板上能直接看的额度：日/月上限、重置时间与接口限流。
// 字段口径照 resend.com/api-reference/usage 的返回。
type ResendUsage struct {
	DailyUsed       int    `json:"daily_used"`
	DailyLimit      int    `json:"daily_limit"`
	DailyResetsAt   string `json:"daily_resets_at"`
	MonthlyUsed     int    `json:"monthly_used"`
	MonthlyLimit    int    `json:"monthly_limit"`
	MonthlyResetsAt string `json:"monthly_resets_at"`
	RateLimit       int    `json:"rate_limit"`
	RateWindow      string `json:"rate_window"`
}

// ResendDomainStatus 是发信域名的验证状态：只有 verified 才能对外发信。
type ResendDomainStatus struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Sending bool   `json:"sending"`
}

type resendUsagePayload struct {
	Emails struct {
		Daily struct {
			Used     int    `json:"used"`
			Limit    int    `json:"limit"`
			ResetsAt string `json:"resets_at"`
		} `json:"daily"`
		Monthly struct {
			Used     int    `json:"used"`
			Limit    int    `json:"limit"`
			ResetsAt string `json:"resets_at"`
		} `json:"monthly"`
	} `json:"emails"`
	RateLimit struct {
		Limit    int    `json:"limit"`
		Duration string `json:"duration"`
	} `json:"rate_limit"`
}

type resendDomainsPayload struct {
	Data []struct {
		Name         string `json:"name"`
		Status       string `json:"status"`
		Capabilities struct {
			Sending string `json:"sending"`
		} `json:"capabilities"`
	} `json:"data"`
}

// resendGET 只用读接口：密钥不进日志、不进返回体。
func resendGET(apiKey string, path string, out any) error {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" || strings.ContainsAny(apiKey, "\r\n\x00") {
		return NewMessage("Resend API key is not configured or invalid")
	}
	request, err := http.NewRequest(http.MethodGet, resendAPIBase+path, nil)
	if err != nil {
		return NewMessage("Resend request failed")
	}
	request.Header.Set("Authorization", "Bearer "+apiKey)
	request.Header.Set("Accept", "application/json")
	response, err := resendEmailClient.Do(request)
	if err != nil {
		return NewMessage("Resend request failed")
	}
	defer response.Body.Close()
	// 错误体里可能有账号信息，只读固定长度且不外传
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return NewMessage("Resend request failed")
	}
	if response.StatusCode != http.StatusOK {
		SysError(LogText("Resend read failed: path=%q status=%d", path, response.StatusCode))
		// Resend 的 Key 可以只给「发信」权限，这种 Key 读不了额度与域名。
		// 401 + restricted_api_key 就是它：直接说该换什么，别让页面只弹一个状态码。
		if response.StatusCode == http.StatusUnauthorized && strings.Contains(string(body), "restricted_api_key") {
			return NewMessage("This Resend API key can only send emails; usage and domain status need a key with read access")
		}
		return NewMessage("Resend email delivery failed (HTTP {{status}})", map[string]any{"status": response.StatusCode})
	}
	if err := json.Unmarshal(body, out); err != nil {
		return NewMessage("Invalid Resend delivery response")
	}
	return nil
}

// FetchResendUsage 读日/月额度。--days 只是一个窗口参数，日/月两个桶都在返回里。
func FetchResendUsage(apiKey string) (*ResendUsage, error) {
	var payload resendUsagePayload
	if err := resendGET(apiKey, "/usage?days=30", &payload); err != nil {
		return nil, err
	}
	return &ResendUsage{
		DailyUsed:       payload.Emails.Daily.Used,
		DailyLimit:      payload.Emails.Daily.Limit,
		DailyResetsAt:   payload.Emails.Daily.ResetsAt,
		MonthlyUsed:     payload.Emails.Monthly.Used,
		MonthlyLimit:    payload.Emails.Monthly.Limit,
		MonthlyResetsAt: payload.Emails.Monthly.ResetsAt,
		RateLimit:       payload.RateLimit.Limit,
		RateWindow:      payload.RateLimit.Duration,
	}, nil
}

// FetchResendDomains 读发信域名状态，用来解释「为什么发不出去」。
func FetchResendDomains(apiKey string) ([]ResendDomainStatus, error) {
	var payload resendDomainsPayload
	if err := resendGET(apiKey, "/domains", &payload); err != nil {
		return nil, err
	}
	domains := make([]ResendDomainStatus, 0, len(payload.Data))
	for _, item := range payload.Data {
		domains = append(domains, ResendDomainStatus{
			Name:    item.Name,
			Status:  item.Status,
			Sending: item.Capabilities.Sending == "enabled",
		})
	}
	return domains, nil
}
