package pi

import (
	_ "embed"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strings"
	"sync"
)

// DefaultThinkingLevel matches @earendil-works/pi-coding-agent's DEFAULT_THINKING_LEVEL.
const DefaultThinkingLevel = "medium"

var validThinkingLevels = []string{"off", "minimal", "low", "medium", "high", "xhigh", "max"}

// ValidThinkingLevel reports whether level is one of Pi's native thinking levels.
func ValidThinkingLevel(level string) bool {
	return slices.Contains(validThinkingLevels, level)
}

//go:embed model_catalog.json
var embeddedModelCatalog []byte

type catalogFile struct {
	Providers []catalogProvider `json:"providers"`
}

type catalogProvider struct {
	Provider string         `json:"provider"`
	API      string         `json:"api"`
	BaseURL  string         `json:"baseUrl"`
	Models   []catalogModel `json:"models"`
}

type catalogModel struct {
	ID               string         `json:"id"`
	Reasoning        bool           `json:"reasoning"`
	ThinkingLevelMap map[string]any `json:"thinkingLevelMap,omitempty"`
	Compat           map[string]any `json:"compat,omitempty"`
}

type catalogExactKey struct {
	api     string
	baseURL string
	modelID string
}

type catalogCanonicalKey struct {
	api     string
	modelID string
}

type modelCatalogIndex struct {
	exact     map[catalogExactKey]catalogModel
	canonical map[catalogCanonicalKey]catalogModel
}

var (
	catalogOnce  sync.Once
	catalogIndex modelCatalogIndex
)

func loadModelCatalog() modelCatalogIndex {
	catalogOnce.Do(func() {
		var file catalogFile
		if err := json.Unmarshal(embeddedModelCatalog, &file); err != nil {
			panic("invalid embedded Pi model catalog: " + err.Error())
		}
		exact := make(map[catalogExactKey]catalogModel, 1400)
		canonical := make(map[catalogCanonicalKey]catalogModel, 256)
		for _, provider := range file.Providers {
			normalized := normalizeCatalogBaseURL(provider.API, provider.BaseURL)
			isCanonical := (provider.API == "anthropic-messages" && provider.Provider == "anthropic") ||
				(provider.API == "openai-responses" && provider.Provider == "openai")
			for _, model := range provider.Models {
				if normalized != "" {
					key := catalogExactKey{api: provider.API, baseURL: normalized, modelID: model.ID}
					if _, exists := exact[key]; !exists {
						exact[key] = model
					}
				}
				if isCanonical {
					canonical[catalogCanonicalKey{api: provider.API, modelID: model.ID}] = model
				}
			}
		}
		catalogIndex = modelCatalogIndex{exact: exact, canonical: canonical}
	})
	return catalogIndex
}

type resolvedModelMetadata struct {
	Reasoning            bool
	ThinkingLevelMap     map[string]any
	Compat               map[string]any
	DefaultThinkingLevel string
}

type gatewayThinkingContract struct {
	api                  string
	endpoint             string
	modelID              string
	thinkingLevelMap     map[string]any
	compat               map[string]any
	defaultThinkingLevel string
}

// Known upstream thinking contracts not yet present in locked @earendil-works/pi-ai.
// An exact SDK catalog entry always takes precedence over this table.
var minimaxAdaptiveThinkingMap = map[string]any{
	"off":     nil,
	"minimal": "low",
	"low":     "low",
	"medium":  "medium",
	"high":    "high",
	"xhigh":   "xhigh",
	"max":     "max",
}

var gatewayThinkingContracts = []gatewayThinkingContract{
	{
		api: "anthropic-messages", endpoint: "https://api.minimax.cn/anthropic", modelID: "MiniMax-M3.1-Flash-Preview",
		thinkingLevelMap: minimaxAdaptiveThinkingMap, compat: map[string]any{"forceAdaptiveThinking": true}, defaultThinkingLevel: "max",
	},
	{
		api: "anthropic-messages", endpoint: "https://api.minimax.io/anthropic", modelID: "MiniMax-M3.1-Flash-Preview",
		thinkingLevelMap: minimaxAdaptiveThinkingMap, compat: map[string]any{"forceAdaptiveThinking": true}, defaultThinkingLevel: "max",
	},
	{
		api: "anthropic-messages", endpoint: "https://api.minimax.io/anthropic", modelID: "MiniMax-M4",
		thinkingLevelMap: minimaxAdaptiveThinkingMap, compat: map[string]any{"forceAdaptiveThinking": true}, defaultThinkingLevel: "max",
	},
	{
		api: "anthropic-messages", endpoint: "https://api.minimax.cn/anthropic", modelID: "MiniMax-M4",
		thinkingLevelMap: minimaxAdaptiveThinkingMap, compat: map[string]any{"forceAdaptiveThinking": true}, defaultThinkingLevel: "max",
	},
	{
		api: "anthropic-messages", endpoint: "https://api.minimaxi.com/anthropic", modelID: "MiniMax-M4",
		thinkingLevelMap: minimaxAdaptiveThinkingMap, compat: map[string]any{"forceAdaptiveThinking": true}, defaultThinkingLevel: "max",
	},
}

