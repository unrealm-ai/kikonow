package service

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func sampleSitePNGDataURL() string {
	raw := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, make([]byte, 24)...)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
}

func sampleSiteJPEGDataURL() string {
	raw := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}
	return "data:image/jpg;base64," + base64.StdEncoding.EncodeToString(raw)
}

func sampleSiteWebPDataURL() string {
	raw := []byte{'R', 'I', 'F', 'F', 0x10, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P', 'V', 'P', '8', ' '}
	return "data:image/webp;base64," + base64.StdEncoding.EncodeToString(raw)
}

func TestNormalizeSiteQRImage(t *testing.T) {
	t.Run("accepts empty, built-in brand path, https url, and valid raster data urls", func(t *testing.T) {
		cases := []struct {
			input      string
			wantPrefix string
		}{
			{"", ""},
			{DefaultSiteWechatGroupQR, DefaultSiteWechatGroupQR},
			{"https://cdn.kikoteam.com/qr/group-1.png", "https://cdn.kikoteam.com/qr/group-1.png"},
			{sampleSitePNGDataURL(), "data:image/png;base64,"},
			{sampleSiteJPEGDataURL(), "data:image/jpeg;base64,"},
			{sampleSiteWebPDataURL(), "data:image/webp;base64,"},
		}
		for _, tc := range cases {
			got, err := NormalizeSiteQRImage(tc.input)
			if err != nil {
				t.Fatalf("NormalizeSiteQRImage(%q) error = %v", tc.input, err)
			}
			if tc.wantPrefix == "" && got != "" {
				t.Fatalf("got %q, want empty", got)
			}
			if tc.wantPrefix != "" && !strings.HasPrefix(got, tc.wantPrefix) {
				t.Fatalf("got %q, want prefix %q", got, tc.wantPrefix)
			}
		}
	})

	t.Run("rejects svg, mismatched magic bytes, traversal, non-https, and oversized data urls", func(t *testing.T) {
		svg := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte("<svg xmlns='http://www.w3.org/2000/svg'/>"))
		fakePNG := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("<html>not a png</html>"))
		oversizedRaw := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{'a'}, MaxSiteQRImageDecodedBytes)...)
		oversized := "data:image/png;base64," + base64.StdEncoding.EncodeToString(oversizedRaw)
		badCases := []struct {
			input string
			code  string
		}{
			{svg, "invalid_site_qr_image"},
			{fakePNG, "invalid_site_qr_image"},
			{"/brand/../secret.png", "invalid_site_qr_image"},
			{"/brand/qr.svg", "invalid_site_qr_image"},
			{"http://example.com/qr.png", "invalid_site_qr_image"},
			{"javascript:alert(1)", "invalid_site_qr_image"},
			{oversized, "site_qr_image_too_large"},
		}
		for _, tc := range badCases {
			_, err := NormalizeSiteQRImage(tc.input)
			if svcErr, ok := errors.AsType[*Error](err); !ok || svcErr.Code != tc.code {
				t.Fatalf("NormalizeSiteQRImage(%q) err = %v, want code %q", tc.input, err, tc.code)
			}
		}
	})
}

