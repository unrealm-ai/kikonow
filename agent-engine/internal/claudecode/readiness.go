package claudecode

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	probeProtocolVersion = "2025-11-25"
	probeBudget          = 15 * time.Second
	maxProbeBody         = 16 << 20
)

// MissingMCPServerError identifies which required MCP route failed readiness.
type MissingMCPServerError struct {
	Server string
	Cause  error
}

func (e *MissingMCPServerError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("required Claude Code MCP %s unavailable: %v", e.Server, e.Cause)
	}
	return fmt.Sprintf("required Claude Code MCP %s unavailable", e.Server)
}

func (e *MissingMCPServerError) Unwrap() error { return e.Cause }

var probeHTTPClient = &http.Client{
	Transport: &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 4 * time.Second}).DialContext,
		ResponseHeaderTimeout: 10 * time.Second,
		IdleConnTimeout:       30 * time.Second,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// VerifyRequiredServers probes only routes that carry required tools before
// starting Claude Code. Optional servers without required tools never block.
func VerifyRequiredServers(ctx context.Context, servers map[string]Server) error {
	var required []string
	for name, srv := range servers {
		if len(srv.Required) != 0 {
			required = append(required, name)
		}
	}
	if len(required) == 0 {
		return nil
	}
	slices.Sort(required)
	probeCtx, cancel := context.WithTimeout(ctx, probeBudget)
	defer cancel()

	errs := make([]error, len(required))
	var wg sync.WaitGroup
	for i, name := range required {
		srv := servers[name]
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := probeMCPServer(probeCtx, srv); err != nil {
				errs[i] = &MissingMCPServerError{Server: name, Cause: err}
			}
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func probeMCPServer(ctx context.Context, srv Server) error {
	if srv.URL == "" {
		return errors.New("missing MCP URL")
	}
	initResult, sessionID, err := sendMCPRequest(ctx, srv.URL, "", probeProtocolVersion, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": probeProtocolVersion,
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]string{"name": "kiko-cc-probe", "version": "1"},
		},
	})
	if err != nil {
		return err
	}
	version := probeProtocolVersion
	var initMeta struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if json.Unmarshal(initResult, &initMeta) == nil && initMeta.ProtocolVersion != "" {
		version = initMeta.ProtocolVersion
	}
	_ = sendMCPNotification(ctx, srv.URL, sessionID, version, map[string]any{ //nolint:errcheck // The subsequent tools/list response is the readiness check.
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	})
	listResult, _, err := sendMCPRequest(ctx, srv.URL, sessionID, version, map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
		"params":  map[string]any{},
	})
	if err != nil {
		return err
	}
	var listed struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(listResult, &listed); err != nil {
		return errors.New("invalid MCP tools/list result")
	}
	found := make(map[string]bool, len(listed.Tools))
	for _, tool := range listed.Tools {
		if tool.Name != "" {
			found[tool.Name] = true
		}
	}
	for _, want := range srv.Required {
		if !found[want] {
			return fmt.Errorf("missing required tool %s", want)
		}
	}
	return nil
}

func sendMCPNotification(ctx context.Context, endpoint, sessionID, version string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if version != "" {
		req.Header.Set("MCP-Protocol-Version", version)
	}
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	res, err := probeHTTPClient.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096)) //nolint:errcheck // Drain for connection reuse only.
	return res.Body.Close()
}

func sendMCPRequest(ctx context.Context, endpoint, sessionID, version string, payload any) (json.RawMessage, string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if version != "" {
		req.Header.Set("MCP-Protocol-Version", version)
	}
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	res, err := probeHTTPClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close() //nolint:errcheck // Read-only probe body.
	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096)) //nolint:errcheck // Drain for connection reuse only.
		return nil, "", fmt.Errorf("MCP probe HTTP %d", res.StatusCode)
	}
	body, err := decodeMCPProbeBody(res)
	if err != nil {
		return nil, "", err
	}
	var envelope struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &envelope) != nil {
		return nil, "", errors.New("invalid MCP JSON-RPC response")
	}
	if len(envelope.Error) != 0 && string(envelope.Error) != "null" {
		return nil, "", errors.New("MCP JSON-RPC error")
	}
	if len(envelope.Result) == 0 {
		return nil, "", errors.New("missing MCP JSON-RPC result")
	}
	return envelope.Result, res.Header.Get("Mcp-Session-Id"), nil
}

func decodeMCPProbeBody(res *http.Response) ([]byte, error) {
	kind, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil {
		return nil, errors.New("invalid MCP probe content type")
	}
	switch kind {
	case "application/json":
		raw, err := io.ReadAll(io.LimitReader(res.Body, maxProbeBody+1))
		if err != nil || len(raw) > maxProbeBody {
			return nil, errors.New("invalid MCP probe body")
		}
		return raw, nil
	case "text/event-stream":
		scan := bufio.NewScanner(io.LimitReader(res.Body, maxProbeBody+1))
		scan.Buffer(make([]byte, 4096), maxProbeBody)
		var data strings.Builder
		for scan.Scan() {
			if line := scan.Text(); strings.HasPrefix(line, "data:") {
				if data.Len() > 0 {
					data.WriteByte('\n')
				}
				data.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
			} else if line == "" && data.Len() > 0 {
				raw := []byte(data.String())
				var event map[string]json.RawMessage
				if json.Unmarshal(raw, &event) == nil && len(event["id"]) != 0 &&
					(len(event["result"]) != 0 || len(event["error"]) != 0) {
					return raw, nil
				}
				data.Reset()
			}
		}
		return nil, errors.New("MCP probe SSE missing response")
	default:
		return nil, errors.New("invalid MCP probe content type")
	}
}
