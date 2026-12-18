package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	DefaultSiteWechatGroupQR   = "/brand/community-group-qr.jpg"
	DefaultSiteContactEmail    = "public@weizhilingyu.com"
	DefaultSiteICPFiling       = "浙ICP备2023040519号-3"
	DefaultSiteCompanyName     = "杭州未知领域有限公司"
	DefaultSiteCompanyWebsite  = "https://weizhilingyu.com"
	MaxSiteContactEmails       = 3
	MaxSitePhoneRunes          = 64
	MaxSiteFilingRunes         = 120
	MaxSiteCompanyNameRunes    = 120
	MaxSiteURLBytes            = 512
	MaxSiteQRImageDecodedBytes = 1 << 20
)

type SiteConfig struct {
	WechatGroupQR        string   `json:"wechat_group_qr"`
	ContactEmails        []string `json:"contact_emails"`
	ContactPhone         string   `json:"contact_phone"`
	ICPFiling            string   `json:"icp_filing"`
	PublicSecurityFiling string   `json:"public_security_filing"`
	CompanyName          string   `json:"company_name"`
	CompanyWebsite       string   `json:"company_website"`
}

type SiteSettings struct {
	Version int64  `json:"version"`
	Source  string `json:"source"`
	SiteConfig
}

type SiteSettingsPatch struct {
	ExpectedVersion      *int64    `json:"expected_version"`
	WechatGroupQR        *string   `json:"wechat_group_qr"`
	ContactEmails        *[]string `json:"contact_emails"`
	ContactPhone         *string   `json:"contact_phone"`
	ICPFiling            *string   `json:"icp_filing"`
	PublicSecurityFiling *string   `json:"public_security_filing"`
	CompanyName          *string   `json:"company_name"`
	CompanyWebsite       *string   `json:"company_website"`
}

type SiteSettingsRepository interface {
	ReadAdmin(context.Context, string) (SiteSettings, bool, error)
	SaveAdmin(context.Context, string, int64, SiteConfig) (SiteSettings, error)
	ReadPublic(context.Context) (SiteSettings, bool, error)
}

type SiteSettingsService struct {
	Store SiteSettingsRepository
}

// DefaultSiteSettings returns the built-in default site configuration used
// before a platform administrator saves custom settings.
func DefaultSiteSettings() SiteSettings {
	return SiteSettings{
		Version: 0,
		Source:  "default",
		SiteConfig: SiteConfig{
			WechatGroupQR:        DefaultSiteWechatGroupQR,
			ContactEmails:        []string{DefaultSiteContactEmail},
			ContactPhone:         "",
			ICPFiling:            DefaultSiteICPFiling,
			PublicSecurityFiling: "",
			CompanyName:          DefaultSiteCompanyName,
			CompanyWebsite:       DefaultSiteCompanyWebsite,
		},
	}
}

func (s *SiteSettingsService) Get(ctx context.Context, actor string) (SiteSettings, error) {
	stored, found, err := s.Store.ReadAdmin(ctx, actor)
	if err != nil {
		return SiteSettings{}, err
	}
	if !found {
		return DefaultSiteSettings(), nil
	}
	return normalizeStoredSiteSettings(stored), nil
}

func (s *SiteSettingsService) GetPublic(ctx context.Context) (SiteConfig, error) {
	stored, found, err := s.Store.ReadPublic(ctx)
	if err != nil {
		return SiteConfig{}, err
	}
	if !found {
		return DefaultSiteSettings().SiteConfig, nil
	}
	return normalizeStoredSiteSettings(stored).SiteConfig, nil
}

