package controller

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/feishucli"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/integration"
	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type feishuCLIGrant struct {
	Identity service.DelegationIdentity `json:"identity"`
	Binding  platform.FeishuCLIBinding  `json:"binding"`
	Until    int64                      `json:"until"`
}

func encodeFeishuGrant(secret string, grant feishuCLIGrant) string {
	data, err := json.Marshal(grant)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(data) + "." + feishuGrantSignature(secret, data)
}

func feishuGrantSignature(secret string, data []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("runner-feishu-cli:v1:"))
	mac.Write(data)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func decodeFeishuGrant(secret, raw string, now time.Time) (feishuCLIGrant, bool) {
	var out feishuCLIGrant
	if len(secret) < 32 || len(raw) > 2048 {
		return out, false
	}
	encoded, signature, ok := strings.Cut(raw, ".")
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if !ok || err != nil || !hmac.Equal([]byte(feishuGrantSignature(secret, data)), []byte(signature)) || json.Unmarshal(data, &out) != nil {
		return out, false
	}
	return out, out.Until > now.Unix() && service.ValidID(out.Identity.InputID)
}

func admittedFeishuCLIPins(cfg service.HarnessConfig) (out []platform.RuntimeAccountPin) {
	if !cfg.EmployeeResourcesAllowed() || cfg.ConfirmationOnly ||
		cfg.Mode == "task" && cfg.WorkRole != "ordinary" || cfg.Configuration.Capabilities == nil {
		return nil
	}
	// A package's explicitly assigned lark-cli account takes precedence
	// over the channel default. Never mix the two apps' credentials.
	if cfg.CLIGrant != "" && slices.ContainsFunc(cfg.Resources.CLIAccounts, func(pin platform.RuntimeAccountPin) bool {
		return pin.PluginID == platform.CatalogID("plugin", "feishu-cli")
	}) {
		return nil
	}
	for _, pin := range cfg.Configuration.Capabilities.Accounts {
		adapter, ok := platform.BusinessAdapter(pin.PluginID)
		if ok && adapter.Provider == "feishu" && pin.Source == platform.ChannelPluginSource && pin.ChannelDefault {
			out = append(out, pin)
		}
	}
	return out
}
func matchesFeishuCLIPin(pin platform.RuntimeAccountPin, binding platform.FeishuCLIBinding) bool {
	return pin.ChannelBindingID == binding.ID && pin.Version == binding.Generation && pin.SourceRevision == binding.Epoch
}

func (s *Server) prepareFeishuCLI(ctx context.Context, v *service.HarnessConfig, id service.DelegationIdentity, supported bool) {
	if !supported {
		return
	}
	pins := admittedFeishuCLIPins(*v)
	if len(pins) == 0 || len(s.EngineToken) < 32 || s.Runtime == nil || s.Runtime.Channels == nil {
		return
	}
	binding, _, err := s.Runtime.Channels.FeishuCLIBinding(ctx, v.WorkspaceID, v.AgentID, nil)
	if err != nil || !slices.ContainsFunc(pins, func(pin platform.RuntimeAccountPin) bool { return matchesFeishuCLIPin(pin, binding) }) {
		return
	}
	id.InputID = v.InputID
	grant := encodeFeishuGrant(s.EngineToken, feishuCLIGrant{id, binding, time.Now().Add(65 * time.Minute).Unix()})
	if grant == "" {
		return
	}
	v.FeishuCLIAppID, v.FeishuCLIGrant = binding.AppID, grant
}

func (s *Server) feishuCLICredential(ctx context.Context, grant feishuCLIGrant) (string, bool) {
	if s.Engines == nil || s.Runtime == nil || s.Runtime.Channels == nil {
		return "", false
	}
	id := grant.Identity
	cfg, _, err := s.Engines.HarnessConfig(ctx, id.EngineID, id.SessionID, id.AssignmentID, id.Generation, id.InputID)
	if err != nil || !slices.ContainsFunc(admittedFeishuCLIPins(cfg), func(pin platform.RuntimeAccountPin) bool { return matchesFeishuCLIPin(pin, grant.Binding) }) {
		return "", false
	}
	_, secret, err := s.Runtime.Channels.FeishuCLIBinding(ctx, cfg.WorkspaceID, cfg.AgentID, &grant.Binding)
	if err != nil || secret == "" {
		return "", false
	}
	return secret, true
}

