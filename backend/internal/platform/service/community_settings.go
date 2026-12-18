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
	DefaultCommunityGroupQRPath     = "/brand/community-group-qr.jpg"
	MaxCommunityGroups              = 10
	MaxCommunityContacts            = 10
	MaxCommunityLabelRunes          = 80
	MaxCommunityDescriptionRunes    = 240
	MaxCommunityValueRunes          = 500
	MaxCommunityPhoneRunes          = 64
	MaxCommunityURLBytes            = 512
	MaxCommunityQRImageDecodedBytes = 1 << 20
	MaxCommunityTotalQRDecodedBytes = 4 << 20
)

type CommunityGroup struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	QRImage     string `json:"qr_image"`
	LinkURL     string `json:"link_url"`
}

type CommunityContact struct {
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	Value       string `json:"value"`
	Description string `json:"description"`
	QRImage     string `json:"qr_image"`
}

type CommunitySettings struct {
	Version  int64              `json:"version"`
	Source   string             `json:"source"`
	Enabled  bool               `json:"enabled"`
	Groups   []CommunityGroup   `json:"groups"`
	Contacts []CommunityContact `json:"contacts"`
}

type CommunityPublicView struct {
	Enabled  bool               `json:"enabled"`
	Groups   []CommunityGroup   `json:"groups"`
	Contacts []CommunityContact `json:"contacts"`
}

type CommunitySettingsPatch struct {
	ExpectedVersion *int64              `json:"expected_version"`
	Enabled         *bool               `json:"enabled"`
	Groups          *[]CommunityGroup   `json:"groups"`
	Contacts        *[]CommunityContact `json:"contacts"`
}

type CommunitySettingsRepository interface {
	ReadAdmin(context.Context, string) (CommunitySettings, bool, error)
	SaveAdmin(context.Context, string, int64, bool, []CommunityGroup, []CommunityContact) (CommunitySettings, error)
	ReadPublic(context.Context) (CommunitySettings, bool, error)
}

type CommunitySettingsService struct {
	Store CommunitySettingsRepository
}

// DefaultCommunitySettings returns the built-in default user group and contact
// entries used before a platform administrator saves custom settings.
func DefaultCommunitySettings() CommunitySettings {
	return CommunitySettings{
		Version: 0,
		Source:  "default",
		Enabled: true,
		Groups: []CommunityGroup{
			{
				Name:        "KikoTeam 官方用户群1",
				Description: "用微信或企业微信扫码加入",
				QRImage:     DefaultCommunityGroupQRPath,
				LinkURL:     "",
			},
		},
		Contacts: []CommunityContact{
			{
				Kind:        "link",
				Label:       "GitHub Issues",
				Value:       "https://github.com/unrealm-ai/kikoteam/issues",
				Description: "提交问题反馈、缺陷报告与功能建议",
				QRImage:     "",
			},
		},
	}
}

func (s *CommunitySettingsService) Get(ctx context.Context, actor string) (CommunitySettings, error) {
	stored, found, err := s.Store.ReadAdmin(ctx, actor)
	if err != nil {
		return CommunitySettings{}, err
	}
	if !found {
		return DefaultCommunitySettings(), nil
	}
	return normalizeStoredCommunitySettings(stored), nil
}

func (s *CommunitySettingsService) GetPublic(ctx context.Context) (CommunityPublicView, error) {
	stored, found, err := s.Store.ReadPublic(ctx)
	if err != nil {
		return CommunityPublicView{}, err
	}
	effective := DefaultCommunitySettings()
	if found {
		effective = normalizeStoredCommunitySettings(stored)
	}
	if !effective.Enabled || (len(effective.Groups) == 0 && len(effective.Contacts) == 0) {
		return CommunityPublicView{
			Enabled:  false,
			Groups:   []CommunityGroup{},
			Contacts: []CommunityContact{},
		}, nil
	}
	return CommunityPublicView{
		Enabled:  true,
		Groups:   effective.Groups,
		Contacts: effective.Contacts,
	}, nil
}

func (s *CommunitySettingsService) Save(ctx context.Context, actor string, patch CommunitySettingsPatch) (CommunitySettings, error) {
	if patch.ExpectedVersion == nil || *patch.ExpectedVersion < 0 || patch.Enabled == nil || patch.Groups == nil || patch.Contacts == nil {
		return CommunitySettings{}, Fail("invalid_request", 400, "请提供当前版本、启用状态、用户群与联系方式列表")
	}
	groups, contacts, err := NormalizeCommunityContent(*patch.Groups, *patch.Contacts)
	if err != nil {
		return CommunitySettings{}, err
	}
	if *patch.Enabled && len(groups) == 0 && len(contacts) == 0 {
		return CommunitySettings{}, Fail("community_settings_incomplete", 400, "启用展示前请至少配置一个用户群或联系方式")
	}
	saved, err := s.Store.SaveAdmin(ctx, actor, *patch.ExpectedVersion, *patch.Enabled, groups, contacts)
	if err != nil {
		return CommunitySettings{}, err
	}
	return normalizeStoredCommunitySettings(saved), nil
}

