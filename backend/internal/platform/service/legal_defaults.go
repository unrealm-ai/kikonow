package service

import (
	_ "embed"
	"strings"
)

const (
	DefaultTermsTitleZH   = "用户协议"
	DefaultTermsTitleEN   = "Terms of Service"
	DefaultPrivacyTitleZH = "隐私协议"
	DefaultPrivacyTitleEN = "Privacy Policy"
)

//go:embed legal_defaults/terms.zh-CN.md
var defaultTermsContentZH string

//go:embed legal_defaults/terms.en-US.md
var defaultTermsContentEN string

//go:embed legal_defaults/privacy.zh-CN.md
var defaultPrivacyContentZH string

//go:embed legal_defaults/privacy.en-US.md
var defaultPrivacyContentEN string

// DefaultLegalDocuments returns fresh copies of the built-in User Agreement
// and Privacy Policy templates in both Simplified Chinese and English.
func DefaultLegalDocuments() []LegalDocument {
	return []LegalDocument{
		{
			Slug:           LegalSlugTerms,
			Builtin:        true,
			Enabled:        true,
			RequireConsent: true,
			ShowInFooter:   true,
			TitleZH:        DefaultTermsTitleZH,
			TitleEN:        DefaultTermsTitleEN,
			ContentZH:      strings.TrimSpace(defaultTermsContentZH),
			ContentEN:      strings.TrimSpace(defaultTermsContentEN),
		},
		{
			Slug:           LegalSlugPrivacy,
			Builtin:        true,
			Enabled:        true,
			RequireConsent: true,
			ShowInFooter:   true,
			TitleZH:        DefaultPrivacyTitleZH,
			TitleEN:        DefaultPrivacyTitleEN,
			ContentZH:      strings.TrimSpace(defaultPrivacyContentZH),
			ContentEN:      strings.TrimSpace(defaultPrivacyContentEN),
		},
	}
}
