// @muw-owned
package service

import (
	"testing"

	"github.com/QuantumNous/new-api/setting/operation_setting"
)

func TestAlipayTimeoutSeconds(t *testing.T) {
	setting := operation_setting.GetAlipaySetting()
	snapshot := *setting
	t.Cleanup(func() { *setting = snapshot })

	cases := map[string]int{
		"30m": 1800,
		"15m": 900,
		"1h":  3600,
		"2h":  7200,
		"1d":  86400,
		"":    1800,
		"abc": 1800,
		"0m":  1800,
		"-5m": 1800,
		"30M": 1800,
	}
	for express, want := range cases {
		setting.TimeoutExpress = express
		if got := AlipayTimeoutSeconds(); got != want {
			t.Fatalf("TimeoutExpress=%q: got %d, want %d", express, got, want)
		}
	}
}
