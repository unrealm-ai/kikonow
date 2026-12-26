package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
)

const (
	SMSProviderAliyun  = "aliyun"
	SMSProviderTencent = "tencent"

	DefaultTencentSMSRegion = "ap-guangzhou"
)

type SMSPolicy struct {
	Enabled bool `json:"enabled"`
}

type SMSPolicyReader func(context.Context) (SMSPolicy, error)

type SMSSettings struct {
	SMSPolicy
	Provider           string `json:"provider"`
	SignName           string `json:"sign_name"`
	TemplateCode       string `json:"template_code"`
	Region             string `json:"region"`
	SDKAppID           string `json:"sdk_app_id"`
	AccessKeyID        string `json:"access_key_id"`
	TemplateIncludeTTL bool   `json:"template_include_ttl"`
}

type SMSSettingsDraft struct {
	SMSSettings
	Version         int64  `json:"version"`
	AccessKeySecret string `json:"access_key_secret,omitempty"`
	TestPhone       string `json:"test_phone,omitempty"`
	TestReceipt     string `json:"test_receipt,omitempty"`
}

type SMSSettingsView struct {
	SMSSettings
	Version          int64  `json:"version"`
	Source           string `json:"source"`
	SecretConfigured bool   `json:"secret_configured"`
}

type SMSSettingsRecord struct {
	SMSSettings
	Version    int64
	Ciphertext []byte
}

type SMSSettingsStore interface {
	Read(context.Context) (SMSSettingsRecord, error)
	ReadPolicy(context.Context) (SMSPolicy, error)
	RequireAdmin(context.Context, string) error
	Save(context.Context, string, int64, SMSSettingsRecord) (SMSSettingsRecord, error)
}

type SMSSettingsService struct {
	Store     SMSSettingsStore
	Secret    []byte
	SendTest  func(context.Context, SMSSettingsDraft, string, string) error
	AllowTest func(context.Context, string, int, time.Duration) error
	Now       func() time.Time
}

var (
	smsRegionPattern = regexp.MustCompile(`^[a-z0-9-]{2,32}$`)
	smsSDKAppPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	chinaPhoneClean  = strings.NewReplacer(" ", "", "-", "", "\t", "")
)

// NormalizeChinaPhone validates a mainland China 11-digit mobile number and returns canonical +86 E.164 format.
func NormalizeChinaPhone(raw string) (string, error) {
	cleaned := chinaPhoneClean.Replace(strings.TrimSpace(raw))
	digits := cleaned
	if strings.HasPrefix(digits, "+86") {
		digits = digits[3:]
	} else if len(digits) == 13 && strings.HasPrefix(digits, "86") {
		digits = digits[2:]
	}
	if len(digits) != 11 || digits[0] != '1' || digits[1] < '3' || digits[1] > '9' {
		return "", Fail("invalid_phone", 400, "请输入有效的 11 位中国大陆手机号")
	}
	for i := range len(digits) {
		if digits[i] < '0' || digits[i] > '9' {
			return "", Fail("invalid_phone", 400, "请输入有效的 11 位中国大陆手机号")
		}
	}
	return "+86" + digits, nil
}

// NationalChinaPhone strips the +86 prefix for providers like Aliyun mainland SMS.
func NationalChinaPhone(canonical string) string {
	return strings.TrimPrefix(canonical, "+86")
}

// DefaultSMSDisplayName builds a concise non-identifying default display name from a canonical China mobile number.
func DefaultSMSDisplayName(canonical string) string {
	digits := NationalChinaPhone(canonical)
	if len(digits) >= 4 {
		return "用户 " + digits[len(digits)-4:]
	}
	return "手机用户"
}

func (s *SMSSettingsService) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *SMSSettingsService) Policy(ctx context.Context) (SMSPolicy, error) {
	return s.Store.ReadPolicy(ctx)
}

func (s *SMSSettingsService) Runtime(ctx context.Context) (SMSSettingsDraft, error) {
	record, err := s.Store.Read(ctx)
	if err != nil {
		return SMSSettingsDraft{}, err
	}
	draft := SMSSettingsDraft{SMSSettings: record.SMSSettings, Version: record.Version}
	if record.Enabled {
		draft.AccessKeySecret, err = s.open(record.Ciphertext)
	}
	return draft, err
}