func normalizeStoredCommunitySettings(v CommunitySettings) CommunitySettings {
	v.Source = "database"
	if v.Groups == nil {
		v.Groups = []CommunityGroup{}
	}
	if v.Contacts == nil {
		v.Contacts = []CommunityContact{}
	}
	return v
}

func NormalizeCommunityContent(rawGroups []CommunityGroup, rawContacts []CommunityContact) ([]CommunityGroup, []CommunityContact, error) {
	if len(rawGroups) > MaxCommunityGroups {
		return nil, nil, Fail("too_many_community_groups", 400, "最多配置 10 个用户群")
	}
	if len(rawContacts) > MaxCommunityContacts {
		return nil, nil, Fail("too_many_community_contacts", 400, "最多配置 10 个联系方式")
	}
	totalQRBytes := 0
	groups := make([]CommunityGroup, 0, len(rawGroups))
	for _, item := range rawGroups {
		normalized, qrBytes, err := normalizeCommunityGroup(item)
		if err != nil {
			return nil, nil, err
		}
		totalQRBytes += qrBytes
		if totalQRBytes > MaxCommunityTotalQRDecodedBytes {
			return nil, nil, Fail("community_qr_total_too_large", 400, "二维码图片总大小不能超过 4 MB")
		}
		groups = append(groups, normalized)
	}
	contacts := make([]CommunityContact, 0, len(rawContacts))
	for _, item := range rawContacts {
		normalized, qrBytes, err := normalizeCommunityContact(item)
		if err != nil {
			return nil, nil, err
		}
		totalQRBytes += qrBytes
		if totalQRBytes > MaxCommunityTotalQRDecodedBytes {
			return nil, nil, Fail("community_qr_total_too_large", 400, "二维码图片总大小不能超过 4 MB")
		}
		contacts = append(contacts, normalized)
	}
	return groups, contacts, nil
}

func normalizeCommunityGroup(item CommunityGroup) (CommunityGroup, int, error) {
	name, err := normalizeCommunityText(item.Name, MaxCommunityLabelRunes, "invalid_community_group", "用户群名称格式无效或过长")
	if err != nil {
		return CommunityGroup{}, 0, err
	}
	if name == "" {
		return CommunityGroup{}, 0, Fail("invalid_community_group", 400, "请填写用户群名称")
	}
	desc, err := normalizeCommunityText(item.Description, MaxCommunityDescriptionRunes, "invalid_community_group", "用户群说明格式无效或过长")
	if err != nil {
		return CommunityGroup{}, 0, err
	}
	qr, qrBytes, err := NormalizeCommunityQRImage(item.QRImage)
	if err != nil {
		return CommunityGroup{}, 0, err
	}
	link, err := NormalizeCommunityLinkURL(item.LinkURL)
	if err != nil {
		return CommunityGroup{}, 0, err
	}
	if qr == "" && link == "" {
		return CommunityGroup{}, 0, Fail("community_group_target_required", 400, "每个用户群请至少上传二维码图片或填写入群链接")
	}
	return CommunityGroup{
		Name:        name,
		Description: desc,
		QRImage:     qr,
		LinkURL:     link,
	}, qrBytes, nil
}

func normalizeCommunityContact(item CommunityContact) (CommunityContact, int, error) {
	kind := strings.ToLower(strings.TrimSpace(item.Kind))
	switch kind {
	case "wechat", "email", "phone", "link", "other":
	default:
		return CommunityContact{}, 0, Fail("invalid_community_contact_kind", 400, "联系方式类型无效")
	}
	label, err := normalizeCommunityText(item.Label, MaxCommunityLabelRunes, "invalid_community_contact", "联系方式标题格式无效或过长")
	if err != nil {
		return CommunityContact{}, 0, err
	}
	if label == "" {
		return CommunityContact{}, 0, Fail("invalid_community_contact", 400, "请填写联系方式标题")
	}
	value, err := normalizeCommunityText(item.Value, MaxCommunityValueRunes, "invalid_community_contact", "联系方式内容格式无效或过长")
	if err != nil {
		return CommunityContact{}, 0, err
	}
	desc, err := normalizeCommunityText(item.Description, MaxCommunityDescriptionRunes, "invalid_community_contact", "联系方式说明格式无效或过长")
	if err != nil {
		return CommunityContact{}, 0, err
	}
	qr, qrBytes, err := NormalizeCommunityQRImage(item.QRImage)
	if err != nil {
		return CommunityContact{}, 0, err
	}
	normalizedValue, err := validateCommunityContactByKind(kind, value, qr)
	if err != nil {
		return CommunityContact{}, 0, err
	}
	return CommunityContact{
		Kind:        kind,
		Label:       label,
		Value:       normalizedValue,
		Description: desc,
		QRImage:     qr,
	}, qrBytes, nil
}

