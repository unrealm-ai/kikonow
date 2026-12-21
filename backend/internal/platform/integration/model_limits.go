package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

const (
	// ModelLimitsTimeout bounds best-effort /models metadata discovery during validation.
	ModelLimitsTimeout    = 5 * time.Second
	MaxModelContextWindow = 10_000_000
	maxModelsBodyBytes    = 2 << 20
)

// FetchModelContextWindow best-effort fetches the model's context window from the
// provider's /models endpoint. Any transport, HTTP, size, or schema failure returns nil
// so model validation and saving can proceed without blocking.
// Never logs provider URLs, credentials, or response bodies.
func FetchModelContextWindow(ctx context.Context, client *http.Client, protocol, baseURL, modelID, apiKey string) *int {
	if baseURL == "" || modelID == "" {
		return nil
	}
	primaryURL, fallbackURL, ok := modelListURLs(protocol, baseURL)
	if !ok {
		return nil
	}
	limitCtx, cancel := context.WithTimeout(ctx, ModelLimitsTimeout)
	defer cancel()

	httpClient := http.Client{}
	if client != nil {
		httpClient = *client
	}
	httpClient.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }

	raw, ok := fetchModelsJSON(limitCtx, &httpClient, primaryURL, protocol, apiKey)
	if !ok {
		return nil
	}
	if cw, validJSON := parsePrimaryModelsContextWindow(raw, modelID); cw != nil || !validJSON {
		return cw
	}
	if limitCtx.Err() != nil {
		return nil
	}
	fallbackRaw, ok := fetchModelsJSON(limitCtx, &httpClient, fallbackURL, protocol, apiKey)
	if !ok {
		return nil
	}
	return parseCLIProxyModelsContextWindow(fallbackRaw, modelID)
}

func modelListURLs(protocol, base string) (primary, fallback string, ok bool) {
	switch protocol {
	case "anthropic_messages":
		root := strings.TrimSuffix(base, "/v1") + "/v1/models"
		return root + "?limit=1000", root + "?client_version=pi", true
	case "chat_completions", "openai_responses":
		root := base + "/models"
		return root, root + "?client_version=pi", true
	default:
		return "", "", false
	}
}

func fetchModelsJSON(ctx context.Context, client *http.Client, endpoint, protocol, apiKey string) ([]byte, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set("Accept", "application/json")
	if protocol == "anthropic_messages" {
		req.Header.Set("anthropic-version", "2023-06-01")
		if apiKey != "" {
			req.Header.Set("x-api-key", apiKey)
		}
	} else if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close() //nolint:errcheck // Best-effort metadata fetch; close error cannot change outcome.
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxModelsBodyBytes+1))
	if err != nil || len(raw) > maxModelsBodyBytes {
		return nil, false
	}
	return raw, true
}

func decodeJSONObject(raw []byte) (map[string]any, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

func parsePrimaryModelsContextWindow(raw []byte, modelID string) (*int, bool) {
	obj, ok := decodeJSONObject(raw)
	if !ok {
		return nil, false
	}
	entries, ok := obj["data"].([]any)
	if !ok {
		return nil, true
	}
	for _, item := range entries {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id, ok := entry["id"].(string)
		if !ok || id != modelID {
			continue
		}
		if cw := extractPrimaryContextWindow(entry); cw != nil {
			return cw, true
		}
	}
	return nil, true
}

func parseCLIProxyModelsContextWindow(raw []byte, modelID string) *int {
	obj, ok := decodeJSONObject(raw)
	if !ok {
		return nil
	}
	entries, ok := obj["models"].([]any)
	if !ok {
		entries, ok = obj["data"].([]any)
		if !ok {
			return nil
		}
	}
	for _, item := range entries {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id, _ := entry["slug"].(string)
		if id == "" {
			id, _ = entry["id"].(string)
		}
		if id != modelID {
			continue
		}
		if cw := firstPositiveTokenLimit(entry["context_window"], entry["max_context_window"]); cw != nil {
			return cw
		}
	}
	return nil
}

func extractPrimaryContextWindow(entry map[string]any) *int {
	var topProviderLength any
	if topProvider, ok := entry["top_provider"].(map[string]any); ok {
		topProviderLength = topProvider["context_length"]
	}
	return firstPositiveTokenLimit(
		entry["context_length"],
		entry["context_window"],
		entry["max_model_len"],
		topProviderLength,
		entry["max_input_tokens"],
		entry["input_token_limit"],
	)
}

func firstPositiveTokenLimit(values ...any) *int {
	for _, v := range values {
		num, ok := v.(json.Number)
		if !ok {
			continue
		}
		f, err := num.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f {
			continue
		}
		if f >= 1 && f <= MaxModelContextWindow {
			n := int(f)
			return &n
		}
	}
	return nil
}
