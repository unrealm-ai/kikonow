package feishusetup

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

// ExpandAppAvailability updates only the named app's all-user visibility flag.
// Omitting allow/deny lists leaves existing exclusions intact.
func (c *Client) ExpandAppAvailability(ctx context.Context, id, secret string, beforeWrite func() error) error {
	if !appID.MatchString(id) {
		return failure("feishu_invalid_registration")
	}
	authBody, err := json.Marshal(map[string]string{"app_id": id, "app_secret": secret})
	if err != nil {
		return err
	}
	auth, err := c.request(ctx, "POST", api+"/auth/v3/tenant_access_token/internal", "application/json", "", authBody)
	if err != nil {
		return err
	}
	token := str(auth, "tenant_access_token")
	if !success(auth) || token == "" {
		return failure("feishu_authentication_failed")
	}
	if err = beforeWrite(); err != nil {
		return err
	}
	out, err := c.request(ctx, "PATCH", api+"/application/v6/applications/"+url.PathEscape(id)+"/visibility",
		"application/json", token, []byte(`{"is_visible_to_all":true}`))
	if err != nil {
		if f, ok := errors.AsType[*service.Error](err); ok && f.Code == "feishu_request_denied" {
			return failure("feishu_app_availability_rejected")
		}
		return err
	}
	if !success(out) {
		if number(out, "code") < 0 {
			return failure("feishu_invalid_response")
		}
		return failure("feishu_app_availability_rejected")
	}
	return nil
}
