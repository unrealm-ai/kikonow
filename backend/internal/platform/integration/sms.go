package integration

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

const (
	defaultAliyunSMSEndpoint  = "https://dysmsapi.aliyuncs.com/"
	defaultTencentSMSEndpoint = "https://sms.tencentcloudapi.com/"
	smsCodeTTLMinutes         = "5"
	maxSMSResponseBytes       = 64 << 10
)

type SMSClient struct {
	HTTP            *http.Client
	AliyunEndpoint  string
	TencentEndpoint string
	Now             func() time.Time
	Nonce           func() (string, error)
}

func (c *SMSClient) httpClient() *http.Client {
	if c != nil && c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *SMSClient) now() time.Time {
	if c != nil && c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

func (c *SMSClient) nonce() (string, error) {
	if c != nil && c.Nonce != nil {
		return c.Nonce()
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// SendVerificationCode sends a 6-digit verification code via the configured SMS provider.
func (c *SMSClient) SendVerificationCode(ctx context.Context, d service.SMSSettingsDraft, canonicalPhone, code string) error {
	switch d.Provider {
	case service.SMSProviderAliyun:
		return c.sendAliyun(ctx, d, canonicalPhone, code)
	case service.SMSProviderTencent:
		return c.sendTencent(ctx, d, canonicalPhone, code)
	default:
		return errors.New("unsupported SMS provider")
	}
}

func (c *SMSClient) sendAliyun(ctx context.Context, d service.SMSSettingsDraft, canonicalPhone, code string) error {
	endpoint := defaultAliyunSMSEndpoint
	if c != nil && c.AliyunEndpoint != "" {
		endpoint = c.AliyunEndpoint
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" {
		return errors.New("invalid Aliyun SMS endpoint")
	}
	paramJSON, err := json.Marshal(map[string]string{"code": code})
	if err != nil {
		return err
	}
	params := []struct{ k, v string }{
		{"PhoneNumbers", service.NationalChinaPhone(canonicalPhone)},
		{"SignName", d.SignName},
		{"TemplateCode", d.TemplateCode},
		{"TemplateParam", string(paramJSON)},
	}
	sort.Slice(params, func(i, j int) bool { return params[i].k < params[j].k })
	var queryParts []string
	for _, p := range params {
		queryParts = append(queryParts, aliyunPercentEncode(p.k)+"="+aliyunPercentEncode(p.v))
	}
	canonicalQuery := strings.Join(queryParts, "&")
	canonicalURI := parsed.Path
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	nonce, err := c.nonce()
	if err != nil {
		return err
	}
	dateHeader := c.now().Format("2006-01-02T15:04:05Z")
	payloadHash := sha256Hex(nil)
	signedHeaders := "host;x-acs-action;x-acs-content-sha256;x-acs-date;x-acs-signature-nonce;x-acs-version"
	canonicalHeaders := fmt.Sprintf(
		"host:%s\nx-acs-action:SendSms\nx-acs-content-sha256:%s\nx-acs-date:%s\nx-acs-signature-nonce:%s\nx-acs-version:2017-05-25\n",
		strings.ToLower(parsed.Host),
		payloadHash,
		dateHeader,
		nonce,
	)
	canonicalRequest := "POST\n" + canonicalURI + "\n" + canonicalQuery + "\n" + canonicalHeaders + "\n" + signedHeaders + "\n" + payloadHash
	stringToSign := "ACS3-HMAC-SHA256\n" + sha256Hex([]byte(canonicalRequest))
	signature := hex.EncodeToString(hmacSHA256([]byte(d.AccessKeySecret), stringToSign))
	authHeader := fmt.Sprintf("ACS3-HMAC-SHA256 Credential=%s,SignedHeaders=%s,Signature=%s", d.AccessKeyID, signedHeaders, signature)

	reqURL := parsed.Scheme + "://" + parsed.Host + canonicalURI + "?" + canonicalQuery
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, nil)
	if err != nil {
		return err
	}
	req.Host = parsed.Host
	req.Header.Set("x-acs-action", "SendSms")
	req.Header.Set("x-acs-version", "2017-05-25")
	req.Header.Set("x-acs-date", dateHeader)
	req.Header.Set("x-acs-signature-nonce", nonce)
	req.Header.Set("x-acs-content-sha256", payloadHash)
	req.Header.Set("Authorization", authHeader)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("aliyun sms request: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // Read body below; close errors are non-actionable.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSMSResponseBytes))
	if err != nil {
		return fmt.Errorf("aliyun sms response read: %w", err)
	}
	var out struct {
		Code    string `json:"Code"`
		Message string `json:"Message"`
	}
	if err = json.Unmarshal(body, &out); err != nil {
		return fmt.Errorf("aliyun sms response status %d", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || out.Code != "OK" {
		return fmt.Errorf("aliyun sms rejected: %s", out.Code)
	}
	return nil
}

func (c *SMSClient) sendTencent(ctx context.Context, d service.SMSSettingsDraft, canonicalPhone, code string) error {
	endpoint := defaultTencentSMSEndpoint
	if c != nil && c.TencentEndpoint != "" {
		endpoint = c.TencentEndpoint
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" {
		return errors.New("invalid Tencent SMS endpoint")
	}
	region := d.Region
	if region == "" {
		region = service.DefaultTencentSMSRegion
	}
	templateParams := []string{code}
	if d.TemplateIncludeTTL {
		templateParams = append(templateParams, smsCodeTTLMinutes)
	}
	payload, err := json.Marshal(struct {
		PhoneNumberSet   []string `json:"PhoneNumberSet"`
		SmsSdkAppId      string   `json:"SmsSdkAppId"`
		SignName         string   `json:"SignName"`
		TemplateId       string   `json:"TemplateId"`
		TemplateParamSet []string `json:"TemplateParamSet"`
	}{
		PhoneNumberSet:   []string{canonicalPhone},
		SmsSdkAppId:      d.SDKAppID,
		SignName:         d.SignName,
		TemplateId:       d.TemplateCode,
		TemplateParamSet: templateParams,
	})
	if err != nil {
		return err
	}
	now := c.now()
	timestamp := strconv.FormatInt(now.Unix(), 10)
	date := now.Format("2006-01-02")
	const (
		contentType   = "application/json; charset=utf-8"
		action        = "SendSms"
		version       = "2021-01-11"
		tcService     = "sms"
		signedHeaders = "content-type;host;x-tc-action"
	)
	canonicalURI := parsed.Path
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	canonicalHeaders := fmt.Sprintf("content-type:%s\nhost:%s\nx-tc-action:%s\n",
		contentType, strings.ToLower(parsed.Host), strings.ToLower(action))
	hashedPayload := sha256Hex(payload)
	canonicalRequest := "POST\n" + canonicalURI + "\n\n" + canonicalHeaders + "\n" + signedHeaders + "\n" + hashedPayload
	credentialScope := date + "/" + tcService + "/tc3_request"
	stringToSign := "TC3-HMAC-SHA256\n" + timestamp + "\n" + credentialScope + "\n" + sha256Hex([]byte(canonicalRequest))

	secretDate := hmacSHA256([]byte("TC3"+d.AccessKeySecret), date)
	secretService := hmacSHA256(secretDate, tcService)
	secretSigning := hmacSHA256(secretService, "tc3_request")
	signature := hex.EncodeToString(hmacSHA256(secretSigning, stringToSign))
	authHeader := fmt.Sprintf("TC3-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		d.AccessKeyID, credentialScope, signedHeaders, signature)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Host = parsed.Host
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-TC-Action", action)
	req.Header.Set("X-TC-Version", version)
	req.Header.Set("X-TC-Region", region)
	req.Header.Set("X-TC-Timestamp", timestamp)
	req.Header.Set("Authorization", authHeader)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("tencent sms request: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // Read body below; close errors are non-actionable.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSMSResponseBytes))
	if err != nil {
		return fmt.Errorf("tencent sms response read: %w", err)
	}
	var out struct {
		Response struct {
			Error *struct {
				Code    string `json:"Code"`
				Message string `json:"Message"`
			} `json:"Error"`
			SendStatusSet []struct {
				Code    string `json:"Code"`
				Message string `json:"Message"`
			} `json:"SendStatusSet"`
		} `json:"Response"`
	}
	if err = json.Unmarshal(body, &out); err != nil {
		return fmt.Errorf("tencent sms response status %d", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("tencent sms http status %d", resp.StatusCode)
	}
	if out.Response.Error != nil {
		return fmt.Errorf("tencent sms error: %s", out.Response.Error.Code)
	}
	if len(out.Response.SendStatusSet) != 1 || out.Response.SendStatusSet[0].Code != "Ok" {
		codeStr := "empty_status"
		if len(out.Response.SendStatusSet) > 0 {
			codeStr = out.Response.SendStatusSet[0].Code
		}
		return fmt.Errorf("tencent sms rejected: %s", codeStr)
	}
	return nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, message string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(message))
	return mac.Sum(nil)
}

func aliyunPercentEncode(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := range len(s) {
		ch := s[i]
		if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') ||
			ch == '-' || ch == '_' || ch == '.' || ch == '~' {
			b.WriteByte(ch)
		} else {
			fmt.Fprintf(&b, "%%%02X", ch)
		}
	}
	return b.String()
}

type RuntimeSMS struct {
	Resolve func(context.Context) (service.SMSSettingsDraft, error)
	Client  *SMSClient
}

func (s RuntimeSMS) SendCode(ctx context.Context, canonicalPhone, _ string, code string) error {
	current, err := s.Resolve(ctx)
	if err != nil {
		return err
	}
	if !current.Enabled {
		return errors.New("sms service disabled")
	}
	return s.Client.SendVerificationCode(ctx, current, canonicalPhone, code)
}
