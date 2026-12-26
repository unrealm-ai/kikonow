package service

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	LegalSlugTerms         = "terms"
	LegalSlugPrivacy       = "privacy"
	MaxLegalDocuments      = 12
	MaxLegalSlugLength     = 64
	MaxLegalTitleRunes     = 120
	MaxLegalContentBytes   = 200 << 10
	DefaultCompanyNameEN   = "Hangzhou Unrealm Co., Ltd."
	fallbackCompanyNameZH  = "本平台运营方"
	fallbackCompanyNameEN  = "the Platform Operator"
	fallbackContactEmailZH = "平台站点配置中公布的联系方式"
	fallbackContactEmailEN = "the contact details published on this site"
	fallbackWebsiteZH      = "本平台官方网站"
	fallbackWebsiteEN      = "the Platform official website"
)

var legalSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

type LegalDocument struct {
	Slug           string `json:"slug"`
	Builtin        bool   `json:"builtin"`
	Enabled        bool   `json:"enabled"`
	RequireConsent bool   `json:"require_consent"`
	ShowInFooter   bool   `json:"show_in_footer"`
	TitleZH        string `json:"title_zh"`
	TitleEN        string `json:"title_en"`
	ContentZH      string `json:"content_zh"`
	ContentEN      string `json:"content_en"`
}

type LegalConfig struct {
	Enabled                  bool            `json:"enabled"`
	RequireConsentOnRegister bool            `json:"require_consent_on_register"`
	Documents                []LegalDocument `json:"documents"`
}

type LegalSettings struct {
	Version          int64           `json:"version"`
	Source           string          `json:"source"`
	UpdatedAt        *time.Time      `json:"updated_at,omitempty"`
	DefaultDocuments []LegalDocument `json:"default_documents"`
	LegalConfig
}

type LegalSettingsPatch struct {
	ExpectedVersion          *int64           `json:"expected_version"`
	Enabled                  *bool            `json:"enabled"`
	RequireConsentOnRegister *bool            `json:"require_consent_on_register"`
	Documents                *[]LegalDocument `json:"documents"`
}

type PublicLegalDocumentSummary struct {
	Slug           string `json:"slug"`
	Builtin        bool   `json:"builtin"`
	RequireConsent bool   `json:"require_consent"`
	ShowInFooter   bool   `json:"show_in_footer"`
	TitleZH        string `json:"title_zh"`
	TitleEN        string `json:"title_en"`
}

type PublicLegalSummary struct {
	Enabled                  bool                         `json:"enabled"`
	RequireConsentOnRegister bool                         `json:"require_consent_on_register"`
	Documents                []PublicLegalDocumentSummary `json:"documents"`
}

type PublicLegalDocument struct {
	Slug           string                       `json:"slug"`
	Builtin        bool                         `json:"builtin"`
	RequireConsent bool                         `json:"require_consent"`
	ShowInFooter   bool                         `json:"show_in_footer"`
	TitleZH        string                       `json:"title_zh"`
	TitleEN        string                       `json:"title_en"`
	ContentZH      string                       `json:"content_zh"`
	ContentEN      string                       `json:"content_en"`
	Version        int64                        `json:"version"`
	UpdatedAt      *time.Time                   `json:"updated_at,omitempty"`
	Documents      []PublicLegalDocumentSummary `json:"documents"`
}

type LegalConsentPolicy struct {
	Required bool
}

type LegalSettingsRepository interface {
	ReadAdmin(context.Context, string) (LegalSettings, bool, error)
	SaveAdmin(context.Context, string, int64, LegalConfig) (LegalSettings, error)
	ReadPublic(context.Context) (LegalSettings, bool, error)
}

type LegalSiteReader interface {
	GetPublic(context.Context) (SiteConfig, error)
}

type LegalSettingsService struct {
	Store LegalSettingsRepository
	Site  LegalSiteReader
}

type registrationAgreementsKey struct{}

func WithRegistrationAgreementsAccepted(ctx context.Context, accepted bool) context.Context {
	return context.WithValue(ctx, registrationAgreementsKey{}, accepted)
}