func TestNormalizeSiteConfigValidation(t *testing.T) {
	t.Run("default settings are valid and match expected defaults", func(t *testing.T) {
		def := DefaultSiteSettings()
		got, err := NormalizeSiteConfig(def.SiteConfig)
		if err != nil {
			t.Fatalf("default settings failed validation: %v", err)
		}
		if got.WechatGroupQR != DefaultSiteWechatGroupQR ||
			len(got.ContactEmails) != 1 || got.ContactEmails[0] != "public@weizhilingyu.com" ||
			got.ContactPhone != "" ||
			got.ICPFiling != "浙ICP备2023040519号-3" ||
			got.PublicSecurityFiling != "" ||
			got.CompanyName != "杭州未知领域有限公司" ||
			got.CompanyWebsite != "https://weizhilingyu.com" {
			t.Fatalf("unexpected defaults: %+v", got)
		}
	})

	t.Run("all fields are optional and up to 3 emails are allowed", func(t *testing.T) {
		empty, err := NormalizeSiteConfig(SiteConfig{})
		if err != nil {
			t.Fatalf("empty config should be valid, got err=%v", err)
		}
		if len(empty.ContactEmails) != 0 {
			t.Fatalf("want empty contact emails slice, got %v", empty.ContactEmails)
		}

		three, err := NormalizeSiteConfig(SiteConfig{
			WechatGroupQR:        DefaultSiteWechatGroupQR,
			ContactEmails:        []string{" a@example.com ", "b@example.com", "c@example.com"},
			ContactPhone:         " 400-800-0000 ",
			ICPFiling:            " 浙ICP备2023040519号-3 ",
			PublicSecurityFiling: " 浙公网安备 33010602012345号 ",
			CompanyName:          " 杭州未知领域有限公司 ",
			CompanyWebsite:       " https://weizhilingyu.com ",
		})
		if err != nil {
			t.Fatalf("three emails should be valid, got err=%v", err)
		}
		if len(three.ContactEmails) != 3 || three.ContactEmails[0] != "a@example.com" || three.ContactPhone != "400-800-0000" {
			t.Fatalf("unexpected normalized config: %+v", three)
		}
	})

	t.Run("rejects too many emails, duplicate emails, invalid email, invalid url, and newlines", func(t *testing.T) {

		_, err := NormalizeSiteConfig(SiteConfig{
			ContactEmails: []string{"1@a.com", "2@a.com", "3@a.com", "4@a.com"},
		})
		if svcErr, ok := errors.AsType[*Error](err); !ok || svcErr.Code != "too_many_site_emails" {
			t.Fatalf("got err=%v, want too_many_site_emails", err)
		}

		_, err = NormalizeSiteConfig(SiteConfig{
			ContactEmails: []string{"Public@Weizhilingyu.com", "public@weizhilingyu.com"},
		})
		if svcErr, ok := errors.AsType[*Error](err); !ok || svcErr.Code != "duplicate_site_email" {
			t.Fatalf("got err=%v, want duplicate_site_email", err)
		}

		_, err = NormalizeSiteConfig(SiteConfig{
			ContactEmails: []string{"not-an-email"},
		})
		if svcErr, ok := errors.AsType[*Error](err); !ok || svcErr.Code != "invalid_site_email" {
			t.Fatalf("got err=%v, want invalid_site_email", err)
		}

		_, err = NormalizeSiteConfig(SiteConfig{
			CompanyWebsite: "javascript:alert(1)",
		})
		if svcErr, ok := errors.AsType[*Error](err); !ok || svcErr.Code != "invalid_site_company_website" {
			t.Fatalf("got err=%v, want invalid_site_company_website", err)
		}

		_, err = NormalizeSiteConfig(SiteConfig{
			CompanyWebsite: "https://user:pass@weizhilingyu.com",
		})
		if svcErr, ok := errors.AsType[*Error](err); !ok || svcErr.Code != "invalid_site_company_website" {
			t.Fatalf("got err=%v, want invalid_site_company_website", err)
		}

		_, err = NormalizeSiteConfig(SiteConfig{
			ICPFiling: "line1\nline2",
		})
		if svcErr, ok := errors.AsType[*Error](err); !ok || svcErr.Code != "invalid_site_icp_filing" {
			t.Fatalf("got err=%v, want invalid_site_icp_filing", err)
		}

		_, err = NormalizeSiteConfig(SiteConfig{
			ContactPhone: strings.Repeat("1", MaxSitePhoneRunes+1),
		})
		if svcErr, ok := errors.AsType[*Error](err); !ok || svcErr.Code != "invalid_site_phone" {
			t.Fatalf("got err=%v, want invalid_site_phone", err)
		}
	})
}
