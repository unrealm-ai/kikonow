package pi

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHistoryIdentityTruncatesOnlyUnterminatedTail(t *testing.T) {
	dir := t.TempDir()
	header := `{"type":"session","id":"native-1"}` + "\n"
	entry := `{"type":"message","id":"m1"}` + "\n"

	// An interrupted crash write at EOF without a trailing newline is truncated back to validOffset.
	tornPath := filepath.Join(dir, "torn.jsonl")
	if err := os.WriteFile(tornPath, []byte(header+entry+`{"type":"message","id":"m2`), 0600); err != nil {
		t.Fatal(err)
	}
	id, err := historyIdentity(tornPath)
	if err != nil || id != "native-1" {
		t.Fatalf("torn tail: got (%q, %v), want (native-1, nil)", id, err)
	}
	repaired, err := os.ReadFile(tornPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(repaired) != header+entry {
		t.Fatalf("repaired content = %q, want %q", string(repaired), header+entry)
	}

	// A corrupted newline-terminated record at EOF must fail and preserve the original file.
	corruptPath := filepath.Join(dir, "corrupt.jsonl")
	corruptRaw := header + entry + "not-json\n"
	if err := os.WriteFile(corruptPath, []byte(corruptRaw), 0600); err != nil {
		t.Fatal(err)
	}
	if gotID, err := historyIdentity(corruptPath); err == nil || gotID != "" {
		t.Fatalf("corrupted complete line unexpectedly accepted: (%q, %v)", gotID, err)
	}
	after, err := os.ReadFile(corruptPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != corruptRaw {
		t.Fatalf("corrupted file was mutated: got %q, want %q", string(after), corruptRaw)
	}
}

func TestLegacySessionFileAndWorkDirCompatibility(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origCurrentStorage, origLegacyStorage := currentStorageRoot, legacyStorageRoot
	origCurrentTemp, origLegacyTemp := currentRuntimeTempRoot, legacyRuntimeTempRoot
	t.Cleanup(func() {
		currentStorageRoot, legacyStorageRoot = origCurrentStorage, origLegacyStorage
		currentRuntimeTempRoot, legacyRuntimeTempRoot = origCurrentTemp, origLegacyTemp
	})
	currentStorageRoot = filepath.Join(base, "mnt-kikonow")
	legacyStorageRoot = filepath.Join(base, "mnt-kikoteam")
	currentRuntimeTempRoot = filepath.Join(base, "tmp-kikonow")
	legacyRuntimeTempRoot = filepath.Join(base, "tmp-kikoteam")

	piDir := filepath.Join(currentStorageRoot, "workspaces", "ws-1", "sessions", "sid-1", "pi")
	sessionsDir := filepath.Join(piDir, "sessions")
	if err := os.MkdirAll(sessionsDir, 0700); err != nil {
		t.Fatal(err)
	}
	legacyCwd := filepath.Join(legacyRuntimeTempRoot, "sid-1", "work")
	historyFile := filepath.Join(sessionsDir, "0123456789abcdef0123456789abcdef.jsonl")
	header := `{"type":"session","id":"native-1","cwd":"` + legacyCwd + `"}` + "\n"
	if err := os.WriteFile(historyFile, []byte(header), 0600); err != nil {
		t.Fatal(err)
	}

	// Legacy session.json pointing at /mnt/kikoteam/... resolves within current directory.
	legacyStored := filepath.Join(legacyStorageRoot, "workspaces", "ws-1", "sessions", "sid-1", "pi", "sessions", filepath.Base(historyFile))
	if err := saveSession(piDir, sessionRecord{ID: "native-1", NativeID: "native-1", File: legacyStored}); err != nil {
		t.Fatal(err)
	}
	rec, err := loadSession(piDir, "native-1")
	if err != nil {
		t.Fatalf("loadSession failed for legacy storage path: %v", err)
	}
	if rec.File != historyFile || rec.cwd != legacyCwd {
		t.Fatalf("unexpected record: %+v", rec)
	}

	// Foreign legacy sessionFile for another session must be rejected.
	foreignStored := filepath.Join(legacyStorageRoot, "workspaces", "ws-1", "sessions", "sid-2", "pi", "sessions", filepath.Base(historyFile))
	if err := saveSession(piDir, sessionRecord{ID: "native-1", NativeID: "native-1", File: foreignStored}); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSession(piDir, "native-1"); err == nil {
		t.Fatal("foreign legacy sessionFile was accepted")
	}

	// Matching legacy cwd is recreated with 0700 permissions and returned as workDir.
	currentRuntime := filepath.Join(currentRuntimeTempRoot, "sid-1")
	gotWork, err := prepareWorkDirectory(currentRuntime, legacyCwd)
	if err != nil {
		t.Fatalf("prepareWorkDirectory failed: %v", err)
	}
	if gotWork != legacyCwd {
		t.Fatalf("workDir = %q, want %q", gotWork, legacyCwd)
	}
	info, err := os.Lstat(legacyCwd)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatalf("unexpected legacy work dir state: info=%v err=%v", info, err)
	}

	// Unrelated recorded cwd must NOT be created; fallback stays on current workDir.
	unrelatedCwd := filepath.Join(legacyRuntimeTempRoot, "sid-other", "work")
	gotWork, err = prepareWorkDirectory(currentRuntime, unrelatedCwd)
	if err != nil {
		t.Fatalf("prepareWorkDirectory unrelated failed: %v", err)
	}
	if gotWork != filepath.Join(currentRuntime, "work") {
		t.Fatalf("unrelated cwd workDir = %q, want current work dir", gotWork)
	}
	if _, err := os.Lstat(unrelatedCwd); !os.IsNotExist(err) {
		t.Fatalf("unrelated legacy cwd should not have been created: err=%v", err)
	}

	// Symlinked legacy session dir must fail closed.
	symlinkSession := filepath.Join(legacyRuntimeTempRoot, "sid-link")
	if err := os.Symlink(base, symlinkSession); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareWorkDirectory(filepath.Join(currentRuntimeTempRoot, "sid-link"), filepath.Join(symlinkSession, "work")); err == nil {
		t.Fatal("symlinked legacy work dir was accepted")
	}
}
