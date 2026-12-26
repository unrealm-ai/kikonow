package controller

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func (s *Server) wechatAuthRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/v1/me/email-codes", s.wrap("POST /api/v1/me/email-codes", s.bindEmailCode))
	m.HandleFunc("POST /api/v1/me/email", s.wrap("POST /api/v1/me/email", s.bindEmail))
	if s.WechatAuth == nil {
		return
	}
	m.HandleFunc("POST /api/v1/auth/wechat/start", s.wrap("POST /api/v1/auth/wechat/start", s.startWechatAuth))
	m.HandleFunc("POST /api/v1/auth/wechat/complete", s.wrap("POST /api/v1/auth/wechat/complete", s.completeWechatAuth))
	m.HandleFunc("GET /api/v1/me/wechat", s.wrap("GET /api/v1/me/wechat", s.myWechatBinding))
	m.HandleFunc("DELETE /api/v1/me/wechat", s.wrap("DELETE /api/v1/me/wechat", s.unbindMyWechat))
	m.HandleFunc("GET /api/v1/auth/callbacks/wechat", s.wechatAuthCallback)
}

func (s *Server) startWechatAuth(_ http.ResponseWriter, r *http.Request) (any, int, error) {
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
	if strings.TrimSpace(body.Purpose) == service.WechatPurposeBind {
		actor, err := s.actor(r)
		if err != nil {
			return nil, 0, err
		}
		actorID = actor.ID
		sessionToken = token(r)
	}
	out, err := s.WechatAuth.Start(r.Context(), body.Purpose, actorID, sessionToken, body.ReferralCode, s.source(r))
	if err != nil {
		return nil, 0, err
	}
	return out, http.StatusCreated, nil
}

func (s *Server) completeWechatAuth(w http.ResponseWriter, r *http.Request) (any, int, error) {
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
	out, err := s.WechatAuth.Complete(r.Context(), body.AttemptID, body.AttemptSecret, actorID, sessionToken, body.AgreementsAccepted, s.source(r))
	if err != nil {
		return nil, 0, err
	}
	if out.Status == "pending" {
		return out, http.StatusAccepted, nil
	}
	if out.SessionToken != "" {
		s.cookie(w, r, out.SessionToken)
		if out.User != nil && out.User.IsPlatformAdmin && out.IsNewUser != nil && *out.IsNewUser && s.Logger != nil {
			s.Logger.InfoContext(r.Context(), "Initial platform administrator initialized on first WeChat registration", "event", "account.platform_admin_bootstrapped", "trace_id", w.Header().Get("X-Request-ID"), "account_id", out.User.ID)
		}
	}
	return out, http.StatusOK, nil
}

func (s *Server) myWechatBinding(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	out, err := s.WechatAuth.BindingStatus(r.Context(), actor.ID)
	return out, http.StatusOK, err
}

func (s *Server) unbindMyWechat(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	if err = s.WechatAuth.Unbind(r.Context(), actor.ID); err != nil {
		return nil, 0, err
	}
	return nil, http.StatusNoContent, nil
}

func (s *Server) bindEmailCode(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	var body struct {
		Email string `json:"email"`
	}
	if err = decode(r, &body); err != nil {
		return nil, 0, err
	}
	out, err := s.Auth.RequestBindEmailCode(r.Context(), actor.ID, body.Email, s.source(r))
	return out, http.StatusOK, err
}

func (s *Server) bindEmail(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	var body struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		Code        string `json:"code"`
		ChallengeID string `json:"challenge_id"`
	}
	if err = decode(r, &body); err != nil {
		return nil, 0, err
	}
	updated, err := s.Auth.BindEmail(r.Context(), actor.ID, body.Email, body.Password, body.Code, body.ChallengeID, s.source(r))
	if err != nil {
		return nil, 0, err
	}
	return map[string]any{"user": updated}, http.StatusOK, nil
}

func (s *Server) wechatAuthCallback(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	traceID := service.NewID()
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	q := r.URL.Query()
	result := s.WechatAuth.HandleCallback(ctx, q.Get("state"), q.Get("code"))

	nonce := cspNonce()
	w.Header().Set("X-Request-ID", traceID)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", fmt.Sprintf("default-src 'none'; style-src 'nonce-%s'; script-src 'nonce-%s'; frame-ancestors 'self'", nonce, nonce))
	w.WriteHeader(http.StatusOK)

	payload, err := json.Marshal(map[string]any{
		"type":       "kiko:wechat-auth-callback",
		"attempt_id": result.AttemptID,
		"ok":         result.OK,
		"error_code": result.ErrorCode,
	})
	if err != nil {
		payload = []byte(`{"type":"kiko:wechat-auth-callback","ok":false}`)
	}
	title := "微信授权已确认"
	subtitle := "正在完成登录，请稍候..."
	badgeClass := "ok"
	badgeSymbol := "&#10003;"
	if !result.OK {
		title = "微信授权未完成"
		subtitle = result.ErrorMessage
		if subtitle == "" {
			subtitle = "请返回登录页刷新二维码后重试"
		}
		badgeClass = "err"
		badgeSymbol = "!"
	}
	fallbackHref := "/login"
	if result.AttemptID != "" {
		fallbackHref = "/login?wechat_attempt=" + html.EscapeString(result.AttemptID)
	}
	page := fmt.Sprintf(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title><style nonce="%s">body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Microsoft YaHei",sans-serif;background:#fff;color:#141716;padding:20px;box-sizing:border-box;text-align:center}.box{max-width:260px;display:flex;flex-direction:column;align-items:center;gap:10px}.badge{width:44px;height:44px;border-radius:50%%;display:inline-flex;align-items:center;justify-content:center;font-size:22px;font-weight:700}.ok{background:#e8f8f1;color:#0f9a6e}.err{background:#fdeeee;color:#c93535}h1{margin:0;font-size:16px;font-weight:600}p{margin:0;font-size:13px;line-height:1.5;color:#5c6661}a{margin-top:6px;font-size:13px;color:#0f9a6e;text-decoration:none}</style></head><body><div class="box"><span class="badge %s" aria-hidden="true">%s</span><h1>%s</h1><p>%s</p><a id="back" href="%s">返回 KIKO</a></div><script nonce="%s">(function(){var d=%s;if(window.parent&&window.parent!==window){try{window.parent.postMessage(d,window.location.origin);return;}catch(e){}}if(d.attempt_id){window.location.replace("/login?wechat_attempt="+encodeURIComponent(d.attempt_id));}})();</script></body></html>`,
		html.EscapeString(title),
		nonce,
		badgeClass,
		badgeSymbol,
		html.EscapeString(title),
		html.EscapeString(subtitle),
		fallbackHref,
		nonce,
		string(payload),
	)
	//nolint:errcheck // Browser may close callback bridge frame.
	_, _ = w.Write([]byte(page))

	if s.Logger != nil {
		level := slog.LevelInfo
		if !result.OK && result.ErrorCode != "wechat_auth_cancelled" {
			level = slog.LevelWarn
		}
		s.Logger.Log(ctx, level, "WeChat OAuth callback handled", "event", "http.request", "trace_id", traceID, "route", "GET /api/v1/auth/callbacks/wechat", "status", http.StatusOK, "error_code", result.ErrorCode, "duration_ms", time.Since(start).Milliseconds())
	}
}

func cspNonce() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return base64.RawStdEncoding.EncodeToString(b[:])
}