func RegistrationAgreementsAcceptedFrom(ctx context.Context) bool {
	accepted, _ := ctx.Value(registrationAgreementsKey{}).(bool)
	return accepted
}

func IsValidLegalSlug(slug string) bool {
	return len(slug) > 0 && len(slug) <= MaxLegalSlugLength && legalSlugPattern.MatchString(slug)
}

func IsBuiltinLegalSlug(slug string) bool {
	return slug == LegalSlugTerms || slug == LegalSlugPrivacy
}

func EmptyPublicLegalSummary() PublicLegalSummary {
	return PublicLegalSummary{
		Enabled:                  false,
		RequireConsentOnRegister: false,
		Documents:                []PublicLegalDocumentSummary{},
	}
}

// DefaultLegalSettings returns the built-in default legal configuration
// (disabled by default until explicitly enabled by a platform administrator)
// pre-populated with default User Agreement and Privacy Policy templates.
func DefaultLegalSettings() LegalSettings {
	return LegalSettings{
		Version:          0,
		Source:           "default",
		DefaultDocuments: DefaultLegalDocuments(),
		LegalConfig: LegalConfig{
			Enabled:                  false,
			RequireConsentOnRegister: true,
			Documents:                DefaultLegalDocuments(),
		},
	}
}

func (s *LegalSettingsService) Get(ctx context.Context, actor string) (LegalSettings, error) {
	stored, found, err := s.Store.ReadAdmin(ctx, actor)
	if err != nil {
		return LegalSettings{}, err
	}
	if !found {
		return DefaultLegalSettings(), nil
	}
	return normalizeStoredLegalSettings(stored), nil
}

func (s *LegalSettingsService) Save(ctx context.Context, actor string, patch LegalSettingsPatch) (LegalSettings, error) {
	if patch.ExpectedVersion == nil || *patch.ExpectedVersion < 0 ||
		patch.Enabled == nil ||
		patch.RequireConsentOnRegister == nil ||
		patch.Documents == nil {
		return LegalSettings{}, Fail("invalid_request", 400, "请提供当前版本、开关状态和完整的协议文档列表")
	}
	normalized, err := NormalizeLegalConfig(LegalConfig{
		Enabled:                  *patch.Enabled,
		RequireConsentOnRegister: *patch.RequireConsentOnRegister,
		Documents:                *patch.Documents,
	})
	if err != nil {
		return LegalSettings{}, err
	}
	saved, err := s.Store.SaveAdmin(ctx, actor, *patch.ExpectedVersion, normalized)
	if err != nil {
		return LegalSettings{}, err
	}
	return normalizeStoredLegalSettings(saved), nil
}

func (s *LegalSettingsService) GetPublicSummary(ctx context.Context) (PublicLegalSummary, error) {
	stored, found, err := s.Store.ReadPublic(ctx)
	if err != nil {
		return EmptyPublicLegalSummary(), err
	}
	if !found {
		return EmptyPublicLegalSummary(), nil
	}
	return BuildPublicLegalSummary(normalizeStoredLegalSettings(stored).LegalConfig), nil
}

func (s *LegalSettingsService) ConsentPolicy(ctx context.Context) (LegalConsentPolicy, error) {
	summary, err := s.GetPublicSummary(ctx)
	if err != nil {
		return LegalConsentPolicy{}, err
	}
	if !summary.Enabled || !summary.RequireConsentOnRegister {
		return LegalConsentPolicy{Required: false}, nil
	}
	for _, doc := range summary.Documents {
		if doc.RequireConsent {
			return LegalConsentPolicy{Required: true}, nil
		}
	}
	return LegalConsentPolicy{Required: false}, nil
}

