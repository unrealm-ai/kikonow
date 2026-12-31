//go:build device_demo

package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/controller"
	"github.com/unrealm-ai/kikonow/backend/internal/manager/device"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
	"github.com/unrealm-ai/kikonow/backend/internal/requestorigin"
)

func mountDeviceBridge(ctx context.Context, mux *http.ServeMux, api *manager.Server, db *sql.DB, auth *service.AuthService) {
	h := device.New(deviceAccess(db), api.Logger)
	h.Mount(mux, func(r *http.Request) (service.Account, error) {
		if r.Method != http.MethodGet && !requestorigin.ValidWrite(r, api.Origin, api.DynamicIPOrigin, api.TrustedProxies, api.PublicOriginLookup) {
			return service.Account{}, service.Fail("csrf_rejected", 403, "invalid origin")
		}
		cookie, err := r.Cookie("kiko_session")
		if err != nil || len(r.CookiesNamed("kiko_session")) != 1 {
			return service.Account{}, service.Fail("unauthenticated", 401, "login required")
		}
		return auth.Me(r.Context(), cookie.Value)
	})
	api.AttachDevices(mux, h)
	go h.Run(ctx)
}

func deviceAccess(db *sql.DB) device.Lookup {
	return func(ctx context.Context, workspace, owner, agent, hash string) (device.Access, error) {
		var a device.Access
		err := db.QueryRowContext(ctx, `SELECT w.name,u.name,coalesce(a.name,''),clock_timestamp()
 FROM platform_workspaces w JOIN platform_members m ON m.workspace_id=w.id
 JOIN platform_accounts u ON u.id=m.user_id
 LEFT JOIN platform_agents a ON a.workspace_id=w.id AND a.id=NULLIF($3,'')::uuid
 WHERE w.id=$1 AND m.user_id=$2 AND m.status='active' AND u.mcp_workspace_id IS NULL
 AND ($3='' OR platform_agent_web_allowed(w.id,a.id,u.id))
 AND ($4='' OR EXISTS(SELECT FROM platform_sessions s WHERE s.account_id=u.id AND s.token_hash=$4 AND s.expires_at>now()))`,
			workspace, owner, agent, hash).Scan(&a.WorkspaceName, &a.OwnerName, &a.AgentName, &a.DBTime)
		if errors.Is(err, sql.ErrNoRows) {
			return a, &device.Error{Code: "agent_forbidden", Status: 403}
		}
		return a, err
	}
}
