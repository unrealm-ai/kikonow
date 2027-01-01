package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/unrealm-ai/kikonow/contracts/environment"
)

func TestWorkspaceSandboxScopeAndAttachments(t *testing.T) {
	root := t.TempDir()
	ws := scope{
		ID:            uuid(),
		WorkspaceID:   uuid(),
		EngineID:      uuid(),
		OwnershipKind: environment.OwnershipWorkspace,
		LifecycleKind: environment.LifecyclePersistent,
		RepoKind:      environment.RepoGit,
		Lifecycle:     "active",
		Sessions: []sessionScope{
			{
				SessionID:       uuid(),
				AgentID:         uuid(),
				AccessMode:      environment.AccessReadWrite,
				IsolationMode:   environment.IsolationGitWorktree,
				WorktreeRelPath: ".kiko-worktrees/step-code",
				WorktreeBranch:  "kiko/step-code",
			},
			{
				SessionID:     uuid(),
				AgentID:       uuid(),
				AccessMode:    environment.AccessReadOnly,
				IsolationMode: environment.IsolationShared,
			},
		},
	}
	dir, err := ws.directory(root)
	if err != nil {
		t.Fatalf("workspace directory failed: %v", err)
	}
	want := environment.SandboxProjectDir(root, ws.WorkspaceID, ws.ID)
	if dir != want {
		t.Fatalf("dir = %q, want %q", dir, want)
	}
	if err := ws.validateSessions(); err != nil {
		t.Fatalf("valid workspace attachments rejected: %v", err)
	}

	// Read-only session with write scopes must be rejected.
	bad := ws
	bad.Sessions = []sessionScope{{
		SessionID:     uuid(),
		AccessMode:    environment.AccessReadOnly,
		IsolationMode: environment.IsolationDirLock,
		WriteScopes:   []string{"src"},
	}}
	if err := bad.validateSessions(); err == nil {
		t.Fatal("expected error for read-only session with write scopes")
	}

	// Cross-employee read-only attachment on an existing conversation sandbox is allowed.
	conv := testScope()
	conv.Sessions = []sessionScope{
		{SessionID: uuid(), ConversationID: conv.ConversationID},
		{SessionID: uuid(), AgentID: uuid(), AccessMode: environment.AccessReadOnly},
	}
	if err := conv.validateSessions(); err != nil {
		t.Fatalf("reviewer RO attachment on conversation sandbox rejected: %v", err)
	}
}

func TestEnsureWorktreeParallelIsolation(t *testing.T) {
	ctx := context.Background()
	project := t.TempDir()
	wtA, err := ensureWorktree(ctx, project, environment.RepoGit, ".kiko-worktrees/step-a", "kiko/step-a")
	if err != nil {
		t.Fatalf("worktree A failed: %v", err)
	}
	wtB, err := ensureWorktree(ctx, project, environment.RepoGit, ".kiko-worktrees/step-b", "kiko/step-b")
	if err != nil {
		t.Fatalf("worktree B failed: %v", err)
	}
	if wtA == wtB {
		t.Fatalf("worktrees aliased: %q", wtA)
	}
	if err := os.WriteFile(filepath.Join(wtA, "feature.txt"), []byte("from-a"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wtB, "feature.txt")); !os.IsNotExist(err) {
		t.Fatalf("worktree B saw uncommitted file from worktree A: %v", err)
	}
	// Re-calling ensureWorktree is idempotent.
	wtAAgain, err := ensureWorktree(ctx, project, environment.RepoGit, ".kiko-worktrees/step-a", "kiko/step-a")
	if err != nil || wtAAgain != wtA {
		t.Fatalf("idempotent reuse failed: %q %v", wtAAgain, err)
	}
	// Non-git sandbox without .git fails fast.
	plain := t.TempDir()
	if _, err := ensureWorktree(ctx, plain, environment.RepoPlain, ".kiko-worktrees/step-c", "kiko/step-c"); err == nil {
		t.Fatal("expected error when creating worktree in non-git plain sandbox")
	}
}
