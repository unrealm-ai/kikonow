package integration

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTypedClientsDiscardPartialResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("missing credentials")
		}
		if _, err := io.WriteString(w, `{"verified":true,"active":"invalid"}`); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	backend := &Backend{URL: server.URL, Token: "test", HTTP: server.Client()}
	runner := &Runner{URL: server.URL, Token: "test", HTTP: server.Client()}
	if got, err := backend.callJSON[Activity](t.Context(), http.MethodGet, "/state", nil); err == nil || got.Verified {
		t.Fatalf("backend returned partial result %+v, %v", got, err)
	}
	if got, err := runner.State(t.Context(), "test"); err == nil || got.Verified {
		t.Fatalf("runner returned partial result %+v, %v", got, err)
	}
}