func resolveModelMetadata(api string, m Model) resolvedModelMetadata {
	lookupURL := m.CatalogBaseURL
	if lookupURL == "" {
		lookupURL = nativeBaseURL(m)
	}
	lookupID := m.CatalogModelID
	if lookupID == "" {
		lookupID = m.ID
	}

	normalizedURL := normalizeCatalogBaseURL(api, lookupURL)
	index := loadModelCatalog()

	// 1. Exact (api, normalizedBaseUrl, modelId) match in @earendil-works/pi-ai catalog.
	if normalizedURL != "" {
		if entry, ok := index.exact[catalogExactKey{api: api, baseURL: normalizedURL, modelID: lookupID}]; ok {
			compat := cloneAnyMap(entry.Compat)
			if api == "openai-completions" {
				compat = gatewayCompletionsCompat(lookupURL, compat)
			}
			return resolvedModelMetadata{
				Reasoning:        entry.Reasoning,
				ThinkingLevelMap: cloneAnyMap(entry.ThinkingLevelMap),
				Compat:           compat,
			}
		}
	}

	// 2. Exact (api, normalizedBaseUrl, modelId) match in known upstream contract table.
	if normalizedURL != "" {
		for _, contract := range gatewayThinkingContracts {
			if contract.api == api && contract.modelID == lookupID && normalizeCatalogBaseURL(api, contract.endpoint) == normalizedURL {
				return resolvedModelMetadata{
					Reasoning:            true,
					ThinkingLevelMap:     cloneAnyMap(contract.thinkingLevelMap),
					Compat:               cloneAnyMap(contract.compat),
					DefaultThinkingLevel: contract.defaultThinkingLevel,
				}
			}
		}
	}

	// 3. Canonical (api, modelId) fallback for third-party relays of Anthropic / OpenAI Responses
	// models. Only inherit model-intrinsic thinking/sampling compat, never direct-only beta flags.
	if api == "anthropic-messages" || api == "openai-responses" {
		if entry, ok := index.canonical[catalogCanonicalKey{api: api, modelID: lookupID}]; ok {
			return resolvedModelMetadata{
				Reasoning:        entry.Reasoning,
				ThinkingLevelMap: cloneAnyMap(entry.ThinkingLevelMap),
				Compat:           portableRelayCompat(entry.Compat),
			}
		}
	}

	// 4. Unmatched custom model fallback: enable reasoning so Pi's clampThinkingLevel
	// works across user-configured models, and keep non-OpenAI chat_completions portable.
	var compat map[string]any
	if api == "openai-completions" && !isOpenAIHost(lookupURL) {
		compat = map[string]any{"supportsDeveloperRole": false, "supportsStore": false}
	}
	return resolvedModelMetadata{Reasoning: true, Compat: compat}
}

func gatewayCompletionsCompat(baseURL string, inherited map[string]any) map[string]any {
	if len(inherited) == 0 {
		if isOpenAIHost(baseURL) {
			return nil
		}
		return map[string]any{"supportsDeveloperRole": false, "supportsStore": false}
	}
	if _, defined := inherited["supportsDeveloperRole"]; defined || isOpenAIHost(baseURL) {
		return inherited
	}
	inherited["supportsDeveloperRole"] = false
	return inherited
}

func portableRelayCompat(compat map[string]any) map[string]any {
	if len(compat) == 0 {
		return nil
	}
	out := map[string]any{}
	for _, key := range []string{"forceAdaptiveThinking", "supportsTemperature"} {
		if value, ok := compat[key]; ok {
			out[key] = value
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeCatalogBaseURL(api, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	path := strings.TrimRight(parsed.Path, "/")
	if api == "anthropic-messages" {
		path = strings.TrimSuffix(path, "/v1")
	}
	return strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host) + path
}

func isOpenAIHost(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && strings.EqualFold(parsed.Hostname(), "api.openai.com")
}

func cloneAnyMap(src map[string]any) map[string]any {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]any, len(src))
	maps.Copy(dst, src)
	for k, v := range dst {
		if nested, ok := v.(map[string]any); ok {
			dst[k] = cloneAnyMap(nested)
		} else if list, ok := v.([]any); ok {
			dst[k] = slices.Clone(list)
		}
	}
	return dst
}
