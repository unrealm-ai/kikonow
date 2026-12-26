package service

import (
	"errors"
	"strings"
	"testing"
)

func TestDefaultLegalSettingsAndInterpolation(t *testing.T) {
	def := DefaultLegalSettings()
	if def.Version != 0 || def.Source != "default" {
		t.Fatalf("unexpected default meta: version=%d source=%q", def.Version, def.Source)
	}
	if def.Enabled {
		t.Fatalf("legal settings must be disabled by default")
	}
	if !def.RequireConsentOnRegister {
		t.Fatalf("require_consent_on_register should default to true")
	}
	if len(def.Documents) != 2 || def.Documents[0].Slug != LegalSlugTerms || def.Documents[1].Slug != LegalSlugPrivacy {
		t.Fatalf("unexpected default documents: %+v", def.Documents)
	}
	for _, doc := range def.Documents {
		if !doc.Builtin || !doc.Enabled || !doc.RequireConsent || !doc.ShowInFooter {
			t.Fatalf("unexpected flags on built-in doc %q: %+v", doc.Slug, doc)
		}
		if strings.TrimSpace(doc.TitleZH) == "" || strings.TrimSpace(doc.TitleEN) == "" {
			t.Fatalf("built-in doc %q missing bilingual titles", doc.Slug)
		}
		if strings.TrimSpace(doc.ContentZH) == "" || strings.TrimSpace(doc.ContentEN) == "" {
			t.Fatalf("built-in doc %q missing bilingual default content", doc.Slug)
		}
	}

	// Default config should validate cleanly both disabled and when toggled on.
	if _, err := NormalizeLegalConfig(def.LegalConfig); err != nil {
		t.Fatalf("disabled default config failed validation: %v", err)
	}
	enabledCfg := def.LegalConfig
	enabledCfg.Enabled = true
	if _, err := NormalizeLegalConfig(enabledCfg); err != nil {
		t.Fatalf("enabled default config failed validation: %v", err)
	}

	// Default site interpolation substitutes company name, email, and website in both languages.
	site := DefaultSiteSettings().SiteConfig
	zhRendered := InterpolateLegalContent(def.Documents[0].ContentZH, site, false)
	if !strings.Contains(zhRendered, DefaultSiteCompanyName) || !strings.Contains(zhRendered, DefaultSiteContactEmail) || strings.Contains(zhRendered, "{{company_name}}") {
		t.Fatalf("zh interpolation incomplete")
	}
	enRendered := InterpolateLegalContent(def.Documents[1].ContentEN, site, true)
	if !strings.Contains(enRendered, DefaultCompanyNameEN) || !strings.Contains(enRendered, DefaultSiteContactEmail) || strings.Contains(enRendered, "{{company_name}}") {
		t.Fatalf("en interpolation incomplete")
	}

	// Custom site info overrides defaults, and empty site info falls back gracefully.
	customSite := SiteConfig{
		CompanyName:    "Acme Robotics Ltd.",
		ContactEmails:  []string{"legal@acme.example"},
		CompanyWebsite: "https://acme.example",
	}
	customRendered := InterpolateLegalContent("By {{company_name}} ({{contact_email}}, {{company_website}})", customSite, true)
	if customRendered != "By Acme Robotics Ltd. (legal@acme.example, https://acme.example)" {
		t.Fatalf("unexpected custom interpolation: %q", customRendered)
	}
	emptyZH := InterpolateLegalContent("{{company_name}}|{{contact_email}}|{{company_website}}", SiteConfig{}, false)
	if strings.Contains(emptyZH, "{{") || !strings.Contains(emptyZH, fallbackCompanyNameZH) {
		t.Fatalf("unexpected empty zh interpolation: %q", emptyZH)
	}
}