func (s *SMSSettingsService) Get(ctx context.Context, actor string) (SMSSettingsView, error) {
	if err := s.Store.RequireAdmin(ctx, actor); err != nil {
		return SMSSettingsView{}, err
	}
	record, err := s.Store.Read(ctx)
	if err != nil {
		return SMSSettingsView{}, err
	}
	if record.Version == 0 {
		return SMSSettingsView{Source: "unset"}, nil
	}
	return smsSettingsView(record), nil
}

func smsSettingsView(r SMSSettingsRecord) SMSSettingsView {
	return SMSSettingsView{
		SMSSettings:      r.SMSSettings,
		Version:          r.Version,
		Source:           "database",
		SecretConfigured: len(r.Ciphertext) > 0,
	}
}

func SMSSettingsConflict() error {
	return Fail("sms_settings_version_conflict", 409, "短信设置已更新，请刷新后重试")
}

func invalidSMSSettings(message string) error {
	return Fail("invalid_sms_settings", 400, message)
}

func sameSMSCredentials(a, b SMSSettings) bool {
	return a.Provider == b.Provider && a.AccessKeyID == b.AccessKeyID && a.SDKAppID == b.SDKAppID
}

func normalizeSMSSettings(in SMSSettingsDraft) SMSSettingsDraft {
	in.Provider = strings.ToLower(strings.TrimSpace(in.Provider))
	in.SignName = strings.TrimSpace(in.SignName)
	in.TemplateCode = strings.TrimSpace(in.TemplateCode)
	in.Region = strings.ToLower(strings.TrimSpace(in.Region))
	in.SDKAppID = strings.TrimSpace(in.SDKAppID)
	in.AccessKeyID = strings.TrimSpace(in.AccessKeyID)
	in.AccessKeySecret = strings.TrimSpace(in.AccessKeySecret)
	in.TestPhone = strings.TrimSpace(in.TestPhone)
	if in.Provider == SMSProviderAliyun {
		in.TemplateIncludeTTL = false
	} else if in.Provider == SMSProviderTencent && in.Region == "" {
		in.Region = DefaultTencentSMSRegion
	}
	return in
}

func validateSMSSettings(in SMSSettingsDraft, test bool) error {
	if in.Version < 0 {
		return invalidSMSSettings("短信配置版本号无效")
	}
	joined := in.Provider + in.SignName + in.TemplateCode + in.Region + in.SDKAppID + in.AccessKeyID + in.AccessKeySecret
	if strings.ContainsAny(joined, "\x00\r\n") ||
		len([]rune(in.SignName)) > 64 || len(in.TemplateCode) > 64 || len(in.Region) > 32 ||
		len(in.SDKAppID) > 64 || len(in.AccessKeyID) > 128 || len(in.AccessKeySecret) > 256 {
		return invalidSMSSettings("短信配置字段格式无效或超出长度限制")
	}
	if !in.Enabled && !test {
		return nil
	}
	switch in.Provider {
	case SMSProviderAliyun:
		if in.SDKAppID != "" {
			return invalidSMSSettings("阿里云短信不需要填写 SDK AppID")
		}
		if in.Region != "" && !smsRegionPattern.MatchString(in.Region) {
			return invalidSMSSettings("短信服务地域格式无效")
		}
	case SMSProviderTencent:
		if !smsSDKAppPattern.MatchString(in.SDKAppID) {
			return invalidSMSSettings("请填写有效的腾讯云短信 SDK AppID")
		}
		if !smsRegionPattern.MatchString(in.Region) {
			return invalidSMSSettings("请填写有效的腾讯云地域，例如 ap-guangzhou")
		}
	default:
		return invalidSMSSettings("请选择支持的短信服务商（阿里云或腾讯云）")
	}
	if in.SignName == "" || in.TemplateCode == "" || in.AccessKeyID == "" {
		return invalidSMSSettings("请完整填写短信签名、模板编码和访问密钥 ID")
	}
	return nil
}

func prepareDisabledSMSSettings(in SMSSettingsDraft, old SMSSettingsRecord) (SMSSettingsDraft, SMSSettingsRecord, error) {
	hasFields := in.Provider != "" || in.SignName != "" || in.TemplateCode != "" || in.Region != "" || in.SDKAppID != "" || in.AccessKeyID != "" || in.TemplateIncludeTTL
	baseline := old.SMSSettings
	sameAsSaved := in.Provider == baseline.Provider &&
		in.SignName == baseline.SignName &&
		in.TemplateCode == baseline.TemplateCode &&
		in.Region == baseline.Region &&
		in.SDKAppID == baseline.SDKAppID &&
		in.AccessKeyID == baseline.AccessKeyID &&
		in.TemplateIncludeTTL == baseline.TemplateIncludeTTL
	if in.AccessKeySecret != "" || (hasFields && !sameAsSaved) {
		return in, old, invalidSMSSettings("停用短信不能同时更改服务商配置或凭据")
	}
	in.SMSSettings = old.SMSSettings
	in.Enabled = false
	return in, old, nil
}

