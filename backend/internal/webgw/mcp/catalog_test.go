package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUpdateAgentCatalogDescribesSupportedReasoningEffort(t *testing.T) {
	var ops []struct {
		Name   string
		Schema struct {
			Properties struct {
				Body struct {
					Properties map[string]map[string]any
				}
			}
		}
	}
	if err := json.Unmarshal(catalog, &ops); err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.Name != "update_agent" {
			continue
		}
		effort := op.Schema.Properties.Body.Properties["reasoning_effort"]
		description, _ := effort["description"].(string)
		if len(effort) != 3 || effort["type"] != "string" || effort["pattern"] != "^([a-z][a-z0-9_-]{0,31})?$" {
			t.Fatalf("unexpected reasoning_effort schema: %v", effort)
		}
		for _, text := range []string{
			"Pi (off, minimal, low, medium, high, xhigh, max)",
			"Claude Code (low, medium, high, xhigh, max)",
			"API Codex (low, medium, high, xhigh)",
			"local Codex catalog options; empty resets to default",
		} {
			if !strings.Contains(description, text) {
				t.Errorf("missing %q in description %q", text, description)
			}
		}
		return
	}
	t.Fatal("update_agent missing from workspace MCP catalog")
}
