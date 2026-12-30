package channel

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestFeishuPermissionPollStopsWhenNoCheckIsDue(t *testing.T) {
	var calls atomic.Int32
	token := strings.Repeat("x", 32)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/internal/v1/feishu-permission-checks/run-next", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("missing Hub authorization")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if _, err := fmt.Fprintf(w, `{"checked":%t}`, calls.Add(1) == 1); err != nil {
			t.Error(err)
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	backend, err := NewBackend(server.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.checkFeishuPermissions(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("sent %d calls, want two", got)
	}
}
