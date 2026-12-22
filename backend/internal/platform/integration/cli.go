package integration

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func CLIProviders(client *http.Client) map[string]service.CLIProvider {
	return map[string]service.CLIProvider{
		"github_pat": func(ctx context.Context, fields map[string]string) (service.CLIIssuance, error) {
			return service.CLIIssuance{}, verifyGitHubPAT(ctx, client, fields["token"])
		},
		"feishu_app": func(ctx context.Context, fields map[string]string) (service.CLIIssuance, error) {
			if !strings.HasPrefix(fields["app_id"], "cli_") {
				return service.CLIIssuance{}, service.Fail("invalid_plugin_credential", 422, "飞书应用 App ID 无效")
			}
			app := feishuCredentials{ID: fields["app_id"], Secret: fields["app_secret"]}
			start := time.Now()
			token, expires, err := exchangeTenantToken(ctx, client, app)
			if err != nil {
				return service.CLIIssuance{}, err
			}
			out := service.CLIIssuance{Fields: map[string]string{"access_token": token}}
			if expires > 0 {
				out.ExpiresAt = start.Add(time.Duration(min(expires, 7200)) * time.Second)
			}
			return out, nil
		},
	}
}

func verifyGitHubPAT(ctx context.Context, client *http.Client, secret string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	res, err := client.Do(req)
	if err != nil {
		return service.Fail("cli_unavailable", 502, "GitHub 账号验证暂不可用")
	}
	defer res.Body.Close() //nolint:errcheck // No response body is needed.
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
		return service.Fail("cli_unavailable", 502, "GitHub 账号验证暂不可用")
	}
	if res.StatusCode != http.StatusOK {
		return service.Fail("invalid_plugin_credential", 422, "GitHub 个人访问令牌验证失败")
	}
	return nil
}
