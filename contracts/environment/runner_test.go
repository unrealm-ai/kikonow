package environment

import (
	"path/filepath"
	"testing"
)

func TestSandboxProjectDir(t *testing.T) {
	got := SandboxProjectDir("/mnt/kiko", "ws-1", "env-1")
	want := filepath.Join("/mnt/kiko", "workspaces", "ws-1", "sandboxes", "env-1")
	if got != want {
		t.Fatalf("SandboxProjectDir = %q, want %q", got, want)
	}
}

func TestSandboxWorktreeDir(t *testing.T) {
	got, err := SandboxWorktreeDir("/mnt/kiko/workspaces/w/sandboxes/s", ".kiko-worktrees/step-1")
	if err != nil {
		t.Fatalf("valid worktree rejected: %v", err)
	}
	want := filepath.Join("/mnt/kiko/workspaces/w/sandboxes/s", ".kiko-worktrees", "step-1")
	if got != want {
		t.Fatalf("SandboxWorktreeDir = %q, want %q", got, want)
	}
	for _, bad := range []string{"", ".", "..", "/etc/passwd", ".kiko-worktrees", ".kiko-worktrees/../escape", "other/step-1"} {
		if _, err := SandboxWorktreeDir("/mnt/kiko/workspaces/w/sandboxes/s", bad); err == nil {
			t.Fatalf("expected error for worktree path %q", bad)
		}
	}
}
