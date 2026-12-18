package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEngineCapacity(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("KIKO_BACKEND_URL", "http://localhost")
	t.Setenv("KIKO_ENGINE_TOKEN", strings.Repeat("x", 32))
	for raw, want := range map[string]int{"": 100, "2": 2} {
		t.Setenv("KIKO_ENGINE_CAPACITY", raw)
		cfg, err := Load()
		if err != nil || cfg.Capacity != want {
			t.Fatalf("capacity %q: got %d, want %d, err=%v", raw, cfg.Capacity, want, err)
		}
	}
}

func TestEnvironmentMode(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("KIKO_BACKEND_URL", "http://localhost")
	t.Setenv("KIKO_ENGINE_TOKEN", strings.Repeat("e", 32))
	t.Setenv("KIKO_SANDBOX_IMAGE", "localhost/test-runtime:v1")
	for _, mode := range []string{"", "process", "podman", "typo"} {
		t.Setenv("KIKO_SANDBOX_MODE", mode)
		c, err := Load()
		switch mode {
		case "", "process":
			if err != nil || c.SandboxMode != "process" || c.SandboxImage != "" {
				t.Fatal(c.SandboxMode, err)
			}
		case "podman":
			if err != nil || c.SandboxMode != mode || c.SandboxImage != "localhost/test-runtime:v1" {
				t.Fatal(c.SandboxMode, err)
			}
		default:
			if err == nil {
				t.Fatal("invalid mode accepted")
			}
		}
	}
}

func TestStorageRoot(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("KIKO_BACKEND_URL", "http://localhost")
	t.Setenv("KIKO_ENGINE_TOKEN", strings.Repeat("x", 32))
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	absolute := t.TempDir()
	for raw, want := range map[string]string{"": filepath.Join(home, ".kiko"), "~": home, "~/.kiko/": filepath.Join(home, ".kiko"), absolute: absolute} {
		t.Setenv("KIKO_STORAGE_LOCAL_ROOT", raw)
		cfg, err := Load()
		if err != nil || cfg.Root != want {
			t.Fatalf("root %q: got %q, want %q, err=%v", raw, cfg.Root, want, err)
		}
	}
}

func writeTestScript(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestResolveManagedKikoCLIRequiresManagedIdentity(t *testing.T) {
	repo := t.TempDir()
	pathDir := t.TempDir()
	// Place a same-named kiko on PATH: resolveManagedKikoCLI must NEVER trust PATH alone.
	writeTestScript(t, filepath.Join(pathDir, "kiko"), `echo "kiko — KIKO 平台受管业务 CLI"`)
	t.Setenv("PATH", pathDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	if _, err := resolveManagedKikoCLI(t.Context(), repo, ""); err == nil {
		t.Fatal("expected error when repo backend/bin/kiko is missing, even if kiko exists on PATH")
	}

	// An unrelated binary at backend/bin/kiko must be rejected by the identity probe.
	managed := filepath.Join(repo, "backend/bin/kiko")
	writeTestScript(t, managed, `echo "some unrelated kiko tool"`)
	if _, err := resolveManagedKikoCLI(t.Context(), repo, ""); err == nil {
		t.Fatal("expected identity probe to reject unrelated kiko binary")
	}

	// A valid managed KIKO CLI binary at backend/bin/kiko succeeds and returns its directory.
	writeTestScript(t, managed, `echo "kiko — KIKO 平台受管业务 CLI"`)
	dir, err := resolveManagedKikoCLI(t.Context(), repo, "")
	if err != nil {
		t.Fatalf("expected valid managed kiko CLI to succeed, got %v", err)
	}
	if dir != filepath.Dir(managed) {
		t.Fatalf("got dir %q, want %q", dir, filepath.Dir(managed))
	}

	// Explicit override must be named kiko and pass the probe.
	badName := filepath.Join(t.TempDir(), "not-kiko")
	writeTestScript(t, badName, `echo "kiko — KIKO 平台受管业务 CLI"`)
	if _, err := resolveManagedKikoCLI(t.Context(), repo, badName); err == nil {
		t.Fatal("expected KIKO_CLI_BIN with non-kiko basename to fail")
	}
	override := filepath.Join(t.TempDir(), "kiko")
	writeTestScript(t, override, `echo "kiko — KIKO 平台受管业务 CLI"`)
	dir, err = resolveManagedKikoCLI(t.Context(), repo, override)
	if err != nil || dir != filepath.Dir(override) {
		t.Fatalf("expected valid KIKO_CLI_BIN override, got dir=%q err=%v", dir, err)
	}
}