func (s *Server) feishuCLIRelay(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	grant, valid := decodeFeishuGrant(s.EngineToken, raw, time.Now())
	if !valid || raw == r.Header.Get("Authorization") || r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" {
		feishuCLIError(w, 401, "Feishu CLI authorization is unavailable")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, feishucli.RequestBodyLimit(r.Method, r.URL.EscapedPath())))
	if err != nil {
		feishuCLIError(w, 413, "Feishu CLI request is too large")
		return
	}
	target, auth, ok := feishucli.SignedRequest(r, body, raw, time.Now())
	if !ok || !feishucli.AllowsBody(target, body) {
		feishuCLIError(w, 403, "Feishu CLI cannot access this interface")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	secret, ok := s.feishuCLICredential(ctx, grant)
	if !ok {
		feishuCLIError(w, 403, "The employee's Feishu binding or running turn is no longer authorized")
		return
	}
	accesses, normalized, valid := feishuHistoryScopes(r.Method, target, body)
	if !valid {
		feishuCLIError(w, 403, "Conversation history is not authorized")
		return
	}
	body = normalized
	target.RawQuery = target.Query().Encode()
	type source struct{ chat, grant string }
	var sources []source
	requiredQuotes := map[string]string{}
	quoteDownloads := map[string]bool{}
	requestedIDs := map[string]bool{}
	for _, a := range accesses {
		if a.quotedLookup {
			requestedIDs[a.resource] = true
		}
		chat, query, allowed := s.authorizeCLIHistory(ctx, grant, "feishu", a)
		if !allowed && (a.quotedLookup || a.quotedAttachment) && a.valid {
			if store, ok := s.Engines.(channelCLIHistoryStore); ok {
				var err error
				if a.quotedLookup {
					chat, query, err = store.ChannelCLIQuotedMessage(ctx, grant.Identity, grant.Binding.ID, a.resource)
					if err == nil {
						requiredQuotes[a.resource] = chat
					}
				} else {
					chat, query, err = store.ChannelCLIQuoteAttachment(ctx, grant.Identity, grant.Binding.ID, a.resource)
					if err == nil {
						quoteDownloads[a.resource] = true
					}
				}
				allowed = err == nil
			}
		}
		if !allowed {
			feishuCLIError(w, 403, "Conversation history is not authorized")
			return
		}
		if _, quoteOnly := requiredQuotes[a.resource]; a.read && !quoteOnly && !quoteDownloads[a.resource] && !slices.Contains(sources, source{chat, query}) {
			sources = append(sources, source{chat, query})
		}
	}
	collect := feishuMayCollectEvidence(r.Method, target.Path)
	var check func([]byte) bool
	if len(sources) > 0 || len(requiredQuotes) > 0 || len(quoteDownloads) > 0 {
		check = func(raw []byte) bool {
			if !feishuQuotedMessagesMatch(raw, requiredQuotes, requestedIDs) {
				return false
			}
			if len(requiredQuotes) > 0 || len(quoteDownloads) > 0 {
				store, ok := s.Engines.(channelCLIHistoryStore)
				if !ok {
					return false
				}
				if _, ok = s.feishuCLICredential(ctx, grant); !ok {
					return false
				}
				for message := range quoteDownloads {
					if _, _, err := store.ChannelCLIQuoteAttachment(ctx, grant.Identity, grant.Binding.ID, message); err != nil {
						return false
					}
				}
				for message := range requiredQuotes {
					// Provider errors have no item and may not issue download evidence.
					if !slices.Contains(cliHistoryResources("feishu", raw), message) {
						if _, _, err := store.ChannelCLIQuotedMessage(ctx, grant.Identity, grant.Binding.ID, message); err != nil {
							return false
						}
						continue
					}
					if err := store.ChannelCLIQuoteEvidence(ctx, grant.Identity, grant.Binding.ID, message); err != nil {
						return false
					}
				}
			}
			ordinaryRaw := feishuHistoryWithoutQuotes(raw, requiredQuotes)
			if collect && len(sources) > 0 {
				var chats []string
				for _, src := range sources {
					chats = append(chats, src.chat)
				}
				if !feishuPageMatchesChats(ordinaryRaw, chats) {
					return false
				}
			}
			for _, src := range sources {
				// A multi-chat result may contain identifiers from several groups.
				// Associate each only with the group explicitly returned by the provider.
				selected := ordinaryRaw
				if len(sources) > 1 {
					selected = feishuHistoryPageForChat(ordinaryRaw, src.chat)
				}
				if !s.recordCLIHistory(ctx, grant, "feishu", src.chat, src.grant, selected, collect) {
					return false
				}
			}
			return true
		}
	}

	feishuCLIUpstream(ctx, w, r, target.String(), auth, grant.Binding.AppID, secret, body, check, collect)
}

