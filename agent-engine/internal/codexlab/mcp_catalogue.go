package codexlab

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

type mcpCatalogueKey struct{}

const maxMCPCatalogue = 16 << 20

// Re-project discovery as well as enforcing tools/call. Native clients that
// lack a per-server tool whitelist must still never receive ungranted schemas.
func filterMCPToolCatalogue(res *http.Response, allowed []string) error {
	if res.StatusCode != http.StatusOK {
		return nil
	}
	defer res.Body.Close() //nolint:errcheck // The upstream read result takes precedence over cleanup.
	var raw []byte
	kind, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil {
		return errors.New("invalid MCP catalogue content type")
	}
	switch kind {
	case "application/json":
		b, err := io.ReadAll(io.LimitReader(res.Body, maxMCPCatalogue+1))
		if err != nil || len(b) > maxMCPCatalogue {
			return errors.New("invalid MCP catalogue body")
		}
		raw = b
	case "text/event-stream":
		var err error
		raw, err = mcpCatalogueEvent(res.Body)
		if err != nil {
			return err
		}
	default:
		return errors.New("invalid MCP catalogue content type")
	}
	out, err := projectCatalogue(raw, allowed)
	if err != nil {
		return err
	}
	if kind == "text/event-stream" {
		out = []byte("event: message\ndata: " + string(out) + "\n\n")
	}
	res.Body = io.NopCloser(bytes.NewReader(out))
	res.ContentLength = int64(len(out))
	res.Header.Del("Transfer-Encoding")
	res.TransferEncoding = nil
	res.Header.Set("Content-Length", strconv.Itoa(len(out)))
	return nil
}

func projectCatalogue(raw []byte, allowed []string) ([]byte, error) {
	var reply map[string]json.RawMessage
	if json.Unmarshal(raw, &reply) != nil || len(reply["id"]) == 0 {
		return nil, errors.New("invalid MCP catalogue response")
	}
	if len(reply["error"]) != 0 {
		return json.Marshal(reply)
	}
	var result map[string]json.RawMessage
	if json.Unmarshal(reply["result"], &result) != nil || len(result["tools"]) == 0 {
		return nil, errors.New("invalid MCP catalogue result")
	}
	var tools []json.RawMessage
	if json.Unmarshal(result["tools"], &tools) != nil {
		return nil, errors.New("invalid MCP catalogue tools")
	}
	visible := make([]json.RawMessage, 0, len(tools))
	for _, raw := range tools {
		var tool struct{ Name string }
		if json.Unmarshal(raw, &tool) != nil || tool.Name == "" {
			return nil, errors.New("invalid MCP tool definition")
		}
		if slices.Contains(allowed, tool.Name) {
			visible = append(visible, raw)
		}
	}
	toolJSON, err := json.Marshal(visible)
	if err != nil {
		return nil, err
	}
	result["tools"] = toolJSON
	resultJSON, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	reply["result"] = resultJSON
	return json.Marshal(reply)
}

func mcpCatalogueEvent(body io.Reader) ([]byte, error) {
	scan := bufio.NewScanner(io.LimitReader(body, maxMCPCatalogue+1))
	scan.Buffer(make([]byte, 4096), maxMCPCatalogue)
	var data strings.Builder
	for scan.Scan() {
		if line := scan.Text(); strings.HasPrefix(line, "data:") {
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		} else if line == "" && data.Len() > 0 {
			var event map[string]json.RawMessage
			raw := []byte(data.String())
			if json.Unmarshal(raw, &event) == nil && len(event["id"]) != 0 &&
				(len(event["result"]) != 0 || len(event["error"]) != 0) {
				return raw, nil
			}
			data.Reset()
		}
	}
	return nil, errors.New("MCP catalogue event missing response")
}
