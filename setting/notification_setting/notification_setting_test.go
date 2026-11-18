// @muw-owned
package notification_setting

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

func TestCategoryFoldsChannelSuffix(t *testing.T) {
	if got := Category("channel_update_42_3"); got != dto.NotifyTypeChannelUpdate {
		t.Fatalf("channel suffix should fold, got %q", got)
	}
	if got := Category(dto.NotifyTypeQuotaExceed); got != dto.NotifyTypeQuotaExceed {
		t.Fatalf("plain type should be untouched, got %q", got)
	}
}

func TestRenderTextUsesNamedVarsAndPositionalValues(t *testing.T) {
	notify := dto.NewNotify(dto.NotifyTypeQuotaExceed, "标题", "正文", []any{"提示语", "$1.00"}).
		WithVars(map[string]string{"prompt": "提示语", "quota": "$1.00", "link": "https://example.com/wallet"})
	out := RenderText("{{prompt}} / {{quota}} / {{link}} / {{value}}", notify)
	if out != "提示语 / $1.00 / https://example.com/wallet / 提示语" {
		t.Fatalf("unexpected render: %q", out)
	}
}

func TestApplyRespectsDisabledAndOverrides(t *testing.T) {
	if err := SetOverridesFromJSONString(`{}`); err != nil {
		t.Fatalf("reset: %v", err)
	}
	base := dto.NewNotify(dto.NotifyTypeQuotaExceed, "内置标题", "内置正文", nil).
		WithVars(map[string]string{"quota": "$1.00"})

	if _, disabled := Apply(base); disabled {
		t.Fatal("empty overrides must not disable anything")
	}

	if err := SetOverridesFromJSONString(`{"quota_exceed":{"subject":"自定义标题","body":"余额 {{quota}}"}}`); err != nil {
		t.Fatalf("set override: %v", err)
	}
	rendered, disabled := Apply(base)
	if disabled {
		t.Fatal("override without disabled must still send")
	}
	if rendered.Title != "自定义标题" || rendered.Content != "余额 $1.00" {
		t.Fatalf("override not applied: %#v", rendered)
	}

	if err := SetOverridesFromJSONString(`{"quota_exceed":{"disabled":true}}`); err != nil {
		t.Fatalf("set disabled: %v", err)
	}
	if _, disabled := Apply(base); !disabled {
		t.Fatal("disabled override must drop the notification")
	}
	if err := SetOverridesFromJSONString(`{}`); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
}

func TestValidateOverrideRejectsBadInput(t *testing.T) {
	cases := map[string]Override{
		"unknown placeholder": {Body: "{{secret}}"},
		"script tag":          {Body: "<script>alert(1)</script>"},
		"event attribute":     {Body: `<a href="https://x">x</a><p onmouseover="x()">y</p>`},
		"unsupported tag":     {Body: "<iframe src=x></iframe>"},
		"too long":            {Subject: strings.Repeat("主", maxSubjectRunes+1)},
	}
	for name, override := range cases {
		if err := ValidateOverride(dto.NotifyTypeQuotaExceed, override); err == nil {
			t.Fatalf("%s: expected rejection", name)
		}
	}
	if err := ValidateOverride(dto.NotifyTypeQuotaExceed, Override{
		Subject: "余额提醒",
		Body:    "<p>剩余 {{quota}}，<a href=\"{{link}}\">去充值</a></p><br/>",
	}); err != nil {
		t.Fatalf("valid template rejected: %v", err)
	}
}

func TestValidateOverrideRejectsReadOnlyTypes(t *testing.T) {
	if err := ValidateOverride("mail_verification", Override{Body: "x"}); err == nil {
		t.Fatal("read-only mail templates must not be editable")
	}
}

func TestCatalogCoversEveryNotifyType(t *testing.T) {
	if err := i18n.Init(); err != nil {
		t.Fatalf("i18n init: %v", err)
	}
	want := []string{
		dto.NotifyTypeQuotaExceed,
		dto.NotifyTypeChannelUpdate,
		dto.NotifyTypeChannelTest,
		dto.NotifyTypeAccountProbe,
		dto.NotifyTypeAccountStatus,
		dto.NotifyTypeModelChange,
		dto.NotifyTypeHealthDigest,
		dto.NotifyTypeTopUpSuccess,
		dto.NotifyTypeRedemptionClaim,
		dto.NotifyTypeQuotaAdjusted,
		dto.NotifyTypeSpacePurchase,
		dto.NotifyTypePaymentFailed,
		dto.NotifyTypeSubscriptionExpiring,
		dto.NotifyTypeSubscriptionAutoRenewFailed,
		dto.NotifyTypeSubscriptionEnded,
		dto.NotifyTypeSubscriptionChanged,
		dto.NotifyTypeSecurityPassword,
		dto.NotifyTypeSecurityTwoFA,
		dto.NotifyTypeSecurityPasskey,
		dto.NotifyTypeSecurityOAuth,
		dto.NotifyTypeSecuritySession,
		dto.NotifyTypeSecurityLogin,
		dto.NotifyTypeSecurityToken,
		dto.NotifyTypeUserStatus,
		dto.NotifyTypeApiDomainChange,
		dto.NotifyTypeAnnouncement,
		dto.NotifyTypeInviteActivated,
		dto.NotifyTypeCreditChange,
		dto.NotifyTypeGroupChange,
	}
	for _, typ := range want {
		descriptor, ok := DescriptorFor(typ)
		if !ok {
			t.Fatalf("catalog is missing %q", typ)
		}
		if descriptor.DefaultSubject("zh-CN") == "" || descriptor.DefaultBody("zh-CN") == "" {
			t.Fatalf("%q has empty default copy", typ)
		}
	}
}

func TestParseOverridesRejectsUnknownType(t *testing.T) {
	if _, err := ParseOverrides(`{"nope":{"body":"x"}}`); err == nil {
		t.Fatal("unknown notify type must be rejected")
	}
}
