package channel

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestJSONDiscardsPartialResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("missing credentials")
		}
		if _, err := io.WriteString(w, `{"id":"partial","status":42}`); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	backend := &Backend{URL: server.URL, Token: "test", HTTP: server.Client()}
	got, err := backend.requestJSON[inboundReceipt](t.Context(), http.MethodPost, "/api/internal/v1/channel-inbox", Inbound{})
	if !errors.Is(err, backendInvalidResponse) || got.ID != "" {
		t.Fatalf("partial result %+v, %v", got, err)
	}
}
