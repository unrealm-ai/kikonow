package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type fakeTemplateTx struct {
	listFn func(context.Context, service.TemplateQuery) (service.TemplatePage, error)
}

func (f *fakeTemplateTx) Get(context.Context, string, bool) (service.AgentTemplate, error) {
	return service.AgentTemplate{}, nil
}
func (f *fakeTemplateTx) List(ctx context.Context, q service.TemplateQuery) (service.TemplatePage, error) {
	return f.listFn(ctx, q)
}
func (f *fakeTemplateTx) Versions(context.Context, string, service.TemplateQuery) (service.TemplateVersionPage, error) {
	return service.TemplateVersionPage{}, nil
}
func (f *fakeTemplateTx) Version(context.Context, string, string, bool) (service.TemplateVersion, error) {
	return service.TemplateVersion{}, nil
}
func (f *fakeTemplateTx) Save(context.Context, *service.AgentTemplate, *service.TemplateContent, string) error {
	return nil
}
func (f *fakeTemplateTx) Publish(context.Context, *service.AgentTemplate) error { return nil }
func (f *fakeTemplateTx) Delete(context.Context, service.AgentTemplate) error   { return nil }
func (f *fakeTemplateTx) CheckResources(context.Context, service.TemplateContent, bool) error {
	return nil
}

type fakeTemplateRepo struct {
	withWorkspace string
	withActor     string
	withManage    bool
	tx            *fakeTemplateTx
}

func (f *fakeTemplateRepo) With(_ context.Context, w, a string, manage bool, fn func(service.TemplateTx) error) error {
	f.withWorkspace = w
	f.withActor = a
	f.withManage = manage
	return fn(f.tx)
}
func (f *fakeTemplateRepo) LoadCreation(context.Context, string, string, service.TemplateCreation) (service.TemplateVersion, []service.TemplateAsset, error) {
	return service.TemplateVersion{}, nil, nil
}
func (f *fakeTemplateRepo) Stage(context.Context, string, string, []service.TemplateAsset) error {
	return nil
}
func (f *fakeTemplateRepo) Ready(context.Context, string, string, []service.TemplateAsset) error {
	return nil
}
func (f *fakeTemplateRepo) CommitCreation(context.Context, string, string, service.TemplateCreation, service.TemplateVersion, []service.TemplateAsset, string, map[string]any) (service.Agent, error) {
	return service.Agent{}, nil
}
func (f *fakeTemplateRepo) FromAgent(context.Context, string, string, string, int64, int64, string) (service.TemplateContent, error) {
	return service.TemplateContent{}, nil
}
func (f *fakeTemplateRepo) Setup(context.Context, string, string, string) (map[string]any, error) {
	return nil, nil
}

func TestTemplateQueryIndustryAndRepeatedTags(t *testing.T) {
	req := httptest.NewRequest("GET", "/api/v1/official-agent-templates?industry=ecommerce&category=ecommerce_visual_design&tag=%E8%A7%86%E8%A7%89%E8%A7%86%E9%A2%91&tag=%E4%BA%BA%E5%B7%A5%E5%AE%A1%E6%89%B9", nil)
	q, err := templateQuery(req)
	if err != nil {
		t.Fatal(err)
	}
	if q.Industry != "ecommerce" || q.Category != "ecommerce_visual_design" {
		t.Fatalf("expected ecommerce/ecommerce_visual_design, got %q/%q", q.Industry, q.Category)
	}
	if !slices.Equal(q.Tags, []string{"视觉视频", "人工审批"}) {
		t.Fatalf("unexpected tags: %#v", q.Tags)
	}

	dupIndustry := httptest.NewRequest("GET", "/api/v1/official-agent-templates?industry=ecommerce&industry=software", nil)
	if _, err := templateQuery(dupIndustry); err == nil {
		t.Fatal("expected duplicate industry error")
	}
}

