package feishusetup

import (
	"context"
	"encoding/json"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func (c *Client) PermissionInventory(ctx context.Context, app, secret string) (service.FeishuScopeInventory, error) {
	body, err := json.Marshal(map[string]string{"app_id": app, "app_secret": secret})
	if err != nil {
		return nil, err
	}
	m, err := c.request(ctx, "POST", api+"/auth/v3/tenant_access_token/internal", "application/json", "", body)
	if err != nil {
		return nil, err
	}
	token := str(m, "tenant_access_token")
	if !success(m) || token == "" {
		return nil, failure("feishu_authentication_failed")
	}
	data, err := c.get(ctx, "/application/v6/scopes", token)
	if err != nil {
		return nil, err
	}
	return readSupplementInventory(data)
}

func readSupplementInventory(data map[string]json.RawMessage) (service.FeishuScopeInventory, error) {
	var more bool
	if raw, ok := data["has_more"]; ok && (json.Unmarshal(raw, &more) != nil || more) {
		return nil, failure("feishu_supplement_inventory_unavailable")
	}
	var rows []struct {
		Name  string `json:"scope_name"`
		Type  string `json:"scope_type"`
		Grant *int   `json:"grant_status"`
	}
	if json.Unmarshal(data["scopes"], &rows) != nil || rows == nil || len(rows) > 10000 {
		return nil, failure("feishu_supplement_inventory_unavailable")
	}
	out := make(service.FeishuScopeInventory, len(rows))
	for _, row := range rows {
		if row.Name == "" {
			return nil, failure("feishu_supplement_inventory_unavailable")
		}
		if row.Type == "user" {
			continue
		}
		state := "unknown"
		if row.Type == "tenant" && row.Grant != nil {
			switch *row.Grant {
			case 1:
				state = "granted"
			case 2:
				state = "awaiting"
			}
		}
		if old, ok := out[row.Name]; ok && old != state {
			state = "unknown"
		}
		out[row.Name] = state
	}
	// An active bot cannot have an empty app-scope inventory. A blank or
	// user-only provider response must not turn into an all-scope request.
	if len(out) == 0 {
		return nil, failure("feishu_supplement_inventory_unavailable")
	}
	return out, nil
}

func (c *Client) BeginPermissionUpdate(ctx context.Context, app string, scopes []string) (service.FeishuBegin, error) {
	if !appID.MatchString(app) || len(scopes) == 0 {
		return service.FeishuBegin{}, failure("feishu_supplement_invalid_link")
	}
	out, u, err := c.beginVerification(ctx)
	if err != nil {
		return service.FeishuBegin{}, err
	}
	addons, err := compressAddons(map[string]any{"preset": false, "scopes": map[string][]string{"tenant": scopes}})
	if err != nil {
		return service.FeishuBegin{}, err
	}
	query := u.Query()
	query.Set("from", "sdk")
	query.Set("tp", "sdk")
	query.Set("source", "kikoteam")
	query.Set("clientID", app)
	query.Del("createOnly")
	query.Set("addons", addons)
	u.RawQuery = query.Encode()
	// Only the official verification URL is needed. Do not redeem device
	// credentials: the caller already has a binding to this exact app.
	return service.FeishuBegin{URL: u.String(), ExpiresIn: out.ExpiresIn}, nil
}