func feishuCLIUpstream(ctx context.Context, w http.ResponseWriter, r *http.Request, endpoint, auth, appID, secret string, body []byte, check func([]byte) bool, redact bool) {
	// SignedRequest has already matched a fixed HTTPS provider hostname and
	// canonical path. Use normal TLS hostname verification and never follow
	// redirects. This also works with local DNS forwarders using synthetic IPs
	// without weakening the separate arbitrary-MCP egress policy.
	client := &http.Client{
		Transport:     &http.Transport{TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 15 * time.Second},
		Timeout:       22 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	token, err := integration.FeishuTenantToken(ctx, client, appID, secret)
	if err != nil {
		feishuCLIError(w, 502, "Feishu app authorization failed")
		return
	}
	out, err := http.NewRequestWithContext(ctx, r.Method, endpoint, bytes.NewReader(body))
	if err != nil {
		feishuCLIError(w, 502, "Could not prepare Feishu request")
		return
	}
	for _, k := range []string{"Accept", "Content-Type", "Mcp-Session-Id", "MCP-Protocol-Version"} {
		if value := r.Header.Get(k); value != "" {
			out.Header.Set(k, value)
		}
	}
	if auth == "Authorization" {
		out.Header.Set(auth, "Bearer "+token)
	} else {
		out.Header.Set(auth, token)
		out.Header.Set("X-Lark-MCP-Allowed-Tools", feishucli.DocsToolsHeader)
	}
	res, err := client.Do(out)
	if err != nil {
		feishuCLIError(w, 502, "Feishu did not return a confirmed response")
		return
	}
	defer res.Body.Close() //nolint:errcheck // The streamed read below reports response failures.
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		feishuCLIError(w, 502, "Feishu redirect is not supported")
		return
	}
	var reader io.Reader = res.Body
	limit := int64(24 << 20)
	if check != nil {
		raw, readErr := io.ReadAll(io.LimitReader(res.Body, (100<<20)+1))
		if readErr != nil || len(raw) > 100<<20 {
			feishuCLIError(w, 502, "History response is too large or incomplete")
			return
		}
		if !check(raw) {
			feishuCLIError(w, 403, "Conversation history authorization changed")
			return
		}
		if redact {
			raw = redactCLIHistoryResponse(raw)
		}
		reader = bytes.NewReader(raw)
		limit = 100 << 20
	}
	for _, k := range []string{"Content-Type", "Content-Disposition", "Content-Range", "Mcp-Session-Id", "MCP-Protocol-Version", "X-Tt-Logid"} {
		if value := res.Header.Get(k); value != "" {
			w.Header().Set(k, value)
		}
	}
	w.WriteHeader(res.StatusCode)
	if _, err := io.Copy(w, io.LimitReader(reader, limit)); err != nil {
		slog.Debug("Could not relay Feishu CLI response", "status", res.StatusCode)
	}
}

func feishuCLIError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(map[string]any{"code": status, "msg": message}); err != nil {
		slog.Debug("Could not send Feishu CLI error response", "status", status)
	}
}
