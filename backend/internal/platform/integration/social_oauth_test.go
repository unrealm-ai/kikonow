package integration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func writeSocialTestJSON(t *testing.T, w http.ResponseWriter, payload any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		t.Errorf("encode test json: %v", err)
	}
}

func TestGoogleOAuthClientExchangeAndSanitization(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if err := r.ParseForm(); err != nil {
				http.Error(w, "bad form", http.StatusBadRequest)
				return
			}
			if r.Form.Get("code") == "expired" {
				w.WriteHeader(http.StatusBadRequest)
				writeSocialTestJSON(t, w, map[string]any{"error": "invalid_grant"})
				return
			}
			if r.Form.Get("code_verifier") != "pkce-verifier-xyz" || r.Form.Get("redirect_uri") != "https://kiko.example/api/v1/auth/callbacks/google" {
				w.WriteHeader(http.StatusBadRequest)
				writeSocialTestJSON(t, w, map[string]any{"error": "invalid_request"})
				return
			}
			writeSocialTestJSON(t, w, map[string]any{"access_token": "google-tok-1", "token_type": "Bearer"})
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer google-tok-1" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			writeSocialTestJSON(t, w, map[string]any{
				"sub":            "google-sub-123",
				"name":           "Alice\nSmith",
				"email":          "Alice@Gmail.com",
				"email_verified": true,
				"picture":        "http://lh3.googleusercontent.com/a/photo",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &GoogleOAuthClient{
		HTTP:        srv.Client(),
		TokenURL:    srv.URL + "/token",
		UserInfoURL: srv.URL + "/userinfo",
	}
	profile, err := client.ExchangeCode(context.Background(), "cid", "csec", "ok-code", "https://kiko.example/api/v1/auth/callbacks/google", "pkce-verifier-xyz")
	if err != nil {
		t.Fatalf("ExchangeCode failed: %v", err)
	}
	if profile.ProviderUserID != "google-sub-123" || profile.Email != "alice@gmail.com" || !profile.EmailVerified || profile.DisplayName != "AliceSmith" || profile.AvatarURL != "https://lh3.googleusercontent.com/a/photo" {
		t.Fatalf("unexpected profile: %+v", profile)
	}

	_, err = client.ExchangeCode(context.Background(), "cid", "csec", "expired", "https://kiko.example/api/v1/auth/callbacks/google", "pkce-verifier-xyz")
	if svcErr, ok := errors.AsType[*service.Error](err); !ok || svcErr.Code != "oauth_code_invalid" || svcErr.Status != 400 {
		t.Fatalf("expected oauth_code_invalid 400, got %v", err)
	}
}

func TestGitHubAuthOAuthClientExchangeFiltersVerifiedEmails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			http.Error(w, "missing ua", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/login/oauth/access_token":
			if r.Header.Get("Accept") != "application/json" {
				http.Error(w, "missing accept", http.StatusBadRequest)
				return
			}
			if err := r.ParseForm(); err != nil {
				http.Error(w, "bad form", http.StatusBadRequest)
				return
			}
			if r.Form.Get("code") == "bad-secret" {
				writeSocialTestJSON(t, w, map[string]any{"error": "incorrect_client_credentials"})
				return
			}
			writeSocialTestJSON(t, w, map[string]any{"access_token": "gh-tok-" + r.Form.Get("code"), "token_type": "bearer"})
		case "/user":
			switch r.Header.Get("Authorization") {
			case "Bearer gh-tok-normal":
				writeSocialTestJSON(t, w, map[string]any{
					"id":         42001,
					"login":      "octocat",
					"name":       "The Octocat",
					"avatar_url": "https://avatars.githubusercontent.com/u/42001?v=4",
				})
			case "Bearer gh-tok-noreply":
				writeSocialTestJSON(t, w, map[string]any{
					"id":         42002,
					"login":      "ghostdev",
					"name":       "",
					"avatar_url": "https://evil.example/avatar.png",
				})
			default:
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			}
		case "/user/emails":
			switch r.Header.Get("Authorization") {
			case "Bearer gh-tok-normal":
				writeSocialTestJSON(t, w, []map[string]any{
					{"email": "42001+octocat@users.noreply.github.com", "primary": true, "verified": true},
					{"email": "unverified@example.test", "primary": false, "verified": false},
					{"email": "Octo@Example.Test", "primary": false, "verified": true},
				})
			case "Bearer gh-tok-noreply":
				writeSocialTestJSON(t, w, []map[string]any{
					{"email": "42002+ghostdev@users.noreply.github.com", "primary": true, "verified": true},
					{"email": "unverified@example.test", "primary": false, "verified": false},
				})
			default:
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &GitHubAuthOAuthClient{
		HTTP:     srv.Client(),
		TokenURL: srv.URL + "/login/oauth/access_token",
		APIBase:  srv.URL,
	}

	p1, err := client.ExchangeCode(context.Background(), "cid", "csec", "normal", "https://kiko.example/api/v1/auth/callbacks/github", "")
	if err != nil {
		t.Fatalf("normal exchange failed: %v", err)
	}
	if p1.ProviderUserID != "42001" || p1.Login != "octocat" || p1.DisplayName != "The Octocat" || p1.Email != "octo@example.test" || !p1.EmailVerified || p1.AvatarURL != "https://avatars.githubusercontent.com/u/42001?v=4" {
		t.Fatalf("unexpected normal profile: %+v", p1)
	}

	p2, err := client.ExchangeCode(context.Background(), "cid", "csec", "noreply", "https://kiko.example/api/v1/auth/callbacks/github", "")
	if err != nil {
		t.Fatalf("noreply exchange failed: %v", err)
	}
	if p2.ProviderUserID != "42002" || p2.Email != "" || p2.EmailVerified || p2.AvatarURL != "" {
		t.Fatalf("expected empty email & sanitized avatar for noreply/evil host: %+v", p2)
	}

	_, err = client.ExchangeCode(context.Background(), "cid", "csec", "bad-secret", "https://kiko.example/api/v1/auth/callbacks/github", "")
	if svcErr, ok := errors.AsType[*service.Error](err); !ok || svcErr.Code != "oauth_app_invalid" || svcErr.Status != 502 {
		t.Fatalf("expected oauth_app_invalid 502, got %v", err)
	}
}
