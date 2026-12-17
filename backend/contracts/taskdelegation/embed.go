// Package taskdelegation owns the registered MCP tool catalogue and its order.
package taskdelegation

import (
	_ "embed"
	"encoding/json"
	toolcontract "github.com/unrealm-ai/kikoteam/contracts/mcp"
)

//go:embed names.json
var namesJSON []byte

var Tools = buildCatalog()

func buildCatalog() []byte {
	var names []string
	if err := json.Unmarshal(namesJSON, &names); err != nil {
		panic(err)
	}
	definitions := make([]json.RawMessage, 0, len(names))
	for _, name := range names {
		definitions = append(definitions, toolcontract.MustWireJSON(name, false))
	}
	data, err := json.Marshal(definitions)
	if err != nil {
		panic(err)
	}
	return data
}
