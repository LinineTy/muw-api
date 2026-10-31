package common

import (
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net/smtp"
	"slices"
	"strings"
	"time"
)

// smtpConfig 是一条 SMTP 通道发信所需的全部参数。
// 以前这些值都从包级变量取，多通道并存时必然互相污染，所以改成显式传参。
type smtpConfig struct {
	Server             string
	Port               int
	Account            string
	Token              string
	From               string
	SSLEnabled         bool
	StartTLSEnabled    bool
	InsecureSkipVerify bool
	ForceAuthLogin     bool
}

// legacySMTPConfig 用站点级 SMTP* 选项拼一份配置：
// 未建通道清单的部署仍走这里，等价于过去的行为。
func legacySMTPConfig() smtpConfig {
	from := SMTPFrom
	if from == "" {
		from = SMTPAccount
	}
	return smtpConfig{
		Server:             SMTPServer,
		Port:               SMTPPort,
		Account:            SMTPAccount,
		Token:              SMTPToken,
		From:               from,
		SSLEnabled:         SMTPSSLEnabled,
		StartTLSEnabled:    SMTPStartTLSEnabled,
		InsecureSkipVerify: SMTPInsecureSkipVerify,
		ForceAuthLogin:     SMTPForceAuthLogin,
	}
}

func generateMessageID(from string) (string, error) {
	parts := strings.Split(from, "@")
	if len(parts) < 2 {
		return "", fmt.Errorf("invalid SMTP account")
	}
	return fmt.Sprintf("<%d.%s@%s>", time.Now().UnixNano(), GetRandomString(12), parts[1]), nil
}

func shouldUseSMTPLoginAuth(config smtpConfig) bool {
	if config.ForceAuthLogin {
		return true
	}
	return isOutlookServer(config.Account) || slices.Contains(EmailLoginAuthServerList, config.Server)
}

func smtpAuthFor(config smtpConfig) smtp.Auth {
	return autoSMTPAuth(config.Account, config.Token, config.ForceAuthLogin, config.Server)
}

func shouldAuthenticateSMTP(config smtpConfig) bool {
	return config.Account != "" && config.Token != ""
}

func smtpTLSConfig(config smtpConfig) *tls.Config {
	return &tls.Config{
		ServerName:         config.Server,
		InsecureSkipVerify: config.InsecureSkipVerify, // #nosec G402 -- admin-controlled SMTP compatibility option.
	}
}

func newSMTPClientFor(config smtpConfig, addr string) (*smtp.Client, error) {
	if config.SSLEnabled || (config.Port == 465 && !config.StartTLSEnabled) {
		conn, err := tls.Dial("tcp", addr, smtpTLSConfig(config))
		if err != nil {
			return nil, err
		}
		client, err := smtp.NewClient(conn, config.Server)
		if err != nil {
			_ = conn.Close()
			return nil, err
		}
		return client, nil
	}

	client, err := smtp.Dial(addr)
	if err != nil {
		return nil, err
	}

	if config.StartTLSEnabled {
		startTLSSupported, _ := client.Extension("STARTTLS")
		if !startTLSSupported {
			_ = client.Close()
			return nil, fmt.Errorf("SMTP server does not support STARTTLS")
		}
		if err := client.StartTLS(smtpTLSConfig(config)); err != nil {
			_ = client.Close()
			return nil, err
		}
	}

	return client, nil
}

var emailShellApplier func(subject string, content string) string

// SetEmailShellApplier 注册出站邮件的统一外壳（由设置层在 init 里挂上）。
// common 不能反向依赖设置包，所以这里只留一个回调；未注册时原样发出。
func SetEmailShellApplier(applier func(subject string, content string) string) {
	emailShellApplier = applier
}

// emailFailureReporter 出站邮件失败时回调（由设置层挂上，用来在设置页留痕）。
var emailFailureReporter func(subject string, receiver string, err error)

// SetEmailFailureReporter 注册邮件失败回调；不注册时行为不变。
func SetEmailFailureReporter(reporter func(subject string, receiver string, err error)) {
	emailFailureReporter = reporter
}

func SendEmail(subject string, receiver string, content string) error {
	err := sendEmailInner(subject, receiver, content)
	if err != nil && emailFailureReporter != nil {
		emailFailureReporter(subject, receiver, err)
	}
	return err
}

// EmailDeliveryConfigured 报告当前选定的发信通道是否已经配齐。
// 与 sendEmailInner 的通道选择保持同一口径：只有 active 那条算数。
// 个人设置与通知目录页用它判断「邮件通知」是不是真的发得出去。
func EmailDeliveryConfigured() bool {
	active := ActiveEmailProvider()
	return active != nil && EmailProviderIsConfigured(*active)
}

func sendEmailInner(subject string, receiver string, content string) error {
	// 单入口套壳：验证码、绑定、告警、通知全部同一套版式
	if emailShellApplier != nil {
		content = emailShellApplier(subject, content)
	}
	// 清单里只有 active 那条发信。绝不在失败后换一条重发：
	// 失败响应不能证明第一封没有投出去，重发会让收件人拿到两份验证码。
	active := ActiveEmailProvider()
	if active == nil {
		return NewMessage("No email provider is selected")
	}

	var config smtpConfig
	switch active.Type {
	case EmailProviderTypeResend:
		return sendResendEmail(active.APIKey, active.From, subject, receiver, content)
	case EmailProviderTypeSMTP:
		config = active.SMTPConfig()
	default:
		return NewMessage("Email sending method must be SMTP or Resend")
	}

	if config.Server == "" && config.Account == "" {
		return NewMessage("SMTP server is not configured")
	}
	id, err := generateMessageID(config.From)
	if err != nil {
		return err
	}
	encodedSubject := fmt.Sprintf("=?UTF-8?B?%s?=", base64.StdEncoding.EncodeToString([]byte(subject)))
	mail := []byte(fmt.Sprintf("To: %s\r\n"+
		"From: %s <%s>\r\n"+
		"Subject: %s\r\n"+
		"Date: %s\r\n"+
		"Message-ID: %s\r\n"+
		"Content-Type: text/html; charset=UTF-8\r\n\r\n%s\r\n",
		receiver, SystemName, config.From, encodedSubject, time.Now().Format(time.RFC1123Z), id, content))
	auth := smtpAuthFor(config)
	addr := fmt.Sprintf("%s:%d", config.Server, config.Port)
	to := strings.Split(receiver, ";")

	client, err := newSMTPClientFor(config, addr)
	if err != nil {
		return err
	}
	defer client.Close()
	if shouldAuthenticateSMTP(config) {
		if err = client.Auth(auth); err != nil {
			return err
		}
	}
	if err = client.Mail(config.From); err != nil {
		return err
	}
	for _, receiver := range to {
		if err = client.Rcpt(receiver); err != nil {
			return err
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	_, err = w.Write(mail)
	if err != nil {
		return err
	}
	err = w.Close()
	if err != nil {
		return err
	}
	err = client.Quit()
	if err != nil {
		SysError(LogText("failed to send email to %s: %v", receiver, err))
	}
	return err
}
