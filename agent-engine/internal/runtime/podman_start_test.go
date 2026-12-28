package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikonow/contracts/environment"
)

func TestPodmanEarlyExitFencesOnlyFailedBoot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	v := environment.Descriptor{ID: NewID(), EngineID: NewID(), Mode: environment.Podman, Generation: 1, Lifecycle: "active", State: "preparing", ProviderID: strings.Repeat("a", 64)}
	image := strings.Repeat("b", 64)
	script := fmt.Sprintf(`#!/bin/sh
case "$1" in
container) echo '[{"ID":"%s","Image":"%s","Config":{"Labels":{"io.kikonow.environment":"%s","io.kikonow.engine":"%s","io.kikonow.generation":"1"}},"State":{"Status":"created"}}]';;
start) cat > /dev/null; echo 'error: crun: clone: Resource temporarily unavailable; token=secret-should-never-appear' >&2; exit 125;;
port) exec sleep 15;;
rm) exit 0;;
*) exit 99;;
esac
`, v.ProviderID, image, v.ID, v.EngineID)
	if err := os.WriteFile(filepath.Join(dir, "podman"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var states []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var report environment.Report
		if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
			t.Error(err)
		}
		if report.ProviderID != v.ProviderID || report.Generation != 1 {
			t.Error("wrong instance")
		}
		mu.Lock()
		states = append(states, report.State)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	var log bytes.Buffer
	s := &Sandboxes{Podman: &Podman{imageID: image}, Backend: &integration.Backend{URL: server.URL, EngineID: v.EngineID, HTTP: server.Client()}, Log: slog.New(slog.NewJSONHandler(&log, nil))}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	start := time.Now()
	_, _, err := s.forSandbox(ctx, v, s.startContainer, s.ready)
	f := launchFailure(err)
	if f == nil || f.code != resourceExhausted || f.exit != 125 || !strings.Contains(f.reason, "crun: clone") || time.Since(start) > 3*time.Second {
		t.Fatal("slow or wrong error", err)
	}
	if strings.Contains(log.String()+err.Error(), "secret-should") {
		t.Fatal("stderr leaked")
	}
	v.Generation++
	_, path, err := s.forSandbox(ctx, v, s.startContainer, s.ready)
	if path != "cooldown" || launchFailure(err) != f {
		t.Fatal(path, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(states, ",") != "preparing,start_failed" {
		t.Fatal(states)
	}
}

func TestPodmanCooldownAndToolFailure(t *testing.T) {
	for i, want := range []time.Duration{10 * time.Second, 20 * time.Second, 5 * time.Minute, 5 * time.Minute} {
		if got := startupCooldown(i + 1); got != want {
			t.Fatal(i, got)
		}
	}
	fail := classifyLaunch(context.DeadlineExceeded, "")
	phase := &chatToolPhase{ctx: t.Context(), failedStart: make(chan *launchError, 1), check: func(context.Context) error { return nil }, waitRunner: func(context.Context) (*integration.Runner, error) { return nil, fail }}
	for range 2 {
		if _, err := phase.endpoint(t.Context()); launchFailure(err) != fail {
			t.Fatal(err)
		}
	}
	if len(phase.failedStart) != 1 || (<-phase.failedStart).code != startFailed {
		t.Fatal("missing or duplicate failure")
	}
}
