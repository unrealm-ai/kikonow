package integration

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestFetchModelContextWindowFieldPrecedenceAndValidation(t *testing.T) {
	cases := []struct {
		name string
		body string
		want *int
	}{
		{
			name: "context_length wins over all others",
			body: `{"data":[{"id":"target","context_length":1000000,"context_window":200000,"max_model_len":128000,"top_provider":{"context_length":64000},"max_input_tokens":32000,"input_token_limit":16000}]}`,
			want: intPtr(1000000),
		},
		{
			name: "context_window fallback",
			body: `{"data":[{"id":"target","context_window":256000,"max_model_len":128000}]}`,
			want: intPtr(256000),
		},
		{
			name: "max_model_len fallback",
			body: `{"data":[{"id":"target","max_model_len":131072,"top_provider":{"context_length":64000}}]}`,
			want: intPtr(131072),
		},
		{
			name: "openrouter top_provider.context_length fallback",
			body: `{"data":[{"id":"target","top_provider":{"context_length":400000},"max_input_tokens":32000}]}`,
			want: intPtr(400000),
		},
		{
			name: "max_input_tokens fallback",
			body: `{"data":[{"id":"target","max_input_tokens":200000,"input_token_limit":100000}]}`,
			want: intPtr(200000),
		},
		{
			name: "input_token_limit fallback",
			body: `{"data":[{"id":"target","input_token_limit":1048576}]}`,
			want: intPtr(1048576),
		},
		{
			name: "duplicate id skips entry without valid limit",
			body: `{"data":[{"id":"target"},{"id":"target","context_length":128000}]}`,
			want: intPtr(128000),
		},
		{
			name: "exact case sensitive match only",
			body: `{"data":[{"id":"TARGET","context_length":128000},{"id":"target-2","context_length":128000}]}`,
			want: nil,
		},
		{
			name: "rejects string float zero negative and over max",
			body: `{"data":[{"id":"target","context_length":"128000","context_window":128000.5,"max_model_len":0,"top_provider":{"context_length":-1},"max_input_tokens":10000001,"input_token_limit":null}]}`,
			want: nil,
		},
		{
			name: "accepts boundary max value",
			body: fmt.Sprintf(`{"data":[{"id":"target","context_length":%d}]}`, MaxModelContextWindow),
			want: intPtr(MaxModelContextWindow),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.RawQuery == "client_version=pi" {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if _, err := io.WriteString(w, tc.body); err != nil {
					t.Error(err)
				}
			}))
			defer s.Close()
			got := FetchModelContextWindow(t.Context(), nil, "chat_completions", s.URL+"/v1", "target", "secret")
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("got=%v want=%v", got, tc.want)
			}
		})
	}
}

func TestFetchModelContextWindowProtocolsAndHeaders(t *testing.T) {
	for _, tc := range []struct {
		protocol  string
		basePath  string
		wantPath  string
		wantQuery string
	}{
		{"chat_completions", "/v1", "/v1/models", ""},
		{"openai_responses", "/v1", "/v1/models", ""},
		{"anthropic_messages", "/v1", "/v1/models", "limit=1000"},
		{"anthropic_messages", "/gateway", "/gateway/v1/models", "limit=1000"},
	} {
		t.Run(tc.protocol+tc.basePath, func(t *testing.T) {
			var calls atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodGet || r.URL.Path != tc.wantPath || r.URL.RawQuery != tc.wantQuery {
					t.Errorf("unexpected request %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
				}
				if tc.protocol == "anthropic_messages" {
					if r.Header.Get("X-Api-Key") != "synthetic-key" || r.Header.Get("Anthropic-Version") != "2023-06-01" || r.Header.Get("Authorization") != "" {
						t.Errorf("unexpected anthropic headers: %v", r.Header)
					}
				} else {
					if r.Header.Get("Authorization") != "Bearer synthetic-key" || r.Header.Get("X-Api-Key") != "" {
						t.Errorf("unexpected openai headers: %v", r.Header)
					}
				}
				w.Header().Set("Content-Type", "application/json")
				if _, err := io.WriteString(w, `{"data":[{"id":"demo-model","context_window":262144}]}`); err != nil {
					t.Error(err)
				}
			}))
			defer s.Close()
			got := FetchModelContextWindow(t.Context(), nil, tc.protocol, s.URL+tc.basePath, "demo-model", "synthetic-key")
			if got == nil || *got != 262144 || calls.Load() != 1 {
				t.Fatalf("got=%v calls=%d", got, calls.Load())
			}
		})
	}
}

