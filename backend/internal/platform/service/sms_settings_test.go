package service

import (
	"bytes"
	"testing"
	"time"
)

func TestNormalizeChinaPhone(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"13800138000", "+8613800138000"},
		{" 138 0013 8000 ", "+8613800138000"},
		{"138-0013-8000", "+8613800138000"},
		{"+8613800138000", "+8613800138000"},
		{"+86 138-0013-8000", "+8613800138000"},
		{"8619912345678", "+8619912345678"},
	} {
		got, err := NormalizeChinaPhone(tc.raw)
		if err != nil || got != tc.want {
			t.Fatalf("NormalizeChinaPhone(%q) = (%q, %v), want (%q, nil)", tc.raw, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "12800138000", "1380013800", "138001380001", "+14155552671", "1380013800a", "+86+8613800138000"} {
		if got, err := NormalizeChinaPhone(bad); err == nil {
			t.Fatalf("NormalizeChinaPhone(%q) unexpectedly succeeded: %q", bad, got)
		}
	}
	if got := DefaultSMSDisplayName("+8613800138000"); got != "用户 8000" {
		t.Fatalf("DefaultSMSDisplayName = %q, want 用户 8000", got)
	}
}

func TestSMSTestReceiptBindingAndExpiry(t *testing.T) {
	svc := &SMSSettingsService{Secret: bytes.Repeat([]byte("s"), 32)}
	now := time.Unix(1_700_000_000, 0).UTC()
	draft := SMSSettingsDraft{
		Version:         1,
		AccessKeySecret: "fixture-secret",
		SMSSettings: SMSSettings{
			SMSPolicy:    SMSPolicy{Enabled: true},
			Provider:     SMSProviderTencent,
			SignName:     "KIKO",
			TemplateCode: "123456",
			Region:       "ap-guangzhou",
			SDKAppID:     "1400001234",
			AccessKeyID:  "AKID-fixture",
		},
	}
	receipt, err := svc.issueSMSTestReceipt("admin-1", draft, now)
	if err != nil || receipt == "" {
		t.Fatalf("issueSMSTestReceipt failed: %v", err)
	}
	draft.TestReceipt = receipt
	if !svc.validSMSTestReceipt("admin-1", draft, now.Add(9*time.Minute)) {
		t.Fatal("receipt should be valid before expiry")
	}
	if svc.validSMSTestReceipt("admin-1", draft, now.Add(10*time.Minute)) {
		t.Fatal("receipt should expire at 10 minutes")
	}
	if svc.validSMSTestReceipt("admin-2", draft, now) {
		t.Fatal("receipt should be bound to actor")
	}
	for name, mutate := range map[string]func(*SMSSettingsDraft){
		"version":    func(d *SMSSettingsDraft) { d.Version = 2 },
		"provider":   func(d *SMSSettingsDraft) { d.Provider = SMSProviderAliyun },
		"sign":       func(d *SMSSettingsDraft) { d.SignName = "Other" },
		"template":   func(d *SMSSettingsDraft) { d.TemplateCode = "999999" },
		"region":     func(d *SMSSettingsDraft) { d.Region = "ap-beijing" },
		"sdk_app_id": func(d *SMSSettingsDraft) { d.SDKAppID = "1400009999" },
		"ak":         func(d *SMSSettingsDraft) { d.AccessKeyID = "AKID-other" },
		"secret":     func(d *SMSSettingsDraft) { d.AccessKeySecret = "other-secret" },
		"ttl_flag":   func(d *SMSSettingsDraft) { d.TemplateIncludeTTL = true },
	} {
		mutated := draft
		mutate(&mutated)
		if svc.validSMSTestReceipt("admin-1", mutated, now) {
			t.Fatalf("receipt remained valid after mutating %s", name)
		}
	}
}
