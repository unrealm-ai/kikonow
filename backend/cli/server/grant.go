// Package server implements the Backend HTTP handlers and turn-scoped grant
// enforcement for KIKO's managed platform CLI (`kiko`).
package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"time"

	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/imagegen"
	platform "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/videogen"
)

const (
	ScopeSchedule      = "schedule"
	ScopeTodo          = "todo"
	ScopeTriggerResult = "trigger_result"
	ScopeEmployeeSelf  = "employee_self"
	ScopeEmployeeFull  = "employee_full"
	ScopeGroupHistory  = "group_history"
	ScopeSpaceHistory  = "space_history"
	ScopeImage         = "image"
	ScopeImageEdit     = "image_edit"
	ScopeVideo         = "video"
	ScopeXhsComment    = "xhs_comment"
	ScopeXhsNote       = "xhs_note"
)

const grantTTL = 65 * time.Minute

// Grant is a short-lived, turn-scoped token passed to the Runner execution
// window for `kiko` CLI proxy calls. Every request still re-validates live
// session/turn/capability state in Backend.
type Grant struct {
	Identity manager.DelegationIdentity `json:"identity"`
	Scopes   []string                   `json:"scopes"`
	Mode     string                     `json:"mode"`
	Until    int64                      `json:"until"`
}

func grantSignature(secret string, data []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("runner-kiko-cli:v1:"))
	mac.Write(data)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// EncodeGrant signs a Kiko CLI grant using the internal engine secret.
func EncodeGrant(secret string, grant Grant) string {
	if len(secret) < 32 {
		return ""
	}
	data, err := json.Marshal(grant)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(data) + "." + grantSignature(secret, data)
}

// DecodeGrant verifies the HMAC signature, structure, and expiration of a grant.
func DecodeGrant(secret, raw string, now time.Time) (Grant, bool) {
	var out Grant
	if len(secret) < 32 || len(raw) == 0 || len(raw) > 2048 {
		return out, false
	}
	encoded, sig, ok := strings.Cut(raw, ".")
	if !ok {
		return out, false
	}
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || !hmac.Equal([]byte(grantSignature(secret, data)), []byte(sig)) || json.Unmarshal(data, &out) != nil {
		return out, false
	}
	if out.Until <= now.Unix() || !manager.ValidID(out.Identity.InputID) || !manager.ValidID(out.Identity.SessionID) ||
		!manager.ValidID(out.Identity.EngineID) || !manager.ValidID(out.Identity.AssignmentID) || out.Identity.Generation < 1 {
		return out, false
	}
	return out, len(out.Scopes) > 0
}

// DefaultPluginTool returns the pinned default-plugin tool version when the
// turn's capability snapshot authorizes the requested platform-managed tool.
func DefaultPluginTool(cfg manager.HarnessConfig, key, handler, toolName string) (string, bool) {
	if !cfg.EmployeeResourcesAllowed() || cfg.ReportOnly || cfg.ConfirmationOnly || cfg.CardBoundaryCorrection || cfg.Configuration.Capabilities == nil {
		return "", false
	}
	pluginID := platform.CatalogID("plugin", key)
	for _, pin := range cfg.Configuration.Capabilities.DefaultPlugins {
		if pin.Handler != handler || pin.PluginID != pluginID {
			continue
		}
		for _, tool := range pin.Tools {
			if tool.Name == toolName {
				return pin.VersionID, true
			}
		}
	}
	return "", false
}

// ResolveScopes calculates the exact set of kiko CLI scopes permitted for the
// given live HarnessConfig.
func ResolveScopes(cfg manager.HarnessConfig, xhsAuthorized bool) []string {
	if !cfg.EmployeeResourcesAllowed() || cfg.ReportOnly || cfg.ConfirmationOnly || cfg.CardBoundaryCorrection {
		return nil
	}
	if cfg.Mode == "task" && cfg.WorkRole != "" && cfg.WorkRole != "ordinary" {
		return nil
	}
	var scopes []string
	if cfg.Mode == "chat" {
		scopes = append(scopes, ScopeSchedule, ScopeTodo)
		if cfg.ChatCatalogGroup {
			scopes = append(scopes, ScopeTriggerResult)
		}
	}
	if cfg.EmployeeManagementEligible {
		if cfg.KikoAssistant && cfg.ChannelPrincipalID == nil {
			scopes = append(scopes, ScopeEmployeeFull)
		} else {
			scopes = append(scopes, ScopeEmployeeSelf)
		}
	}
	if cfg.ConversationID != "" && cfg.TriggerID == "" {
		scopes = append(scopes, ScopeGroupHistory)
	}
	if cfg.CardEnabled && cfg.Mode == "task" && cfg.TriggerID != "" && cfg.TaskSpaceID != "" && cfg.WorkAssignmentID == "" {
		scopes = append(scopes, ScopeSpaceHistory)
	}
	if _, ok := DefaultPluginTool(cfg, imagegen.Key, "image_generation", "generate_image"); ok {
		scopes = append(scopes, ScopeImage)
		if _, editOK := DefaultPluginTool(cfg, imagegen.Key, "image_generation", "edit_image"); editOK {
			scopes = append(scopes, ScopeImageEdit)
		}
	}
	if _, ok := DefaultPluginTool(cfg, videogen.Key, "video_generation", "generate_video"); ok {
		scopes = append(scopes, ScopeVideo)
	}
	if xhsAuthorized {
		scopes = append(scopes, ScopeXhsComment)
		if cfg.ConversationID != "" {
			scopes = append(scopes, ScopeXhsNote)
		}
	}
	return scopes
}

// Prepare populates KikoCLIScopes and KikoCLIGrant on cfg for the active turn.
func Prepare(secret string, cfg *manager.HarnessConfig, id manager.DelegationIdentity, xhsAuthorized bool) {
	if len(secret) < 32 {
		return
	}
	scopes := ResolveScopes(*cfg, xhsAuthorized)
	if len(scopes) == 0 {
		return
	}
	id.InputID = cfg.InputID
	grant := EncodeGrant(secret, Grant{
		Identity: id,
		Scopes:   scopes,
		Mode:     cfg.Mode,
		Until:    time.Now().Add(grantTTL).Unix(),
	})
	if grant == "" {
		return
	}
	cfg.KikoCLIScopes = scopes
	cfg.KikoCLIGrant = grant
}

func hasScope(scopes []string, want string) bool {
	return slices.Contains(scopes, want)
}