func (s *SiteSettingsService) Save(ctx context.Context, actor string, patch SiteSettingsPatch) (SiteSettings, error) {
	if patch.ExpectedVersion == nil || *patch.ExpectedVersion < 0 ||
		patch.WechatGroupQR == nil ||
		patch.ContactEmails == nil ||
		patch.ContactPhone == nil ||
		patch.ICPFiling == nil ||
		patch.PublicSecurityFiling == nil ||
		patch.CompanyName == nil ||
		patch.CompanyWebsite == nil {
		return SiteSettings{}, Fail("invalid_request", 400, "请提供当前版本与完整的站点配置字段")
	}
	normalized, err := NormalizeSiteConfig(SiteConfig{
		WechatGroupQR:        *patch.WechatGroupQR,
		ContactEmails:        *patch.ContactEmails,
		ContactPhone:         *patch.ContactPhone,
		ICPFiling:            *patch.ICPFiling,
		PublicSecurityFiling: *patch.PublicSecurityFiling,
		CompanyName:          *patch.CompanyName,
		CompanyWebsite:       *patch.CompanyWebsite,
	})
	if err != nil {
		return SiteSettings{}, err
	}
	saved, err := s.Store.SaveAdmin(ctx, actor, *patch.ExpectedVersion, normalized)
	if err != nil {
		return SiteSettings{}, err
	}
	return normalizeStoredSiteSettings(saved), nil
}

func normalizeStoredSiteSettings(v SiteSettings) SiteSettings {
	v.Source = "database"
	if v.ContactEmails == nil {
		v.ContactEmails = []string{}
	}
	return v
}

func NormalizeSiteConfig(raw SiteConfig) (SiteConfig, error) {
	qr, err := NormalizeSiteQRImage(raw.WechatGroupQR)
	if err != nil {
		return SiteConfig{}, err
	}
	emails, err := NormalizeSiteContactEmails(raw.ContactEmails)
	if err != nil {
		return SiteConfig{}, err
	}
	phone, err := normalizeSiteText(raw.ContactPhone, MaxSitePhoneRunes, "invalid_site_phone", "联系电话格式无效或过长")
	if err != nil {
		return SiteConfig{}, err
	}
	icp, err := normalizeSiteText(raw.ICPFiling, MaxSiteFilingRunes, "invalid_site_icp_filing", "ICP 备案信息格式无效或过长")
	if err != nil {
		return SiteConfig{}, err
	}
	publicSecurity, err := normalizeSiteText(raw.PublicSecurityFiling, MaxSiteFilingRunes, "invalid_site_public_security_filing", "公安备案信息格式无效或过长")
	if err != nil {
		return SiteConfig{}, err
	}
	companyName, err := normalizeSiteText(raw.CompanyName, MaxSiteCompanyNameRunes, "invalid_site_company_name", "公司名称格式无效或过长")
	if err != nil {
		return SiteConfig{}, err
	}
	companyWebsite, err := NormalizeSiteURL(raw.CompanyWebsite)
	if err != nil {
		return SiteConfig{}, err
	}
	return SiteConfig{
		WechatGroupQR:        qr,
		ContactEmails:        emails,
		ContactPhone:         phone,
		ICPFiling:            icp,
		PublicSecurityFiling: publicSecurity,
		CompanyName:          companyName,
		CompanyWebsite:       companyWebsite,
	}, nil
}