func (s *LegalSettingsService) GetPublicDocument(ctx context.Context, rawSlug string) (PublicLegalDocument, error) {
	slug := strings.ToLower(strings.TrimSpace(rawSlug))
	if !IsValidLegalSlug(slug) {
		return PublicLegalDocument{}, Fail("legal_document_not_found", 404, "协议文档不存在或未启用")
	}
	stored, found, err := s.Store.ReadPublic(ctx)
	if err != nil {
		return PublicLegalDocument{}, err
	}
	if !found {
		return PublicLegalDocument{}, Fail("legal_document_not_found", 404, "协议文档不存在或未启用")
	}
	settings := normalizeStoredLegalSettings(stored)
	if !settings.Enabled {
		return PublicLegalDocument{}, Fail("legal_document_not_found", 404, "协议文档不存在或未启用")
	}
	var target *LegalDocument
	for i := range settings.Documents {
		doc := &settings.Documents[i]
		if doc.Slug == slug && doc.Enabled {
			target = doc
			break
		}
	}
	if target == nil {
		return PublicLegalDocument{}, Fail("legal_document_not_found", 404, "协议文档不存在或未启用")
	}
	siteCfg := DefaultSiteSettings().SiteConfig
	if s.Site != nil {
		if resolved, siteErr := s.Site.GetPublic(ctx); siteErr == nil {
			siteCfg = resolved
		}
	}
	summary := BuildPublicLegalSummary(settings.LegalConfig)
	return PublicLegalDocument{
		Slug:           target.Slug,
		Builtin:        target.Builtin,
		RequireConsent: target.RequireConsent,
		ShowInFooter:   target.ShowInFooter,
		TitleZH:        target.TitleZH,
		TitleEN:        target.TitleEN,
		ContentZH:      InterpolateLegalContent(target.ContentZH, siteCfg, false),
		ContentEN:      InterpolateLegalContent(target.ContentEN, siteCfg, true),
		Version:        settings.Version,
		UpdatedAt:      settings.UpdatedAt,
		Documents:      summary.Documents,
	}, nil
}

func BuildPublicLegalSummary(cfg LegalConfig) PublicLegalSummary {
	if !cfg.Enabled {
		return EmptyPublicLegalSummary()
	}
	docs := make([]PublicLegalDocumentSummary, 0, len(cfg.Documents))
	hasConsentDoc := false
	for _, doc := range cfg.Documents {
		if !doc.Enabled {
			continue
		}
		if doc.RequireConsent {
			hasConsentDoc = true
		}
		docs = append(docs, PublicLegalDocumentSummary{
			Slug:           doc.Slug,
			Builtin:        IsBuiltinLegalSlug(doc.Slug),
			RequireConsent: doc.RequireConsent,
			ShowInFooter:   doc.ShowInFooter,
			TitleZH:        doc.TitleZH,
			TitleEN:        doc.TitleEN,
		})
	}
	if len(docs) == 0 {
		return EmptyPublicLegalSummary()
	}
	return PublicLegalSummary{
		Enabled:                  true,
		RequireConsentOnRegister: cfg.RequireConsentOnRegister && hasConsentDoc,
		Documents:                docs,
	}
}

func InterpolateLegalContent(content string, site SiteConfig, english bool) string {
	if content == "" || !strings.Contains(content, "{{") {
		return content
	}
	company := strings.TrimSpace(site.CompanyName)
	if english {
		switch company {
		case "":
			company = fallbackCompanyNameEN
		case DefaultSiteCompanyName:
			company = DefaultCompanyNameEN
		}
	} else if company == "" {
		company = fallbackCompanyNameZH
	}
	contact := ""
	if len(site.ContactEmails) > 0 {
		contact = strings.TrimSpace(site.ContactEmails[0])
	}
	if contact == "" {
		contact = strings.TrimSpace(site.ContactPhone)
	}
	if contact == "" {
		if english {
			contact = fallbackContactEmailEN
		} else {
			contact = fallbackContactEmailZH
		}
	}
	website := strings.TrimSpace(site.CompanyWebsite)
	if website == "" {
		if english {
			website = fallbackWebsiteEN
		} else {
			website = fallbackWebsiteZH
		}
	}
	replacer := strings.NewReplacer(
		"{{company_name}}", company,
		"{{contact_email}}", contact,
		"{{company_website}}", website,
	)
	return replacer.Replace(content)
}

func normalizeStoredLegalSettings(v LegalSettings) LegalSettings {
	v.Source = "database"
	v.DefaultDocuments = DefaultLegalDocuments()
	if v.Documents == nil {
		v.Documents = []LegalDocument{}
	}
	for i := range v.Documents {
		v.Documents[i].Builtin = IsBuiltinLegalSlug(v.Documents[i].Slug)
	}
	return v
}

