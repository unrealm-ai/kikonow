package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReportUsageCoverage(t *testing.T) {
	v := NewReportUsage("turn")
	v.Add(nil)
	if v.Input != nil || v.State != "unavailable" {
		t.Fatal("missing counters reported as zero")
	}
	row := []byte(`{"input_tokens":12,"output_tokens":3,"cache_read_tokens":4,"cache_write_tokens":2}`)
	v.Add(row)
	v.Add(row)
	if v.State != "partial" || *v.Input != 24 || *v.Output != 6 || *v.CacheRead != 8 || *v.CacheWrite != 4 {
		t.Fatalf("bad partial totals %+v", v)
	}
	now := time.Now()
	later := now.Add(30 * time.Millisecond)
	if ElapsedMillis(nil, &now) != nil || ElapsedMillis(&later, &now) != nil || *ElapsedMillis(&now, &later) != 30 {
		t.Fatal("invalid duration")
	}
}
func TestOutputFileBoundaries(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "p"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "p", name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("ok.json", []byte("{}"))
	data, err := readOutput(root, "p", "ok.json")
	if err != nil || string(data) != "{}" {
		t.Fatalf("output %v", err)
	}
	check := func(base, name, code string) {
		t.Helper()
		_, err := readOutput(root, base, name)
		if failure, ok := errors.AsType[*Error](err); !ok || failure.Code != code {
			t.Fatalf("%s: %v", name, err)
		}
	}
	check("p", "notyet.txt", "output_missing")
	check("missing", "notyet.txt", "storage_unavailable")
	for _, bad := range []string{"../secret.txt", ".env", "a/b.json", "/absolute.txt", "x.log", "x\\y.txt"} {
		check("p", bad, "invalid_argument")
	}
	write("huge.txt", make([]byte, outputLimit+1))
	check("p", "huge.txt", "output_too_large")
	if err = os.Symlink("ok.json", filepath.Join(root, "p", "link.json")); err != nil {
		t.Fatal(err)
	}
	check("p", "link.json", "output_unavailable")
	if err = os.Link(filepath.Join(root, "p", "ok.json"), filepath.Join(root, "p", "alias.txt")); err != nil {
		t.Fatal(err)
	}
	check("p", "alias.txt", "output_unavailable")
}

type reportFixture struct {
	Store
	reportStore
	scope OutputScope
	calls int
}

func (f *reportFixture) OutputScope(context.Context, string, string, string) (OutputScope, error) {
	f.calls++
	v := f.scope
	if f.calls == 2 {
		v.Turn = "changed"
	}
	return v, nil
}
func (f *reportFixture) PublishedArtifacts(context.Context, string, string, string, time.Time, string, int) ([]PublishedArtifact, error) {
	return []PublishedArtifact{{Artifact: Artifact{ID: NewID()}, Created: time.Now()}, {}}, nil
}

func TestReportOwnershipAndCursor(t *testing.T) {
	w, a, id := NewID(), NewID(), NewID()
	f := &reportFixture{scope: OutputScope{Conversation: NewID(), Agent: NewID(), Turn: NewID()}}
	s := Service{Store: f, ProjectRoot: t.TempDir(), CursorSecret: make([]byte, 32)}
	ctx := context.Background()
	if _, err := s.SessionOutput(ctx, w, a, id, "x.json"); err == nil || f.calls != 0 {
		t.Fatal("output must default off")
	}
	s.OutputScope = w + "/" + NewID()
	if _, err := s.SessionOutput(ctx, w, a, id, "x.json"); err == nil || f.calls != 1 {
		t.Fatal("wrong agent allowed")
	}
	f.calls = 0
	s.OutputScope = w + "/" + f.scope.Agent
	{
		_, err := s.SessionOutput(ctx, w, a, id, "x.json")
		if failure, ok := errors.AsType[*Error](err); !ok || failure.Code != "output_busy" {
			t.Fatal("changed scope was accepted")
		}
	}
	page, err := s.SessionArtifacts(ctx, w, a, id, "", 1)
	if err != nil || len(page.Items) != 1 || page.NextCursor == nil {
		t.Fatalf("unexpected page %v", err)
	}
	if _, err = s.SessionArtifacts(ctx, w, NewID(), id, *page.NextCursor, 1); err == nil {
		t.Fatal("cursor crossed identities")
	}
}