func NormalizeSiteContactEmails(raw []string) ([]string, error) {
	if len(raw) > MaxSiteContactEmails {
		return nil, Fail("too_many_site_emails", 400, "最多配置 3 个联系邮箱")
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		if !utf8.ValidString(item) || strings.ContainsRune(item, 0) {
			return nil, Fail("invalid_site_email", 400, "请填写有效的联系邮箱地址")
		}
		trimmed := strings.TrimSpace(item)
		if !validSiteEmail(trimmed) {
			return nil, Fail("invalid_site_email", 400, "请填写有效的联系邮箱地址")
		}
		key := strings.ToLower(trimmed)
		if _, exists := seen[key]; exists {
			return nil, Fail("duplicate_site_email", 400, "联系邮箱不能重复")
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	return out, nil
}

func normalizeSiteText(raw string, maxRunes int, code, msg string) (string, error) {
	if !utf8.ValidString(raw) || strings.ContainsAny(raw, "\x00\r\n") {
		return "", Fail(code, 400, msg)
	}
	trimmed := strings.TrimSpace(raw)
	if utf8.RuneCountInString(trimmed) > maxRunes {
		return "", Fail(code, 400, msg)
	}
	return trimmed, nil
}

var siteStaticBrandPath = regexp.MustCompile(`^/brand/[a-zA-Z0-9._/-]+\.(?:png|jpe?g|webp)$`)

// NormalizeSiteQRImage validates a WeChat group QR code image reference. It accepts:
//   - empty string (no QR image)
//   - a built-in /brand/*.{png,jpg,jpeg,webp} path without traversal segments
//   - an HTTPS image URL up to 512 bytes
//   - a base64 PNG/JPEG/WebP data URL whose decoded magic bytes match its MIME
//     type and stay within 1 MiB.
func NormalizeSiteQRImage(raw string) (string, error) {
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", Fail("invalid_site_qr_image", 400, "二维码图片格式无效")
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if strings.HasPrefix(trimmed, "/brand/") {
		cleaned := path.Clean(trimmed)
		if cleaned != trimmed || strings.Contains(trimmed, "..") || !siteStaticBrandPath.MatchString(trimmed) {
			return "", Fail("invalid_site_qr_image", 400, "内置二维码图片路径无效")
		}
		return trimmed, nil
	}
	if strings.HasPrefix(trimmed, "data:") {
		return normalizeSiteQRDataURL(trimmed)
	}
	if len(trimmed) > MaxSiteURLBytes {
		return "", Fail("invalid_site_qr_image", 400, "二维码图片链接不能超过 512 字节")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", Fail("invalid_site_qr_image", 400, "二维码图片仅支持上传 PNG/JPG/WebP 图片或填写 HTTPS 图片地址")
	}
	return trimmed, nil
}

func normalizeSiteQRDataURL(trimmed string) (string, error) {
	const base64Marker = ";base64,"
	comma := strings.Index(trimmed, base64Marker)
	if comma < 0 {
		return "", Fail("invalid_site_qr_image", 400, "二维码图片仅支持 PNG、JPG 或 WebP 格式")
	}
	mime := strings.ToLower(strings.TrimPrefix(trimmed[:comma], "data:"))
	if mime == "image/jpg" {
		mime = "image/jpeg"
	}
	if mime != "image/png" && mime != "image/jpeg" && mime != "image/webp" {
		return "", Fail("invalid_site_qr_image", 400, "二维码图片仅支持 PNG、JPG 或 WebP 格式")
	}
	encoded := strings.TrimSpace(trimmed[comma+len(base64Marker):])
	if encoded == "" || base64.StdEncoding.DecodedLen(len(encoded)) > MaxSiteQRImageDecodedBytes+3 {
		return "", Fail("site_qr_image_too_large", 400, "二维码图片不能超过 1 MB")
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(decoded) == 0 {
		return "", Fail("invalid_site_qr_image", 400, "二维码图片编码无效")
	}
	if len(decoded) > MaxSiteQRImageDecodedBytes {
		return "", Fail("site_qr_image_too_large", 400, "二维码图片不能超过 1 MB")
	}
	if !matchesSiteQRImageMagic(mime, decoded) {
		return "", Fail("invalid_site_qr_image", 400, "二维码图片内容与声明的图片格式不匹配")
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(decoded), nil
}

func matchesSiteQRImageMagic(mime string, data []byte) bool {
	switch mime {
	case "image/png":
		return len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	case "image/jpeg":
		return len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff
	case "image/webp":
		return len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP"))
	default:
		return false
	}
}

func NormalizeSiteURL(raw string) (string, error) {
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", Fail("invalid_site_company_website", 400, "公司网站链接格式无效")
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > MaxSiteURLBytes {
		return "", Fail("invalid_site_company_website", 400, "公司网站链接长度不能超过 512 字节")
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return "", Fail("invalid_site_company_website", 400, "公司网站必须是有效的 http:// 或 https:// 地址")
	}
	return trimmed, nil
}

func validSiteEmail(raw string) bool {
	if raw == "" || len(raw) > 254 || strings.ContainsAny(raw, " \t\r\n") {
		return false
	}
	parts := strings.Split(raw, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	domain := parts[1]
	return strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}
