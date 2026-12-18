// Package builtin holds the generated, project-relative Builtin MCP catalog.
package builtin

import (
	_ "embed"
	"encoding/json"
	"strings"

	toolcontract "github.com/unrealm-ai/kikoteam/contracts/mcp"
)

// Catalog is generated with node dist/catalog.js --all from builtin-mcp.
//
//go:embed catalog.json
var Catalog json.RawMessage

// CodexCatalog keeps the shared Runner definitions byte-for-byte and replaces
// edit and adds view_image in the CX-facing catalogue. The Pi-only generated snapshot stays
// unchanged, including when discovery happens before the Runner starts.
func CodexCatalog() json.RawMessage {
	var catalog struct {
		Tools []json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(Catalog, &catalog); err != nil {
		panic(err)
	}
	for i, raw := range catalog.Tools {
		var spec struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &spec); err != nil {
			panic(err)
		}
		if spec.Name == "edit" {
			catalog.Tools[i] = toolcontract.MustWireJSON("apply_patch", false)
		}
	}
	catalog.Tools = append(catalog.Tools, toolcontract.MustWireJSON("view_image", false))
	result, err := json.Marshal(catalog)
	if err != nil {
		panic(err)
	}
	return result
}

// ClaudeFileNames describes only the Claude-facing file and search projection.
func ClaudeFileNames() []string { return []string{"Read", "Write", "Edit", "Glob", "Grep"} }

// ClaudeCatalog is used by the lazy Runner bridge before the sandbox is ready.
func ClaudeCatalog() json.RawMessage {
	var base struct{ Tools []json.RawMessage }
	if err := json.Unmarshal(Catalog, &base); err != nil {
		panic(err)
	}
	var tools []json.RawMessage
	for _, name := range ClaudeFileNames() {
		def, err := toolcontract.Load("claude_"+name, false)
		if err != nil {
			panic(err)
		}
		raw, err := json.Marshal(struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"inputSchema"`
		}{name, def.Description, def.InputSchema})
		if err != nil {
			panic(err)
		}
		tools = append(tools, raw)
	}
	for _, raw := range base.Tools {
		var spec struct{ Name string }
		if err := json.Unmarshal(raw, &spec); err != nil {
			panic(err)
		}
		if strings.HasPrefix(spec.Name, "bash_") {
			tools = append(tools, raw)
		}
	}
	result, err := json.Marshal(map[string][]json.RawMessage{"tools": tools})
	if err != nil {
		panic(err)
	}
	return result
}