func NormalizeLegalConfig(raw LegalConfig) (LegalConfig, error) {
	if len(raw.Documents) > MaxLegalDocuments {
		return LegalConfig{}, Fail("too_many_legal_documents", 400, "最多配置 12 篇协议文档")
	}
	seen := make(map[string]struct{}, len(raw.Documents))
	out := make([]LegalDocument, 0, len(raw.Documents))
	hasTerms := false
	hasPrivacy := false
	enabledCount := 0
	for _, item := range raw.Documents {
		doc, err := normalizeLegalDocument(item)
		if err != nil {
			return LegalConfig{}, err
		}
		if _, exists := seen[doc.Slug]; exists {
			return LegalConfig{}, Fail("duplicate_legal_slug", 400, "协议标识（slug）不能重复")
		}
		seen[doc.Slug] = struct{}{}
		if doc.Slug == LegalSlugTerms {
			hasTerms = true
		}
		if doc.Slug == LegalSlugPrivacy {
			hasPrivacy = true
		}
		if doc.Enabled {
			enabledCount++
		}
		out = append(out, doc)
	}
	if !hasTerms || !hasPrivacy {
		return LegalConfig{}, Fail("missing_builtin_legal_documents", 400, "必须保留内置的用户协议（terms）与隐私协议（privacy）条目")
	}
	if raw.Enabled && enabledCount == 0 {
		return LegalConfig{}, Fail("legal_settings_no_enabled_document", 400, "开启协议展示前请至少启用一篇协议文档")
	}
	return LegalConfig{
		Enabled:                  raw.Enabled,
		RequireConsentOnRegister: raw.RequireConsentOnRegister,
		Documents:                out,
	}, nil
}

func normalizeLegalDocument(raw LegalDocument) (LegalDocument, error) {
	slug := strings.ToLower(strings.TrimSpace(raw.Slug))
	if !IsValidLegalSlug(slug) {
		return LegalDocument{}, Fail("invalid_legal_slug", 400, "协议标识仅支持小写字母、数字和连字符（-），长度为 1–64 个字符")
	}
	titleZH, err := normalizeSiteText(raw.TitleZH, MaxLegalTitleRunes, "invalid_legal_title", "协议标题格式无效或超过 120 个字符")
	if err != nil {
		return LegalDocument{}, err
	}
	titleEN, err := normalizeSiteText(raw.TitleEN, MaxLegalTitleRunes, "invalid_legal_title", "协议标题格式无效或超过 120 个字符")
	if err != nil {
		return LegalDocument{}, err
	}
	if titleZH == "" && titleEN == "" {
		return LegalDocument{}, Fail("invalid_legal_title", 400, "请至少填写协议的中文或英文标题")
	}
	contentZH, err := normalizeLegalMarkdown(raw.ContentZH)
	if err != nil {
		return LegalDocument{}, err
	}
	contentEN, err := normalizeLegalMarkdown(raw.ContentEN)
	if err != nil {
		return LegalDocument{}, err
	}
	if raw.Enabled && contentZH == "" && contentEN == "" {
		return LegalDocument{}, Fail("legal_document_content_required", 400, "已启用的协议文档必须填写至少一种语言的正文内容")
	}
	return LegalDocument{
		Slug:           slug,
		Builtin:        IsBuiltinLegalSlug(slug),
		Enabled:        raw.Enabled,
		RequireConsent: raw.RequireConsent,
		ShowInFooter:   raw.ShowInFooter,
		TitleZH:        titleZH,
		TitleEN:        titleEN,
		ContentZH:      contentZH,
		ContentEN:      contentEN,
	}, nil
}

func normalizeLegalMarkdown(raw string) (string, error) {
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", Fail("invalid_legal_content", 400, "协议正文必须是有效的 UTF-8 文本且不能包含空字节")
	}
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if len(normalized) > MaxLegalContentBytes {
		return "", Fail("legal_content_too_large", 400, "单篇协议单语正文不能超过 200 KB")
	}
	if strings.TrimSpace(normalized) == "" {
		return "", nil
	}
	return normalized, nil
}
