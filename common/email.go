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

func generateMessageID() (string, error) {
	split := strings.Split(SMTPFrom, "@")
	if len(split) < 2 {
		return "", fmt.Errorf("invalid SMTP account")
	}
	domain := strings.Split(SMTPFrom, "@")[1]
	return fmt.Sprintf("<%d.%s@%s>", time.Now().UnixNano(), GetRandomString(12), domain), nil
}

func shouldUseSMTPLoginAuth() bool {
	if SMTPForceAuthLogin {
		return true
	}
	return isOutlookServer(SMTPAccount) || slices.Contains(EmailLoginAuthServerList, SMTPServer)
}

func getSMTPAuth() smtp.Auth {
	return AutoSMTPAuth(SMTPAccount, SMTPToken)
}

func shouldAuthenticateSMTP() bool {
	return SMTPAccount != "" && SMTPToken != ""
}

func smtpTLSConfig() *tls.Config {
	return &tls.Config{
		ServerName:         SMTPServer,
		InsecureSkipVerify: SMTPInsecureSkipVerify, // #nosec G402 -- admin-controlled SMTP compatibility option.
	}
}

func newSMTPClient(addr string) (*smtp.Client, error) {
	if SMTPSSLEnabled || (SMTPPort == 465 && !SMTPStartTLSEnabled) {
		conn, err := tls.Dial("tcp", addr, smtpTLSConfig())
		if err != nil {
			return nil, err
		}
		client, err := smtp.NewClient(conn, SMTPServer)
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

	if SMTPStartTLSEnabled {
		startTLSSupported, _ := client.Extension("STARTTLS")
		if !startTLSSupported {
			_ = client.Close()
			return nil, fmt.Errorf("SMTP server does not support STARTTLS")
		}
		if err := client.StartTLS(smtpTLSConfig()); err != nil {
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
// 与 sendEmailInner 的通道选择保持同一口径：没有选择器时走 SMTP，选了 resend 就只看 Resend。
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
	switch active.Type {
	case EmailProviderTypeResend:
		return sendResendEmail(active.APIKey, active.From, subject, receiver, content)
	case EmailProviderTypeSMTP: // 自建 SMTP 沿用 SMTP* 这组配置，继续走下面的发送逻辑
	default:
		return NewMessage("Email sending method must be SMTP or Resend")
	}
	if SMTPFrom == "" { // for compatibility
		SMTPFrom = SMTPAccount
	}
	id, err2 := generateMessageID()
	if err2 != nil {
		return err2
	}
	if SMTPServer == "" && SMTPAccount == "" {
		return NewMessage("SMTP server is not configured")
	}
	encodedSubject := fmt.Sprintf("=?UTF-8?B?%s?=", base64.StdEncoding.EncodeToString([]byte(subject)))
	mail := []byte(fmt.Sprintf("To: %s\r\n"+
		"From: %s <%s>\r\n"+
		"Subject: %s\r\n"+
		"Date: %s\r\n"+
		"Message-ID: %s\r\n"+ // 添加 Message-ID 头
		"Content-Type: text/html; charset=UTF-8\r\n\r\n%s\r\n",
		receiver, SystemName, SMTPFrom, encodedSubject, time.Now().Format(time.RFC1123Z), id, content))
	auth := getSMTPAuth()
	addr := fmt.Sprintf("%s:%d", SMTPServer, SMTPPort)
	to := strings.Split(receiver, ";")
	var err error
	client, err := newSMTPClient(addr)
	if err != nil {
		return err
	}
	defer client.Close()
	if shouldAuthenticateSMTP() {
		if err = client.Auth(auth); err != nil {
			return err
		}
	}
	if err = client.Mail(SMTPFrom); err != nil {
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
