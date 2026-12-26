package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func TestSMSClientAliyunSigningAndOutcome(t *testing.T) {
	var gotMethod, gotAction, gotVersion, gotDate, gotNonce, gotPayloadHash, gotAuth string
	var gotQuery map[string]string
	replyCode := "OK"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotAction = r.Header.Get("x-acs-action")
		gotVersion = r.Header.Get("x-acs-version")
		gotDate = r.Header.Get("x-acs-date")
		gotNonce = r.Header.Get("x-acs-signature-nonce")
		gotPayloadHash = r.Header.Get("x-acs-content-sha256")
		gotAuth = r.Header.Get("Authorization")
		gotQuery = map[string]string{
			"PhoneNumbers":  r.URL.Query().Get("PhoneNumbers"),
			"SignName":      r.URL.Query().Get("SignName"),
			"TemplateCode":  r.URL.Query().Get("TemplateCode"),
			"TemplateParam": r.URL.Query().Get("TemplateParam"),
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]string{"Code": replyCode, "Message": replyCode}); err != nil {
			t.Errorf("encode aliyun reply: %v", err)
		}
	}))
	defer srv.Close()

	client := &SMSClient{
		HTTP:           srv.Client(),
		AliyunEndpoint: srv.URL + "/",
		Now:            func() time.Time { return time.Date(2026, 6, 6, 10, 0, 0, 0, time.UTC) },
		Nonce:          func() (string, error) { return "fixed-nonce-1234", nil },
	}
	draft := service.SMSSettingsDraft{
		SMSSettings: service.SMSSettings{
			SMSPolicy:    service.SMSPolicy{Enabled: true},
			Provider:     service.SMSProviderAliyun,
			SignName:     "KIKO 平台",
			TemplateCode: "SMS_154950909",
			AccessKeyID:  "LTAI-fixture-key",
		},
		AccessKeySecret: "fixture-aliyun-secret",
	}
	if err := client.SendVerificationCode(context.Background(), draft, "+8613800138000", "482910"); err != nil {
		t.Fatalf("sendAliyun failed: %v", err)
	}
	if gotMethod != http.MethodPost || gotAction != "SendSms" || gotVersion != "2017-05-25" || gotDate != "2026-06-06T10:00:00Z" || gotNonce != "fixed-nonce-1234" {
		t.Fatalf("unexpected headers: method=%s action=%s version=%s date=%s nonce=%s", gotMethod, gotAction, gotVersion, gotDate, gotNonce)
	}
	if gotPayloadHash != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Fatalf("unexpected payload hash: %s", gotPayloadHash)
	}
	if !strings.HasPrefix(gotAuth, "ACS3-HMAC-SHA256 Credential=LTAI-fixture-key,SignedHeaders=host;x-acs-action;x-acs-content-sha256;x-acs-date;x-acs-signature-nonce;x-acs-version,Signature=") {
		t.Fatalf("unexpected Authorization header: %s", gotAuth)
	}
	if strings.Contains(gotAuth, "fixture-aliyun-secret") {
		t.Fatal("secret leaked in Authorization header")
	}
	if gotQuery["PhoneNumbers"] != "13800138000" || gotQuery["SignName"] != "KIKO 平台" || gotQuery["TemplateCode"] != "SMS_154950909" || gotQuery["TemplateParam"] != `{"code":"482910"}` {
		t.Fatalf("unexpected query params: %+v", gotQuery)
	}

	replyCode = "isv.BUSINESS_LIMIT_CONTROL"
	if err := client.SendVerificationCode(context.Background(), draft, "+8613800138000", "482910"); err == nil {
		t.Fatal("expected error on non-OK Aliyun response code")
	}
}