func TestNormalizeLegalConfigValidation(t *testing.T) {
	baseDocs := func() []LegalDocument {
		return DefaultLegalDocuments()
	}

	t.Run("accepts built-in docs plus custom policy with single language content", func(t *testing.T) {
		docs := append(baseDocs(), LegalDocument{
			Slug:           "Cookie-Policy",
			Builtin:        true, // must be forced false by server
			Enabled:        true,
			RequireConsent: false,
			ShowInFooter:   true,
			TitleZH:        " Cookie 政策 ",
			TitleEN:        " Cookie Policy ",
			ContentZH:      "# Cookie 政策\r\n我们仅使用必要 Cookie。",
			ContentEN:      "",
		})
		got, err := NormalizeLegalConfig(LegalConfig{
			Enabled:                  true,
			RequireConsentOnRegister: true,
			Documents:                docs,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got.Documents) != 3 {
			t.Fatalf("got %d docs, want 3", len(got.Documents))
		}
		custom := got.Documents[2]
		if custom.Slug != "cookie-policy" || custom.Builtin {
			t.Fatalf("unexpected custom doc normalization: %+v", custom)
		}
		if strings.Contains(custom.ContentZH, "\r") {
			t.Fatalf("expected CRLF normalized to LF")
		}
		summary := BuildPublicLegalSummary(got)
		if !summary.Enabled || !summary.RequireConsentOnRegister || len(summary.Documents) != 3 {
			t.Fatalf("unexpected summary: %+v", summary)
		}
	})

	t.Run("rejects invalid configurations with stable error codes", func(t *testing.T) {
		assertCode := func(name string, cfg LegalConfig, want string) {
			t.Helper()
			_, err := NormalizeLegalConfig(cfg)
			var svcErr *Error
			if !errors.As(err, &svcErr) || svcErr.Code != want {
				t.Fatalf("%s: got err=%v, want code %q", name, err, want)
			}
		}

		// Missing privacy built-in
		assertCode("missing privacy", LegalConfig{
			Enabled:   false,
			Documents: baseDocs()[:1],
		}, "missing_builtin_legal_documents")

		// Duplicate slug
		dupDocs := append(baseDocs(), LegalDocument{
			Slug:      "terms",
			TitleZH:   "重复",
			ContentZH: "text",
		})
		assertCode("duplicate slug", LegalConfig{Documents: dupDocs}, "duplicate_legal_slug")

		// Invalid slug
		badSlug := append(baseDocs(), LegalDocument{
			Slug:      "bad/slug",
			TitleZH:   "非法",
			ContentZH: "text",
		})
		assertCode("invalid slug", LegalConfig{Documents: badSlug}, "invalid_legal_slug")

		// Enabled master switch with zero enabled docs
		allOff := baseDocs()
		allOff[0].Enabled = false
		allOff[1].Enabled = false
		assertCode("no enabled doc", LegalConfig{Enabled: true, Documents: allOff}, "legal_settings_no_enabled_document")

		// Enabled doc with empty content
		emptyEnabled := baseDocs()
		emptyEnabled[0].ContentZH = "   "
		emptyEnabled[0].ContentEN = ""
		assertCode("empty enabled content", LegalConfig{Enabled: false, Documents: emptyEnabled}, "legal_document_content_required")

		// Disabled doc with empty content is allowed
		emptyDisabled := baseDocs()
		emptyDisabled[0].Enabled = false
		emptyDisabled[0].ContentZH = ""
		emptyDisabled[0].ContentEN = ""
		if _, err := NormalizeLegalConfig(LegalConfig{Enabled: true, Documents: emptyDisabled}); err != nil {
			t.Fatalf("disabled empty doc should be allowed: %v", err)
		}

		// Missing both titles
		noTitle := baseDocs()
		noTitle[0].TitleZH = ""
		noTitle[0].TitleEN = "  "
		assertCode("missing title", LegalConfig{Documents: noTitle}, "invalid_legal_title")

		// Null byte in content
		nullDoc := baseDocs()
		nullDoc[0].ContentZH = "hello\x00world"
		assertCode("null byte", LegalConfig{Documents: nullDoc}, "invalid_legal_content")

		// Oversized content (> 200 KiB)
		bigDoc := baseDocs()
		bigDoc[0].ContentZH = strings.Repeat("a", MaxLegalContentBytes+1)
		assertCode("oversized content", LegalConfig{Documents: bigDoc}, "legal_content_too_large")

		// Too many documents (> 12)
		many := baseDocs()
		for i := 0; i < 11; i++ {
			many = append(many, LegalDocument{
				Slug:      "doc-" + string(rune('a'+i)),
				TitleZH:   "扩展协议",
				ContentZH: "正文",
			})
		}
		assertCode("too many docs", LegalConfig{Documents: many}, "too_many_legal_documents")
	})
}