func TestFetchModelContextWindowCLIProxyFallback(t *testing.T) {
	var primaryCalls, fallbackCalls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.RawQuery == "client_version=pi" {
			fallbackCalls.Add(1)
			if _, err := io.WriteString(w, `{"models":[{"slug":"gpt-5.4","max_context_window":400000}]}`); err != nil {
				t.Error(err)
			}
			return
		}
		primaryCalls.Add(1)
		if _, err := io.WriteString(w, `{"data":[{"id":"gpt-5.4"}]}`); err != nil {
			t.Error(err)
		}
	}))
	defer s.Close()
	got := FetchModelContextWindow(t.Context(), nil, "openai_responses", s.URL+"/v1", "gpt-5.4", "")
	if got == nil || *got != 400000 || primaryCalls.Load() != 1 || fallbackCalls.Load() != 1 {
		t.Fatalf("got=%v primary=%d fallback=%d", got, primaryCalls.Load(), fallbackCalls.Load())
	}
}

func TestFetchModelContextWindowFailuresReturnNil(t *testing.T) {
	t.Run("http error does not trigger fallback", func(t *testing.T) {
		var calls atomic.Int32
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusNotFound)
		}))
		defer s.Close()
		if got := FetchModelContextWindow(t.Context(), nil, "chat_completions", s.URL+"/v1", "m", ""); got != nil || calls.Load() != 1 {
			t.Fatalf("got=%v calls=%d", got, calls.Load())
		}
	})

	t.Run("redirect is not followed", func(t *testing.T) {
		var targetCalls atomic.Int32
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			targetCalls.Add(1)
			if _, err := io.WriteString(w, `{"data":[{"id":"m","context_length":128000}]}`); err != nil {
				t.Error(err)
			}
		}))
		defer target.Close()
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL, http.StatusFound)
		}))
		defer s.Close()
		if got := FetchModelContextWindow(t.Context(), nil, "chat_completions", s.URL+"/v1", "m", ""); got != nil || targetCalls.Load() != 0 {
			t.Fatalf("got=%v targetCalls=%d", got, targetCalls.Load())
		}
	})

	t.Run("oversized response ignored", func(t *testing.T) {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if _, err := io.WriteString(w, `{"pad":"`+strings.Repeat("a", maxModelsBodyBytes+10)+`","data":[{"id":"m","context_length":128000}]}`); err != nil {
				t.Log(err)
			}
		}))
		defer s.Close()
		if got := FetchModelContextWindow(t.Context(), nil, "chat_completions", s.URL+"/v1", "m", ""); got != nil {
			t.Fatalf("expected nil for oversized response, got %d", *got)
		}
	})

	t.Run("context deadline returns nil", func(t *testing.T) {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(200 * time.Millisecond):
			}
		}))
		defer s.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Millisecond)
		defer cancel()
		if got := FetchModelContextWindow(ctx, nil, "chat_completions", s.URL+"/v1", "m", ""); got != nil {
			t.Fatalf("expected nil on timeout, got %d", *got)
		}
	})
}

func TestModelProbePopulatesAndToleratesContextWindow(t *testing.T) {
	for _, tc := range []struct {
		name         string
		modelsStatus int
		modelsBody   string
		want         *int
	}{
		{"discovered", http.StatusOK, `{"data":[{"id":"fixture","context_length":1000000}]}`, intPtr(1000000)},
		{"models endpoint fails", http.StatusInternalServerError, `internal error`, nil},
		{"models endpoint missing limit", http.StatusOK, `{"data":[{"id":"fixture"}]}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && r.URL.Path == "/v1/models" {
					if r.URL.RawQuery == "client_version=pi" {
						w.WriteHeader(http.StatusNotFound)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tc.modelsStatus)
					if _, err := io.WriteString(w, tc.modelsBody); err != nil {
						t.Error(err)
					}
					return
				}
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
					return
				}
				if strings.Contains(string(raw), "base64,") {
					w.WriteHeader(http.StatusBadRequest)
					if _, err := io.WriteString(w, `{"error":{"code":"vision_not_supported"}}`); err != nil {
						t.Error(err)
					}
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if _, err := io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"OK"}}]}`); err != nil {
					t.Error(err)
				}
			}))
			defer s.Close()
			p := ModelProber{AllowLoopbackHTTP: true}
			got, err := p.Probe(t.Context(), service.ProbeInput{Protocol: "chat_completions", Endpoint: s.URL, ModelID: "fixture", APIKey: "synthetic"})
			if err != nil || got.Text.Status != "passed" {
				t.Fatalf("probe failed: %+v %v", got, err)
			}
			if (got.ContextWindow == nil) != (tc.want == nil) || (got.ContextWindow != nil && *got.ContextWindow != *tc.want) {
				t.Fatalf("context_window=%v want=%v", got.ContextWindow, tc.want)
			}
		})
	}
}

func intPtr(v int) *int { return &v }
