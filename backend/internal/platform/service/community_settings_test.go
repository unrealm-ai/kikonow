package service

import (
	"bytes"
	"encoding/base64"
	"errors"
	"testing"
)

func samplePNGDataURL() string {
	// Minimal PNG header + payload bytes for magic-byte validation tests.
	raw := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, make([]byte, 24)...)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
}

func sampleJPEGDataURL() string {
	raw := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}
	return "data:image/jpg;base64," + base64.StdEncoding.EncodeToString(raw)
}

func sampleWebPDataURL() string {
	raw := []byte{'R', 'I', 'F', 'F', 0x10, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P', 'V', 'P', '8', ' '}
	return "data:image/webp;base64," + base64.StdEncoding.EncodeToString(raw)
}

func TestNormalizeCommunityQRImage(t *testing.T) {
	t.Run("accepts empty, built-in brand path, https url, and valid raster data urls", func(t *testing.T) {
		cases := []struct {
			input      string
			wantPrefix string
			wantBytes  bool
		}{
			{"", "", false},
			{DefaultCommunityGroupQRPath, DefaultCommunityGroupQRPath, false},
			{"https://cdn.kikoteam.com/qr/group-1.png", "https://cdn.kikoteam.com/qr/group-1.png", false},
			{samplePNGDataURL(), "data:image/png;base64,", true},
			{sampleJPEGDataURL(), "data:image/jpeg;base64,", true},
			{sampleWebPDataURL(), "data:image/webp;base64,", true},
		}
		for _, tc := range cases {
			got, n, err := NormalizeCommunityQRImage(tc.input)
			if err != nil {
				t.Fatalf("NormalizeCommunityQRImage(%q) error = %v", tc.input, err)
			}
			if tc.wantPrefix == "" && got != "" {
				t.Fatalf("got %q, want empty", got)
			}
			if tc.wantPrefix != "" && len(got) < len(tc.wantPrefix) || got[:len(tc.wantPrefix)] != tc.wantPrefix {
				t.Fatalf("got %q, want prefix %q", got, tc.wantPrefix)
			}
			if tc.wantBytes && n <= 0 {
				t.Fatalf("expected positive decoded byte count for %q", tc.input)
			}
		}
	})

	t.Run("rejects svg, mismatched magic bytes, traversal, non-https, and oversized data urls", func(t *testing.T) {
		svg := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte("<svg xmlns='http://www.w3.org/2000/svg'/>"))
		fakePNG := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("<html>not a png</html>"))
		oversizedRaw := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{'a'}, MaxCommunityQRImageDecodedBytes)...)
		oversized := "data:image/png;base64," + base64.StdEncoding.EncodeToString(oversizedRaw)
		badCases := []struct {
			input string
			code  string
		}{
			{svg, "invalid_community_qr_image"},
			{fakePNG, "invalid_community_qr_image"},
			{"/brand/../secret.png", "invalid_community_qr_image"},
			{"/brand/qr.svg", "invalid_community_qr_image"},
			{"http://example.com/qr.png", "invalid_community_qr_image"},
			{"javascript:alert(1)", "invalid_community_qr_image"},
			{oversized, "community_qr_image_too_large"},
		}
		for _, tc := range badCases {
			_, _, err := NormalizeCommunityQRImage(tc.input)
			var svcErr *Error
			if !errors.As(err, &svcErr) || svcErr.Code != tc.code {
				t.Fatalf("NormalizeCommunityQRImage(%q) err = %v, want code %q", tc.input, err, tc.code)
			}
		}
	})
}

func TestNormalizeCommunityContentValidation(t *testing.T) {
	t.Run("default settings are valid", func(t *testing.T) {
		def := DefaultCommunitySettings()
		groups, contacts, err := NormalizeCommunityContent(def.Groups, def.Contacts)
		if err != nil {
			t.Fatalf("default settings failed validation: %v", err)
		}
		if len(groups) != 1 || len(contacts) != 1 {
			t.Fatalf("unexpected default counts: groups=%d contacts=%d", len(groups), len(contacts))
		}
	})

	t.Run("requires group target and valid contact fields", func(t *testing.T) {
		_, _, err := NormalizeCommunityContent([]CommunityGroup{{Name: "Empty target"}}, nil)
		var svcErr *Error
		if !errors.As(err, &svcErr) || svcErr.Code != "community_group_target_required" {
			t.Fatalf("got err=%v, want community_group_target_required", err)
		}

		_, _, err = NormalizeCommunityContent(nil, []CommunityContact{{Kind: "email", Label: "Support", Value: "not-an-email"}})
		if !errors.As(err, &svcErr) || svcErr.Code != "invalid_community_email" {
			t.Fatalf("got err=%v, want invalid_community_email", err)
		}

		_, _, err = NormalizeCommunityContent(nil, []CommunityContact{{Kind: "link", Label: "Docs", Value: "javascript:alert(1)"}})
		if !errors.As(err, &svcErr) || svcErr.Code != "invalid_community_url" {
			t.Fatalf("got err=%v, want invalid_community_url", err)
		}

		_, _, err = NormalizeCommunityContent(nil, []CommunityContact{{Kind: "wechat", Label: "WeChat"}})
		if !errors.As(err, &svcErr) || svcErr.Code != "community_contact_value_required" {
			t.Fatalf("got err=%v, want community_contact_value_required", err)
		}
	})
}
