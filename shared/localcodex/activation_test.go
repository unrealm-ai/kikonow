package localcodex

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func testActivationDirs(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	conn, wake := filepath.Join(root, "connection"), filepath.Join(root, "activation")
	for _, dir := range []string{conn, wake, filepath.Join(wake, "enabled")} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	return conn, wake
}

func testReadyConnection(t *testing.T) Connection {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" || r.Header.Get("Authorization") != "" {
			t.Error("expected a fixed, credential-free readiness check")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	return Connection{Address: "ws" + strings.TrimPrefix(server.URL, "http"), Token: "fixture"}
}

func writeTestOffer(t *testing.T, dir, name string, c Connection) {
	t.Helper()
	stage := filepath.Join(dir, name+".tmp")
	if err := os.WriteFile(stage, []byte(AddressEnv+"="+c.Address+"\n"+TokenEnv+"="+c.Token+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(stage, filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}

func TestAutomaticHostStartAndVerifiedRecovery(t *testing.T) {
	for _, tc := range []struct {
		label      string
		verified   bool
		priorMark  string
		resultMark string
		wantErr    error
	}{
		{label: "model test"},
		{label: "previously verified employee", verified: true},
		{label: "CLI installed after a failed attempt", priorMark: "cli-missing"},
		{label: "CLI still missing after retry", priorMark: "cli-missing", resultMark: "cli-missing", wantErr: ErrCLIMissing},
		{label: "CLI upgraded after incompatible attempt", priorMark: "cli-incompatible"},
		{label: "CLI still incompatible after retry", priorMark: "cli-incompatible", resultMark: "cli-incompatible", wantErr: ErrCLIIncompatible},
	} {
		t.Run(tc.label, func(t *testing.T) {
			dir, wake := testActivationDirs(t)
			c := testReadyConnection(t)
			if tc.verified {
				writeTestOffer(t, dir, ActiveFile, c)
			}
			prior := ""
			if tc.priorMark != "" {
				prior = filepath.Join(wake, tc.priorMark)
				if err := os.Mkdir(prior, 0700); err != nil {
					t.Fatal(err)
				}
			}
			var wg sync.WaitGroup
			for range 5 {
				wg.Go(func() {
					actual, err := AwaitConnection(t.Context(), dir, wake, tc.verified)
					if !errors.Is(err, tc.wantErr) || tc.wantErr == nil && actual != c {
						t.Errorf("automatic connection: %v", err)
					}
				})
			}
			t.Cleanup(wg.Wait)
			request := filepath.Join(wake, "requested")
			deadline := time.Now().Add(3 * time.Second)
			for {
				info, err := os.Lstat(request)
				if err == nil {
					if info.Size() != 0 || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
						t.Fatal("unsafe wake file")
					}
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("request was not deposited")
				}
				time.Sleep(10 * time.Millisecond)
			}
			if prior != "" {
				// Leave the old result in place while the request is queued and then consumed.
				starting := filepath.Join(wake, "starting")
				time.Sleep(250 * time.Millisecond)
				if err := os.Mkdir(starting, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(request); err != nil {
					t.Fatal(err)
				}
				time.Sleep(250 * time.Millisecond)
				for _, path := range []string{prior, starting} {
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				}
			}
			if tc.resultMark != "" {
				if err := os.Mkdir(filepath.Join(wake, tc.resultMark), 0700); err != nil {
					t.Fatal(err)
				}
			} else {
				writeTestOffer(t, dir, OfferedFile, c)
			}
			wg.Wait()
			if !tc.verified {
				if _, err := Active(dir); !errors.Is(err, ErrUnavailable) {
					t.Fatal("waiting for the host must not verify/activate an offer")
				}
			}
		})
	}
}

func TestHostWakeWillNotUseUnverifiedOrChangedConnection(t *testing.T) {
	dir, wake := testActivationDirs(t)
	c := testReadyConnection(t)
	if _, err := AwaitConnection(t.Context(), dir, wake, true); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no previous authorization: %v", err)
	}
	writeTestOffer(t, dir, ActiveFile, c)
	c.Token = "different"
	writeTestOffer(t, dir, OfferedFile, c)
	if _, err := AwaitConnection(t.Context(), dir, wake, true); !errors.Is(err, ErrInvalid) {
		t.Fatalf("changed offer: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(wake, "requested")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unauthorized engine request woke the host: %v", err)
	}
}

func TestHostWakeReturnsActionablePrerequisiteWithoutStarting(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
	}{
		{"login-required", ErrLoginRequired}, {"auth-not-shareable", ErrAuthNotShareable}, {"failed", ErrStartFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, wake := testActivationDirs(t)
			if err := os.Mkdir(filepath.Join(wake, tc.name), 0700); err != nil {
				t.Fatal(err)
			}
			if _, err := AwaitConnection(t.Context(), dir, wake, false); !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
			if _, err := os.Stat(filepath.Join(wake, "requested")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("must not keep retrying a known prerequisite: %v", err)
			}
		})
	}
}
