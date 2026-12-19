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