func TestSMSClientTencentSigningAndTTLParam(t *testing.T) {
	var gotHeaders http.Header
	var gotBody struct {
		PhoneNumberSet   []string `json:"PhoneNumberSet"`
		SmsSdkAppId      string   `json:"SmsSdkAppId"`
		SignName         string   `json:"SignName"`
		TemplateId       string   `json:"TemplateId"`
		TemplateParamSet []string `json:"TemplateParamSet"`
	}
	statusCode := "Ok"
	var topError map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header.Clone()
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode tencent request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		if topError != nil {
			if err := json.NewEncoder(w).Encode(map[string]any{"Response": map[string]any{"Error": topError}}); err != nil {
				t.Errorf("encode tencent error: %v", err)
			}
			return
		}
		if err := json.NewEncoder(w).Encode(map[string]any{
			"Response": map[string]any{
				"SendStatusSet": []map[string]string{{"Code": statusCode, "Message": "send status"}},
			},
		}); err != nil {
			t.Errorf("encode tencent reply: %v", err)
		}
	}))
	defer srv.Close()

	client := &SMSClient{
		HTTP:            srv.Client(),
		TencentEndpoint: srv.URL + "/",
		Now:             func() time.Time { return time.Unix(1717000000, 0).UTC() },
	}
	draft := service.SMSSettingsDraft{
		SMSSettings: service.SMSSettings{
			SMSPolicy:          service.SMSPolicy{Enabled: true},
			Provider:           service.SMSProviderTencent,
			SignName:           "KIKO",
			TemplateCode:       "449739",
			Region:             "ap-guangzhou",
			SDKAppID:           "1400006666",
			AccessKeyID:        "AKID-fixture",
			TemplateIncludeTTL: true,
		},
		AccessKeySecret: "fixture-tencent-secret",
	}
	if err := client.SendVerificationCode(context.Background(), draft, "+8613800138000", "901234"); err != nil {
		t.Fatalf("sendTencent failed: %v", err)
	}
	if gotHeaders.Get("X-TC-Action") != "SendSms" || gotHeaders.Get("X-TC-Version") != "2021-01-11" ||
		gotHeaders.Get("X-TC-Region") != "ap-guangzhou" || gotHeaders.Get("X-TC-Timestamp") != "1717000000" {
		t.Fatalf("unexpected Tencent headers: %+v", gotHeaders)
	}
	auth := gotHeaders.Get("Authorization")
	if !strings.HasPrefix(auth, "TC3-HMAC-SHA256 Credential=AKID-fixture/2024-05-29/sms/tc3_request, SignedHeaders=content-type;host;x-tc-action, Signature=") {
		t.Fatalf("unexpected Tencent Authorization: %s", auth)
	}
	if strings.Contains(auth, "fixture-tencent-secret") {
		t.Fatal("secret leaked in Tencent Authorization")
	}
	if len(gotBody.PhoneNumberSet) != 1 || gotBody.PhoneNumberSet[0] != "+8613800138000" ||
		gotBody.SmsSdkAppId != "1400006666" || gotBody.SignName != "KIKO" || gotBody.TemplateId != "449739" ||
		len(gotBody.TemplateParamSet) != 2 || gotBody.TemplateParamSet[0] != "901234" || gotBody.TemplateParamSet[1] != "5" {
		t.Fatalf("unexpected Tencent payload: %+v", gotBody)
	}

	draft.TemplateIncludeTTL = false
	if err := client.SendVerificationCode(context.Background(), draft, "+8613800138000", "112233"); err != nil {
		t.Fatalf("sendTencent without TTL failed: %v", err)
	}
	if len(gotBody.TemplateParamSet) != 1 || gotBody.TemplateParamSet[0] != "112233" {
		t.Fatalf("unexpected single param set: %+v", gotBody.TemplateParamSet)
	}

	statusCode = "FailedOperation.TemplateIncorrectOrUnapproved"
	if err := client.SendVerificationCode(context.Background(), draft, "+8613800138000", "112233"); err == nil {
		t.Fatal("expected error on rejected Tencent SendStatusSet")
	}
	statusCode = "Ok"
	topError = map[string]string{"Code": "AuthFailure.SignatureFailure", "Message": "invalid signature"}
	if err := client.SendVerificationCode(context.Background(), draft, "+8613800138000", "112233"); err == nil {
		t.Fatal("expected error on Tencent top-level error")
	}
}