func TestPublicOfficialTemplateListSanitizesAndAllowsAnonymous(t *testing.T) {
	sharedCard := service.BuiltinTemplateCard("business-analyst")
	if sharedCard == nil || sharedCard.Locales["en"].Instruction == "" || len(sharedCard.Locales["en"].Parameters) == 0 {
		t.Fatalf("expected business-analyst builtin card with en instruction and parameters")
	}
	origInstruction := sharedCard.Locales["en"].Instruction

	var gotQuery service.TemplateQuery
	repo := &fakeTemplateRepo{
		tx: &fakeTemplateTx{
			listFn: func(_ context.Context, q service.TemplateQuery) (service.TemplatePage, error) {
				gotQuery = q
				return service.TemplatePage{
					Total:         1,
					Page:          q.Page,
					PageSize:      q.PageSize,
					AvailableTags: []string{"数据分析", "开箱即用"},
					Items: []service.AgentTemplate{
						{
							ID:                    "00000000-0000-0000-0000-000000000001",
							BuiltinKey:            "business-analyst",
							Card:                  sharedCard,
							Scope:                 "official",
							OwnerWorkspaceID:      "00000000-0000-0000-0000-000000000099",
							Version:               2,
							LatestVersionID:       "00000000-0000-0000-0000-000000000002",
							PublishedVersionID:    "00000000-0000-0000-0000-000000000003",
							TemplateVersionID:     "00000000-0000-0000-0000-000000000003",
							IsListed:              true,
							HasUnpublishedChanges: true,
							Status:                "published",
							Sequence:              1,
							Content: service.TemplateContent{
								SchemaVersion: 1,
								Name:          "商业数据分析师",
								Avatar:        "v3-001",
								Role:          "汇总经营表格",
								Industry:      "ecommerce",
								Category:      "ecommerce_operations",
								Tags:          []string{"数据分析", "开箱即用"},
								Deliverables:  "SKU明细",
								Instruction:   "SECRET SYSTEM PROMPT {{preference}}",
								Parameters: []service.TemplateParameter{
									{Key: "preference", Label: "口径", Type: "short_text", Required: false},
								},
								Packages: []service.TemplatePackage{
									{
										Key:         "core",
										Name:        "核心交付",
										Description: "汇总表格",
										Onboarding:  "required",
										Skills:      []service.TemplatePin{{ResourceKey: "skill_secret"}},
										Plugins:     []service.TemplatePluginPin{{ResourceKey: "plugin_secret"}},
									},
								},
								Resources: []service.TemplateResource{
									{Key: "skill_secret", Kind: "skill", ID: "00000000-0000-0000-0000-000000000010"},
								},
								Examples: []service.TemplateExample{
									{Key: "first_task", Title: "先试一单", Text: "整理销售简报", Output: "汇总结果", PackageKeys: []string{"core"}},
								},
							},
						},
					},
				}, nil
			},
		},
	}

	h := (&Server{Templates: &service.TemplateService{Store: repo}}).Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/official-agent-templates?industry=ecommerce&tag=%E6%95%B0%E6%8D%AE%E5%88%86%E6%9E%90&sort_by=published_at&page=2&page_size=24", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if repo.withWorkspace != "" || repo.withActor != "" || repo.withManage {
		t.Fatalf("unexpected repo scope: workspace=%q actor=%q manage=%v", repo.withWorkspace, repo.withActor, repo.withManage)
	}
	if gotQuery.Status != "published" || gotQuery.View != "" || gotQuery.Industry != "ecommerce" || gotQuery.SortBy != "published_at" || gotQuery.Page != 2 || gotQuery.PageSize != 24 {
		t.Fatalf("unexpected forwarded query: %+v", gotQuery)
	}

	var page service.TemplatePage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("unexpected page: %+v", page)
	}
	item := page.Items[0]
	if item.Content.Instruction != "" {
		t.Fatalf("instruction_template leaked: %q", item.Content.Instruction)
	}
	if len(item.Content.Parameters) != 0 || item.Content.Parameters == nil {
		t.Fatalf("expected empty non-nil parameters, got %#v", item.Content.Parameters)
	}
	if len(item.Content.Resources) != 0 || item.Content.Resources == nil {
		t.Fatalf("expected empty non-nil resource_refs, got %#v", item.Content.Resources)
	}
	if len(item.Content.Packages) != 1 || len(item.Content.Packages[0].Skills) != 0 || len(item.Content.Packages[0].Plugins) != 0 {
		t.Fatalf("expected sanitized package pins, got %#v", item.Content.Packages)
	}
	if item.OwnerWorkspaceID != "" || item.LatestVersionID != "" || item.HasUnpublishedChanges {
		t.Fatalf("expected stripped internal fields, got owner=%q latest=%q unpublished=%v", item.OwnerWorkspaceID, item.LatestVersionID, item.HasUnpublishedChanges)
	}
	if item.Card == nil || item.Card.Locales["en"].Name == "" {
		t.Fatalf("expected localized display copy preserved, got %#v", item.Card)
	}
	if item.Card.Locales["en"].Instruction != "" || len(item.Card.Locales["en"].Parameters) != 0 {
		t.Fatalf("card leaked instruction or parameters: %#v", item.Card.Locales["en"])
	}
	// Ensure package-level shared builtin card was NOT mutated.
	if sharedCard.Locales["en"].Instruction != origInstruction || len(sharedCard.Locales["en"].Parameters) == 0 {
		t.Fatalf("shared builtin card was mutated!")
	}
}

func TestPublicOfficialTemplateListRejectsManageAndStatusParams(t *testing.T) {
	called := false
	repo := &fakeTemplateRepo{
		tx: &fakeTemplateTx{
			listFn: func(context.Context, service.TemplateQuery) (service.TemplatePage, error) {
				called = true
				return service.TemplatePage{}, nil
			},
		},
	}
	h := (&Server{Templates: &service.TemplateService{Store: repo}}).Handler()

	for _, url := range []string{
		"/api/v1/public/official-agent-templates?view=manage",
		"/api/v1/public/official-agent-templates?view=",
		"/api/v1/public/official-agent-templates?status=draft",
		"/api/v1/public/official-agent-templates?status=unlisted",
		"/api/v1/public/official-agent-templates?status=published",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d (%s)", url, rec.Code, rec.Body.String())
		}
	}
	if called {
		t.Fatal("repository should not have been called for rejected public query parameters")
	}
}
