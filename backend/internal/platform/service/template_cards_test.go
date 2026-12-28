package service

import (
	"slices"
	"strings"
	"testing"
)

func extractPlaceholders(s string) []string {
	matches := templatePlaceholder.FindAllStringSubmatch(s, -1)
	seen := map[string]bool{}
	var out []string
	for _, m := range matches {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	slices.Sort(out)
	return out
}

func TestBuiltinTemplateCardsCompleteAndAligned(t *testing.T) {
	if BuiltinTemplateCard("") != nil {
		t.Fatal("expected nil card for empty key")
	}
	if BuiltinTemplateCard("does-not-exist") != nil {
		t.Fatal("expected nil card for unknown key")
	}

	catalog, err := BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(templateCardCopy) != len(catalog.Entries) {
		t.Fatalf("templateCardCopy has %d entries, catalog has %d", len(templateCardCopy), len(catalog.Entries))
	}

	for _, entry := range catalog.Entries {
		card := BuiltinTemplateCard(entry.Key)
		if card == nil {
			t.Fatalf("missing template card for %q", entry.Key)
		}
		for _, locale := range []string{"zh-tw", "en", "ja", "ar"} {
			copyLocale, ok := card.Locales[locale]
			if !ok {
				t.Fatalf("template %q missing %s locale copy", entry.Key, locale)
			}
			if strings.TrimSpace(copyLocale.Name) == "" ||
				strings.TrimSpace(copyLocale.Role) == "" ||
				strings.TrimSpace(copyLocale.Deliverables) == "" ||
				strings.TrimSpace(copyLocale.Audience) == "" ||
				strings.TrimSpace(copyLocale.ModelRequirements) == "" ||
				strings.TrimSpace(copyLocale.Instruction) == "" ||
				len(copyLocale.Tags) == 0 {
				t.Fatalf("template %q has incomplete %s copy: %+v", entry.Key, locale, copyLocale)
			}
			if len(copyLocale.Tags) != len(entry.Content.Tags) {
				t.Fatalf("template %q %s tags count = %d, want %d", entry.Key, locale, len(copyLocale.Tags), len(entry.Content.Tags))
			}
			for idx, tag := range copyLocale.Tags {
				if strings.TrimSpace(tag) == "" {
					t.Fatalf("template %q has empty %s tag", entry.Key, locale)
				}
				def, ok := CanonicalTemplateTag(entry.Content.Tags[idx])
				wantTag := def.EN
				switch locale {
				case "zh-tw":
					wantTag = def.ZHTW
				case "ja":
					wantTag = def.JA
				case "ar":
					wantTag = def.AR
				}
				if !ok || tag != wantTag {
					t.Fatalf("template %q %s tag[%d] = %q, want %q for canonical tag %q", entry.Key, locale, idx, tag, wantTag, entry.Content.Tags[idx])
				}
			}

			// Verify {{placeholder}} tokens match canonical template instruction.
			wantPlaceholders := extractPlaceholders(entry.Content.Instruction)
			gotPlaceholders := extractPlaceholders(copyLocale.Instruction)
			if !slices.Equal(gotPlaceholders, wantPlaceholders) {
				t.Fatalf("template %q %s instruction placeholders = %v, want %v", entry.Key, locale, gotPlaceholders, wantPlaceholders)
			}

			// Verify parameter keys match canonical template JSON.
			if len(copyLocale.Parameters) != len(entry.Content.Parameters) {
				t.Fatalf("template %q %s parameters count = %d, want %d", entry.Key, locale, len(copyLocale.Parameters), len(entry.Content.Parameters))
			}
			for _, p := range entry.Content.Parameters {
				pc, exists := copyLocale.Parameters[p.Key]
				if !exists {
					t.Fatalf("template %q missing %s parameter %q", entry.Key, locale, p.Key)
				}
				if strings.TrimSpace(pc.Label) == "" {
					t.Fatalf("template %q parameter %q missing %s label", entry.Key, p.Key, locale)
				}
				if len(p.Options) > 0 && len(pc.Options) != len(p.Options) {
					t.Fatalf("template %q parameter %q %s options len = %d, want %d", entry.Key, p.Key, locale, len(pc.Options), len(p.Options))
				}
			}

			// Verify package keys match canonical template JSON.
			if len(copyLocale.Packages) != len(entry.Content.Packages) {
				t.Fatalf("template %q %s packages count = %d, want %d", entry.Key, locale, len(copyLocale.Packages), len(entry.Content.Packages))
			}
			for _, pkg := range entry.Content.Packages {
				pkc, exists := copyLocale.Packages[pkg.Key]
				if !exists {
					t.Fatalf("template %q missing %s package %q", entry.Key, locale, pkg.Key)
				}
				if strings.TrimSpace(pkc.Name) == "" || strings.TrimSpace(pkc.Description) == "" {
					t.Fatalf("template %q package %q has empty %s copy", entry.Key, pkg.Key, locale)
				}
			}

			// Verify example keys match canonical template JSON.
			if len(copyLocale.Examples) != len(entry.Content.Examples) {
				t.Fatalf("template %q %s examples count = %d, want %d", entry.Key, locale, len(copyLocale.Examples), len(entry.Content.Examples))
			}
			for _, ex := range entry.Content.Examples {
				exc, exists := copyLocale.Examples[ex.Key]
				if !exists {
					t.Fatalf("template %q missing %s example %q", entry.Key, locale, ex.Key)
				}
				if strings.TrimSpace(exc.Title) == "" || strings.TrimSpace(exc.Text) == "" || strings.TrimSpace(exc.Output) == "" {
					t.Fatalf("template %q example %q has empty %s copy", entry.Key, ex.Key, locale)
				}
			}
		}
	}
}

func TestMatchingTemplateKeys(t *testing.T) {
	if got := MatchingTemplateKeys(""); len(got) != 0 {
		t.Fatalf("MatchingTemplateKeys(\"\") = %v, want empty", got)
	}
	if got := MatchingTemplateKeys("   "); len(got) != 0 {
		t.Fatalf("MatchingTemplateKeys(whitespace) = %v, want empty", got)
	}
	if got := MatchingTemplateKeys("nonexistent-xyz-token"); len(got) != 0 {
		t.Fatalf("MatchingTemplateKeys(unknown) = %v, want empty", got)
	}

	cases := []struct {
		query string
		want  []string
	}{
		{"analyst", []string{"business-analyst", "feedback-analyst"}},
		{"ANALYST", []string{"business-analyst", "feedback-analyst"}},
		{"release", []string{"release-assistant"}},
		{"Excel", []string{"business-analyst"}},
		{"excel", []string{"business-analyst"}},
		{"Knowledge Base", []string{"feedback-analyst", "meeting-coordinator"}},
		{"SKU breakdown", []string{"business-analyst"}},
		{"customer success", []string{"customer-followup"}},
		{"Web & Market Data", []string{"content-editor", "market-reporter"}},
		{"Image & Video AI", []string{"content-editor"}},
		{"経営データアナリスト", []string{"business-analyst"}},
		{"ナレッジ蓄積", []string{"feedback-analyst", "meeting-coordinator"}},
		{"リリースデリバリー", []string{"release-assistant"}},
		{"營運數據分析師", []string{"business-analyst"}},
		{"知識沉澱", []string{"feedback-analyst", "meeting-coordinator"}},
		{"程式碼與儲存庫", []string{"release-assistant"}},
		{"محلل بيانات الأعمال", []string{"business-analyst"}},
		{"قاعدة المعرفة", []string{"feedback-analyst", "meeting-coordinator"}},
		{"Git والشيفرة", []string{"release-assistant"}},
	}
	for _, tc := range cases {
		got := MatchingTemplateKeys(tc.query)
		if !slices.Equal(got, tc.want) {
			t.Errorf("MatchingTemplateKeys(%q) = %v, want %v", tc.query, got, tc.want)
		}
	}
}

func TestResourceCardsHighlightsEN(t *testing.T) {
	for kind, entries := range cardCopy {
		if len(entries) == 0 {
			t.Fatalf("expected non-empty cardCopy for %q", kind)
		}
		for key, card := range entries {
			if card == nil || strings.TrimSpace(card.HighlightsEN) == "" {
				t.Fatalf("resource card %s/%s missing highlights_en", kind, key)
			}
			if strings.TrimSpace(card.SummaryZHTW) == "" || strings.TrimSpace(card.HighlightsZHTW) == "" {
				t.Fatalf("resource card %s/%s missing Traditional Chinese summary/highlights", kind, key)
			}
			if strings.TrimSpace(card.SummaryJA) == "" || strings.TrimSpace(card.HighlightsJA) == "" {
				t.Fatalf("resource card %s/%s missing Japanese summary/highlights", kind, key)
			}
			if strings.TrimSpace(card.SummaryAR) == "" || strings.TrimSpace(card.HighlightsAR) == "" {
				t.Fatalf("resource card %s/%s missing Arabic summary/highlights", kind, key)
			}
		}
	}

	if got := MatchingCardKeys("skill", "variance sheets"); !slices.Contains(got, "reconciliation") {
		t.Fatalf("MatchingCardKeys(skill, variance sheets) = %v, want reconciliation", got)
	}
	if got := MatchingCardKeys("skill", "EXECUTIVE SLIDE DECKS"); !slices.Contains(got, "pptx-generator") {
		t.Fatalf("MatchingCardKeys(skill, EXECUTIVE SLIDE DECKS) = %v, want pptx-generator", got)
	}
	if got := MatchingCardKeys("skill", "帳票を項目ごとに突合"); !slices.Contains(got, "reconciliation") {
		t.Fatalf("MatchingCardKeys(skill, Japanese reconciliation) = %v, want reconciliation", got)
	}
	if got := MatchingCardKeys("skill", "對帳差異表"); !slices.Contains(got, "reconciliation") {
		t.Fatalf("MatchingCardKeys(skill, Traditional Chinese reconciliation) = %v, want reconciliation", got)
	}
	if got := MatchingCardKeys("skill", "فروقات التسوية"); !slices.Contains(got, "reconciliation") {
		t.Fatalf("MatchingCardKeys(skill, Arabic reconciliation) = %v, want reconciliation", got)
	}
	if got := MatchingCardKeys("plugin", "sitemaps & crawling"); !slices.Contains(got, "tavily") {
		t.Fatalf("MatchingCardKeys(plugin, sitemaps & crawling) = %v, want tavily", got)
	}
	if got := MatchingCardKeys("plugin", "PRICE HISTORY"); !slices.Contains(got, "hithink") {
		t.Fatalf("MatchingCardKeys(plugin, PRICE HISTORY) = %v, want hithink", got)
	}
	if got := MatchingCardKeys("plugin", "顧客訪問計画"); !slices.Contains(got, "amap") {
		t.Fatalf("MatchingCardKeys(plugin, Japanese amap) = %v, want amap", got)
	}
	if got := MatchingCardKeys("plugin", "安排客戶拜訪"); !slices.Contains(got, "amap") {
		t.Fatalf("MatchingCardKeys(plugin, Traditional Chinese amap) = %v, want amap", got)
	}
	if got := MatchingCardKeys("plugin", "تخطيط زيارات العملاء"); !slices.Contains(got, "amap") {
		t.Fatalf("MatchingCardKeys(plugin, Arabic amap) = %v, want amap", got)
	}
}
