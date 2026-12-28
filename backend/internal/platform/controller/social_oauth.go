package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func (s *Server) socialOAuthRoutes(m *http.ServeMux) {
	if s.SocialOAuth == nil {
		return
	}
	m.HandleFunc("POST /api/v1/auth/oauth/{provider}/start", s.wrap("POST /api/v1/auth/oauth/{provider}/start", s.startSocialOAuth))
	m.HandleFunc("POST /api/v1/auth/oauth/{provider}/complete", s.wrap("POST /api/v1/auth/oauth/{provider}/complete", s.completeSocialOAuth))
	m.HandleFunc("GET /api/v1/me/oauth-identities", s.wrap("GET /api/v1/me/oauth-identities", s.mySocialBindings))
	m.HandleFunc("DELETE /api/v1/me/oauth-identities/{provider}", s.wrap("DELETE /api/v1/me/oauth-identities/{provider}", s.unbindMySocial))
	m.HandleFunc("GET /api/v1/auth/callbacks/google", s.socialOAuthCallback(service.OAuthProviderGoogle))
	m.HandleFunc("GET /api/v1/auth/callbacks/github", s.socialOAuthCallback(service.OAuthProviderGitHub))
}

func (s *Server) startSocialOAuth(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	provider := strings.ToLower(strings.TrimSpace(r.PathValue("provider")))
	var body struct {
		Purpose      string `json:"purpose"`
		ReferralCode string `json:"referral_code"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := decode(r, &body); err != nil {
			return nil, 0, err
		}
	}
	actorID := ""
	sessionToken := ""
	if strings.TrimSpace(body.Purpose) == service.OAuthPurposeBind {
		actor, err := s.actor(r)
		if err != nil {
			return nil, 0, err
		}
		actorID = actor.ID
		sessionToken = token(r)
	}
	out, err := s.SocialOAuth.Start(r.Context(), provider, body.Purpose, actorID, sessionToken, body.ReferralCode, s.source(r))
	if err != nil {
		return nil, 0, err
	}
	return out, http.StatusCreated, nil
}

func (s *Server) completeSocialOAuth(w http.ResponseWriter, r *http.Request) (any, int, error) {
	provider := strings.ToLower(strings.TrimSpace(r.PathValue("provider")))
	var body struct {
		AttemptID          string `json:"attempt_id"`
		AttemptSecret      string `json:"attempt_secret"`
		AgreementsAccepted bool   `json:"agreements_accepted"`
	}
	if err := decode(r, &body); err != nil {
		return nil, 0, err
	}
	actorID := ""
	sessionToken := token(r)
	if sessionToken != "" && s.Auth != nil {
		if actor, err := s.Auth.Me(r.Context(), sessionToken); err == nil {
			actorID = actor.ID
		}
	}
	out, err := s.SocialOAuth.Complete(r.Context(), provider, body.AttemptID, body.AttemptSecret, actorID, sessionToken, body.AgreementsAccepted, s.source(r))
	if err != nil {
		return nil, 0, err
	}
	if out.Status == "pending" {
		return out, http.StatusAccepted, nil
	}
	if out.SessionToken != "" {
		s.cookie(w, r, out.SessionToken)
		if out.User != nil && out.User.IsPlatformAdmin && out.IsNewUser != nil && *out.IsNewUser && s.Logger != nil {
			s.Logger.InfoContext(r.Context(), "Initial platform administrator initialized on first OAuth registration", "event", "account.platform_admin_bootstrapped", "trace_id", w.Header().Get("X-Request-ID"), "account_id", out.User.ID, "provider", provider)
		}
	}
	return out, http.StatusOK, nil
}

func (s *Server) mySocialBindings(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	out, err := s.SocialOAuth.Bindings(r.Context(), actor.ID)
	return out, http.StatusOK, err
}

func (s *Server) unbindMySocial(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	provider := strings.ToLower(strings.TrimSpace(r.PathValue("provider")))
	if err = s.SocialOAuth.Unbind(r.Context(), provider, actor.ID); err != nil {
		return nil, 0, err
	}
	return nil, http.StatusNoContent, nil
}

func (s *Server) socialOAuthCallback(provider string) http.HandlerFunc {
	route := "GET /api/v1/auth/callbacks/" + provider
	label := "Google"
	if provider == service.OAuthProviderGitHub {
		label = "GitHub"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		traceID := service.NewID()
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()

		q := r.URL.Query()
		result := s.SocialOAuth.HandleCallback(ctx, provider, q.Get("state"), q.Get("code"), q.Get("error"))

		nonce := cspNonce()
		w.Header().Set("X-Request-ID", traceID)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", fmt.Sprintf("default-src 'none'; style-src 'nonce-%s'; script-src 'nonce-%s'; frame-ancestors 'none'", nonce, nonce))
		w.WriteHeader(http.StatusOK)

		returnPath := "/login"
		if result.Purpose == service.OAuthPurposeBind {
			returnPath = "/"
		}
		targetParams := url.Values{}
		targetParams.Set("oauth_provider", provider)
		if result.AttemptID != "" {
			targetParams.Set("oauth_attempt", result.AttemptID)
		} else if result.ErrorCode != "" {
			targetParams.Set("oauth_error", result.ErrorCode)
		}
		if result.Purpose == service.OAuthPurposeBind {
			targetParams.Set("oauth_purpose", service.OAuthPurposeBind)
		}
		redirectTarget := returnPath + "?" + targetParams.Encode()

		payload, err := json.Marshal(map[string]any{
			"type":       "kiko:oauth-auth-callback",
			"provider":   provider,
			"purpose":    result.Purpose,
			"attempt_id": result.AttemptID,
			"ok":         result.OK,
			"error_code": result.ErrorCode,
			"redirect":   redirectTarget,
		})
		if err != nil {
			payload = []byte(`{"type":"kiko:oauth-auth-callback","ok":false,"redirect":"/login"}`)
		}

		title := label + " 授权已确认"
		subtitle := "正在返回 KIKO 完成登录，请稍候..."
		if result.Purpose == service.OAuthPurposeBind {
			subtitle = "正在返回 KIKO 完成账号绑定，请稍候..."
		}
		badgeClass := "ok"
		badgeSymbol := "&#10003;"
		if !result.OK {
			title = label + " 授权未完成"
			subtitle = result.ErrorMessage
			if subtitle == "" {
				subtitle = "请返回 KIKO 后重试"
			}
			badgeClass = "err"
			badgeSymbol = "!"
		}

		page := fmt.Sprintf(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title><style nonce="%s">body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Microsoft YaHei",sans-serif;background:#fff;color:#141716;padding:20px;box-sizing:border-box;text-align:center}.box{max-width:300px;display:flex;flex-direction:column;align-items:center;gap:10px}.badge{width:44px;height:44px;border-radius:50%%;display:inline-flex;align-items:center;justify-content:center;font-size:22px;font-weight:700}.ok{background:#e8f8f1;color:#0f9a6e}.err{background:#fdeeee;color:#c93535}h1{margin:0;font-size:16px;font-weight:600}p{margin:0;font-size:13px;line-height:1.5;color:#5c6661}a{margin-top:6px;font-size:13px;color:#0f9a6e;text-decoration:none}</style></head><body><div class="box"><span class="badge %s" aria-hidden="true">%s</span><h1>%s</h1><p>%s</p><a id="back" href="%s">返回 KIKO</a></div><script nonce="%s">(function(){var d=%s;if(window.opener&&window.opener!==window){try{window.opener.postMessage(d,window.location.origin);window.close();return;}catch(e){}}window.location.replace(d.redirect||"/login");})();</script></body></html>`,
			html.EscapeString(title),
			nonce,
			badgeClass,
			badgeSymbol,
			html.EscapeString(title),
			html.EscapeString(subtitle),
			html.EscapeString(redirectTarget),
			nonce,
			string(payload),
		)
		//nolint:errcheck // Browser may close callback bridge window.
		_, _ = w.Write([]byte(page))

		if s.Logger != nil {
			level := slog.LevelInfo
			if !result.OK && result.ErrorCode != "oauth_auth_cancelled" {
				level = slog.LevelWarn
			}
			s.Logger.Log(ctx, level, "Social OAuth callback handled", "event", "http.request", "trace_id", traceID, "route", route, "provider", provider, "status", http.StatusOK, "error_code", result.ErrorCode, "duration_ms", time.Since(start).Milliseconds())
		}
	}
}
