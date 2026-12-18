package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type xhsContractDispatch struct {
	manager.EngineStore
	*xhsDispatchFixture
}

type xhsFakeAccountStore struct {
	accounts []platform.XiaohongshuBinding
}

func (f xhsFakeAccountStore) RuntimeAccounts(context.Context, string, string, []string) ([]platform.XiaohongshuBinding, error) {
	return f.accounts, nil
}

type xhsFakePackageTx struct {
	platform.PackageTx
	pkg platform.CapabilityPackage
}

func (tx xhsFakePackageTx) Member(context.Context, string) (platform.Member, error) {
	return platform.Member{Role: "admin", Status: "active"}, nil
}
func (tx xhsFakePackageTx) AuthorizeWebEmployee(context.Context, string, string) error { return nil }
func (tx xhsFakePackageTx) Get(context.Context, string, string) (platform.CapabilityPackage, error) {
	return tx.pkg, nil
}

type xhsFakePackageStore struct {
	platform.PackageStore
	pkg platform.CapabilityPackage
}

func (f xhsFakePackageStore) WithWorkspace(_ context.Context, _ string, fn func(platform.PackageTx) error) error {
	return fn(xhsFakePackageTx{pkg: f.pkg})
}

func TestXiaohongshuCLIKeepsRuntimeBoundaries(t *testing.T) {
	for _, conversation := range []string{"", manager.NewID()} {
		t.Run("conversation="+conversation, func(t *testing.T) {
			bindingID := manager.NewID()
			fixture := &xhsDispatchFixture{}
			writer := &xhsWriteFixture{}
			pkg := platform.CapabilityPackage{ID: manager.NewID(), Enabled: true, Scope: platform.PackageScope{Mode: "inherit_with_blacklist"}, XiaohongshuBindingIDs: []string{bindingID}}
			s := &Server{
				Engines:             xhsContractDispatch{xhsDispatchFixture: fixture},
				Runtime:             &platform.RuntimeService{Packages: &platform.PackageService{Store: xhsFakePackageStore{pkg: pkg}}},
				XiaohongshuAccounts: xhsFakeAccountStore{accounts: []platform.XiaohongshuBinding{{ID: bindingID, AccountID: "test-account", AccountName: "测试号"}}},
				XiaohongshuRuntime:  writer,
				Service:             &manager.Service{},
			}
			cfg := manager.HarnessConfig{
				WorkspaceID:    manager.NewID(),
				AgentID:        manager.NewID(),
				ConversationID: conversation,
				InputID:        manager.NewID(),
				Mode:           "task",
				Configuration:  manager.Configuration{Capabilities: &platform.ExecutionCapabilities{Packages: []platform.CapabilityPackage{pkg}}},
			}
			id := manager.DelegationIdentity{SessionID: manager.NewID(), EngineID: manager.NewID(), AssignmentID: manager.NewID(), Generation: 1}

			// List accounts succeeds in both modes.
			out, status := s.CallXiaohongshuCLI(t.Context(), cfg, manager.NewID(), id, "accounts", []byte(`{}`))
			if status != http.StatusOK {
				t.Fatalf("accounts failed: %d %#v", status, out)
			}
			rawOut, err := json.Marshal(out)
			if err != nil || !strings.Contains(string(rawOut), "test-account") {
				t.Fatalf("unexpected accounts response: %s (%v)", rawOut, err)
			}

			// propose-note requires a conversation (forbidden in task-space without conversation).
			_, noteStatus := s.CallXiaohongshuCLI(t.Context(), cfg, manager.NewID(), id, "propose-note", []byte(`{"title":"t","content":"c"}`))
			if conversation == "" && noteStatus != http.StatusForbidden {
				t.Fatalf("expected 403 for propose-note without conversation, got %d", noteStatus)
			}

			// propose-comment creates an inert proposal without sending and strips xsec_token from review.
			proposeArgs := []byte(`{"note_url":"https://www.xiaohongshu.com/explore/123456789012345678901234?xsec_token=fixture-token","text":"合成测试，仅生成提案"}`)
			_, status = s.CallXiaohongshuCLI(t.Context(), cfg, manager.NewID(), id, "propose-comment", proposeArgs)
			if status != http.StatusOK || fixture.next.Status != "proposed" || writer.sends != 0 {
				t.Fatalf("CLI did not produce an inert proposal: status=%d next=%#v sends=%d", status, fixture.next, writer.sends)
			}
			if strings.Contains(fixture.next.Review, "fixture-token") {
				t.Fatal("proposal exposed the source URL's token")
			}

			// Submitting extra content fields to submit-comment must be rejected (DisallowUnknownFields).
			badSubmit := []byte(`{"proposal_id":"` + fixture.next.ID + `","text":"tampered"}`)
			if _, status = s.CallXiaohongshuCLI(t.Context(), cfg, manager.NewID(), id, "submit-comment", badSubmit); status != http.StatusBadRequest || writer.sends != 0 {
				t.Fatalf("submit-comment accepted extra content field: status=%d sends=%d", status, writer.sends)
			}

			// Valid submission dispatches the proposal once.
			goodSubmit := []byte(`{"proposal_id":"` + fixture.next.ID + `"}`)
			if _, status = s.CallXiaohongshuCLI(t.Context(), cfg, manager.NewID(), id, "submit-comment", goodSubmit); status != http.StatusOK || writer.sends != 1 {
				t.Fatalf("submit-comment did not dispatch valid proposal: status=%d sends=%d", status, writer.sends)
			}
		})
	}
}