func (s *SMSSettingsService) prepare(ctx context.Context, in SMSSettingsDraft, test bool) (SMSSettingsDraft, SMSSettingsRecord, error) {
	old, err := s.Store.Read(ctx)
	if err != nil {
		return in, old, err
	}
	if old.Version != in.Version {
		return in, old, SMSSettingsConflict()
	}
	in = normalizeSMSSettings(in)
	if err = validateSMSSettings(in, test); err != nil {
		return in, old, err
	}
	if !in.Enabled && !test {
		return prepareDisabledSMSSettings(in, old)
	}
	if in.AccessKeySecret == "" && sameSMSCredentials(in.SMSSettings, old.SMSSettings) && len(old.Ciphertext) > 0 {
		in.AccessKeySecret, err = s.open(old.Ciphertext)
		if err != nil {
			return in, old, err
		}
	}
	if in.AccessKeySecret == "" {
		return in, old, invalidSMSSettings("请输入访问密钥 Secret；更换服务商、账号或应用时不能沿用旧密钥")
	}
	return in, old, nil
}

func (s *SMSSettingsService) Save(ctx context.Context, actor string, in SMSSettingsDraft) (SMSSettingsView, error) {
	if err := s.Store.RequireAdmin(ctx, actor); err != nil {
		return SMSSettingsView{}, err
	}
	candidate, old, err := s.prepare(ctx, in, false)
	if err != nil {
		return SMSSettingsView{}, err
	}
	if candidate.Enabled && !s.validSMSTestReceipt(actor, candidate, s.now()) {
		return SMSSettingsView{}, Fail("sms_test_required", 400, "请先成功发送测试短信，再保存并启用")
	}
	sealed := old.Ciphertext
	if candidate.Enabled {
		sealed, err = s.seal(candidate.AccessKeySecret)
		if err != nil {
			return SMSSettingsView{}, err
		}
	}
	record, err := s.Store.Save(ctx, actor, in.Version, SMSSettingsRecord{SMSSettings: candidate.SMSSettings, Ciphertext: sealed})
	if err != nil {
		return SMSSettingsView{}, err
	}
	return smsSettingsView(record), nil
}

func (s *SMSSettingsService) Test(ctx context.Context, actor string, in SMSSettingsDraft) (string, error) {
	if err := s.Store.RequireAdmin(ctx, actor); err != nil {
		return "", err
	}
	phone, err := NormalizeChinaPhone(in.TestPhone)
	if err != nil {
		return "", err
	}
	candidate, _, err := s.prepare(ctx, in, true)
	if err != nil {
		return "", err
	}
	if s.AllowTest != nil {
		if err = s.AllowTest(ctx, "platform-sms-test:"+HashToken(actor), 5, 10*time.Minute); err != nil {
			return "", err
		}
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	if s.SendTest == nil || s.SendTest(ctx, candidate, phone, code) != nil {
		return "", Fail("sms_test_failed", 400, "测试短信发送失败，请检查服务商配置、签名与模板")
	}
	return s.issueSMSTestReceipt(actor, candidate, s.now())
}

func (s *SMSSettingsService) cipher() (cipher.AEAD, error) {
	if len(s.Secret) < 32 {
		return nil, errors.New("sms settings encryption unavailable")
	}
	key := sha256.Sum256(append([]byte("kiko:platform-sms-secret:v1:"), s.Secret...))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

const smsSettingsAAD = "kiko:platform-sms-settings:singleton:v1"

func (s *SMSSettingsService) seal(value string) ([]byte, error) {
	if value == "" {
		return nil, nil
	}
	a, err := s.cipher()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, a.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, err
	}
	return a.Seal(nonce, nonce, []byte(value), []byte(smsSettingsAAD)), nil
}

func (s *SMSSettingsService) open(raw []byte) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}
	a, err := s.cipher()
	if err != nil {
		return "", err
	}
	n := a.NonceSize()
	if len(raw) < n {
		return "", errors.New("invalid SMS secret ciphertext")
	}
	value, err := a.Open(nil, raw[:n], raw[n:], []byte(smsSettingsAAD))
	return string(value), err
}
