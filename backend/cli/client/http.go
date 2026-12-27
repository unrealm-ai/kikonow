package client

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	EnvPort  = "KIKO_CLI_RUNNER_PORT"
	EnvGrant = "KIKO_CLI_GRANT"
)

// maxResponseBytes is the fixed limit for a single local proxy response. Larger
// responses are rejected by errResponseTooLarge instead of being truncated.
const maxResponseBytes = 8 << 20

// errResponseTooLarge reports that the local proxy response exceeded
// maxResponseBytes. Callers must not print the incomplete body as success.
var errResponseTooLarge = errors.New("本地代理响应超过 8 MiB 上限，已拒绝输出被截断的内容")

type proxyClient struct {
	baseURL string
	grant   string
	http    *http.Client
}

type grantPreview struct {
	Scopes []string `json:"scopes"`
	Mode   string   `json:"mode"`
}

func previewGrantScopes(raw string) ([]string, string) {
	if raw == "" {
		return nil, ""
	}
	encoded, _, ok := strings.Cut(raw, ".")
	if !ok {
		return nil, ""
	}
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, ""
	}
	var preview grantPreview
	if json.Unmarshal(data, &preview) != nil {
		return nil, ""
	}
	return preview.Scopes, preview.Mode
}

func newProxyClient(lookup func(string) (string, bool)) (*proxyClient, error) {
	rawPort, _ := lookup(EnvPort)
	grant, _ := lookup(EnvGrant)
	port, err := strconv.Atoi(strings.TrimSpace(rawPort))
	if err != nil || port < 1 || port > 65535 || strings.TrimSpace(grant) == "" {
		return nil, errors.New("当前轮次未授权 kiko CLI，或运行环境缺少代理配置")
	}
	return &proxyClient{
		baseURL: fmt.Sprintf("http://127.0.0.1:%d", port),
		grant:   strings.TrimSpace(grant),
		http: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func routeTimeout(group, action string) time.Duration {
	switch group {
	case "media":
		if action == "video" {
			return 30*time.Minute + 30*time.Second
		}
		return 360 * time.Second
	case "xhs":
		return 460 * time.Second
	default:
		return 35 * time.Second
	}
}

func (c *proxyClient) call(ctx context.Context, group, action string, payload map[string]any) ([]byte, int, error) {
	if payload == nil {
		payload = map[string]any{}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, fmt.Errorf("编码请求参数失败: %w", err)
	}
	reqCtx, cancel := context.WithTimeout(ctx, routeTimeout(group, action))
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.baseURL+"/kiko-cli/"+group+"/"+action, bytes.NewReader(body))
	if err != nil {
		return nil, 0, fmt.Errorf("构造请求失败: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.grant)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("无法连接 kiko 本地代理: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck // Response body is read below; close errors cannot alter returned payload.
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("读取响应失败: %w", err)
	}
	if len(raw) > maxResponseBytes {
		return nil, resp.StatusCode, errResponseTooLarge
	}
	return raw, resp.StatusCode, nil
}