func validateCommunityContactByKind(kind, value, qr string) (string, error) {
	switch kind {
	case "email":
		if !validCommunityEmail(value) {
			return "", Fail("invalid_community_email", 400, "请填写有效的联系邮箱地址")
		}
		return value, nil
	case "phone":
		if value == "" || utf8.RuneCountInString(value) > MaxCommunityPhoneRunes {
			return "", Fail("invalid_community_contact", 400, "请填写有效的联系电话")
		}
		return value, nil
	case "link":
		if value == "" {
			return "", Fail("invalid_community_url", 400, "请填写有效的外部链接地址")
		}
		link, err := NormalizeCommunityLinkURL(value)
		if err != nil {
			return "", err
		}
		return link, nil
	default:
		if value == "" && qr == "" {
			return "", Fail("community_contact_value_required", 400, "每个联系方式请至少填写联系内容或上传二维码图片")
		}
		return value, nil
	}
}

func normalizeCommunityText(raw string, maxRunes int, code, msg string) (string, error) {
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", Fail(code, 400, msg)
	}
	trimmed := strings.TrimSpace(raw)
	if utf8.RuneCountInString(trimmed) > maxRunes {
		return "", Fail(code, 400, msg)
	}
	return trimmed, nil
}

var communityStaticBrandPath = regexp.MustCompile(`^/brand/[a-zA-Z0-9._/-]+\.(?:png|jpe?g|webp)$`)

// NormalizeCommunityQRImage validates a QR code image reference. It accepts:
//   - empty string (no QR image)
//   - a built-in /brand/*.{png,jpg,jpeg,webp} path without traversal segments
//   - an HTTPS image URL up to 512 bytes
//   - a base64 PNG/JPEG/WebP data URL whose decoded magic bytes match its MIME
//     type and stay within 1 MiB.
func NormalizeCommunityQRImage(raw string) (string, int, error) {
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", 0, Fail("invalid_community_qr_image", 400, "二维码图片格式无效")
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", 0, nil
	}
	if strings.HasPrefix(trimmed, "/brand/") {
		cleaned := path.Clean(trimmed)
		if cleaned != trimmed || strings.Contains(trimmed, "..") || !communityStaticBrandPath.MatchString(trimmed) {
			return "", 0, Fail("invalid_community_qr_image", 400, "内置二维码图片路径无效")
		}
		return trimmed, 0, nil
	}
	if strings.HasPrefix(trimmed, "data:") {
		return normalizeCommunityQRDataURL(trimmed)
	}
	if len(trimmed) > MaxCommunityURLBytes {
		return "", 0, Fail("invalid_community_qr_image", 400, "二维码图片链接不能超过 512 字节")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", 0, Fail("invalid_community_qr_image", 400, "二维码图片仅支持上传 PNG/JPG/WebP 图片或填写 HTTPS 图片地址")
	}
	return trimmed, 0, nil
}

func normalizeCommunityQRDataURL(trimmed string) (string, int, error) {
	const base64Marker = ";base64,"
	comma := strings.Index(trimmed, base64Marker)
	if comma < 0 {
		return "", 0, Fail("invalid_community_qr_image", 400, "二维码图片仅支持 PNG、JPG 或 WebP 格式")
	}
	mime := strings.ToLower(strings.TrimPrefix(trimmed[:comma], "data:"))
	if mime == "image/jpg" {
		mime = "image/jpeg"
	}
	if mime != "image/png" && mime != "image/jpeg" && mime != "image/webp" {
		return "", 0, Fail("invalid_community_qr_image", 400, "二维码图片仅支持 PNG、JPG 或 WebP 格式")
	}
	encoded := strings.TrimSpace(trimmed[comma+len(base64Marker):])
	if encoded == "" || base64.StdEncoding.DecodedLen(len(encoded)) > MaxCommunityQRImageDecodedBytes+3 {
		return "", 0, Fail("community_qr_image_too_large", 400, "单张二维码图片不能超过 1 MB")
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(decoded) == 0 {
		return "", 0, Fail("invalid_community_qr_image", 400, "二维码图片编码无效")
	}
	if len(decoded) > MaxCommunityQRImageDecodedBytes {
		return "", 0, Fail("community_qr_image_too_large", 400, "单张二维码图片不能超过 1 MB")
	}
	if !matchesQRImageMagic(mime, decoded) {
		return "", 0, Fail("invalid_community_qr_image", 400, "二维码图片内容与声明的图片格式不匹配")
	}
	canonical := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(decoded)
	return canonical, len(decoded), nil
}

func matchesQRImageMagic(mime string, data []byte) bool {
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

func NormalizeCommunityLinkURL(raw string) (string, error) {
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", Fail("invalid_community_url", 400, "链接格式无效")
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > MaxCommunityURLBytes {
		return "", Fail("invalid_community_url", 400, "链接长度不能超过 512 字节")
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return "", Fail("invalid_community_url", 400, "链接必须是有效的 http:// 或 https:// 地址")
	}
	return trimmed, nil
}

func validCommunityEmail(raw string) bool {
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
