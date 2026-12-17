package claudecode

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/harness"
)

type content struct {
	Type, ID, Name, Text string
	Input                any
	Content              any
	ToolUseID            string `json:"tool_use_id"`
	IsError              bool   `json:"is_error"`
}

type toolOrigin struct {
	server string
	tool   string
}

type toolUseMeta struct {
	ID                string `json:"id"`
	ServerDisplayName string `json:"server_display_name"`
	ToolName          string `json:"tool_name"`
}

type initMCPServer struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

type packet struct {
	Type, Subtype, State string
	CommandUUID          string `json:"command_uuid"`
	Result               json.RawMessage
	SessionID            string `json:"session_id"`
	IsError              bool   `json:"is_error"`
	Message, Event       json.RawMessage
	ToolUseMeta          []toolUseMeta   `json:"tool_use_meta"`
	ToolUseResult        json.RawMessage `json:"tool_use_result"`
	UserMessageUUIDs     []string        `json:"user_message_uuids"`
	Tools                []string        `json:"tools"`
	MCPServers           []initMCPServer `json:"mcp_servers"`
}

type modelEvent struct {
	Type  string
	Delta struct{ Type, Text string }
}

type modelMessage struct {
	Content    json.RawMessage
	StopReason string `json:"stop_reason"`
}

type turnReader struct {
	id, prompt, answer string
	accepted           func()
	emit               func(harness.Event)
	admitted, result   bool
	terminalErr        error
	stream             *streamInput
	onResult           func(packet)
	resultSeen         bool
	required           map[string][]string
	origins            map[string]toolOrigin
	servers            []string
	tools              map[string]toolOrigin
}

func configuredToolOrigins(servers map[string]Server) (map[string]toolOrigin, []string) {
	if len(servers) == 0 {
		return nil, nil
	}
	origins := make(map[string]toolOrigin)
	names := make([]string, 0, len(servers))
	for server, cfg := range servers {
		names = append(names, server)
		for _, tool := range cfg.Tools {
			origins["mcp__"+server+"__"+tool] = toolOrigin{server: server, tool: tool}
		}
		for _, tool := range cfg.Required {
			origins["mcp__"+server+"__"+tool] = toolOrigin{server: server, tool: tool}
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	return origins, names
}

func requiredServers(servers map[string]Server) map[string][]string {
	var out map[string][]string
	for name, srv := range servers {
		if len(srv.Required) == 0 {
			continue
		}
		if out == nil {
			out = make(map[string][]string)
		}
		out[name] = append([]string(nil), srv.Required...)
	}
	return out
}

func newTurnReader(id, prompt string, accepted func(), emit func(harness.Event)) *turnReader {
	if accepted == nil {
		accepted = func() {}
	}
	if emit == nil {
		emit = func(harness.Event) {}
	}
	return &turnReader{id: id, prompt: prompt, accepted: accepted, emit: emit}
}

func (r *turnReader) admit() {
	if r.admitted {
		return
	}
	r.admitted = true
	r.accepted()
	r.emit(harness.Event{Kind: harness.UserMessage, Text: r.prompt, UserTextKnown: true})
}

func (r *turnReader) event(raw []byte) error {
	var p packet
	if err := json.Unmarshal(raw, &p); err != nil {
		return errors.New("invalid Claude Code event stream")
	}
	if p.SessionID != "" && p.SessionID != r.id {
		return errors.New("Claude Code native session identity mismatch")
	}
	if r.resultSeen && p.Type != "command_lifecycle" {
		return nil
	}
	switch p.Type {
	case "system":
		if p.Subtype == "init" {
			if err := r.verifyInitMCP(p); err != nil {
				return err
			}
		}
	case "command_lifecycle":
		if r.stream != nil {
			r.stream.lifecycle(p)
		}
	case "stream_event":
		var stream modelEvent
		if err := json.Unmarshal(p.Event, &stream); err != nil {
			return errors.New("invalid Claude Code model stream event")
		}
		if stream.Type == "message_start" {
			r.admit()
			if r.stream != nil {
				r.stream.admit(r.emit)
			}
		}
		if stream.Type == "content_block_delta" && stream.Delta.Type == "text_delta" {
			r.admit()
			r.emit(harness.Event{Kind: harness.AssistantDelta, Text: stream.Delta.Text})
		}
	case "assistant", "user":
		var message modelMessage
		if err := json.Unmarshal(p.Message, &message); err != nil {
			return errors.New("invalid Claude Code message event")
		}
		items, err := parseContent(message.Content)
		if err != nil {
			return err
		}
		if p.Type == "assistant" {
			r.assistant(items, message.StopReason, p.ToolUseMeta)
		} else {
			r.toolResults(items, p.ToolUseResult)
		}
	case "result":
		r.resultSeen = true
		if r.onResult != nil {
			r.onResult(p)
		}
		if p.IsError || p.Subtype != "success" {
			r.terminalErr = harness.ErrModelFailed
			if p.Subtype == "error_max_turns" {
				r.terminalErr = harness.ErrOutputTruncated
			}
			break
		}
		r.admit()
		if len(p.Result) != 0 && json.Unmarshal(p.Result, &r.answer) != nil {
			return errors.New("invalid Claude Code result")
		}
		r.result = true
		r.emit(harness.Event{Kind: harness.TurnSettled})
	}
	return nil
}

func (r *turnReader) assistant(items []content, stopReason string, meta []toolUseMeta) {
	r.admit()
	var text strings.Builder
	hasTools := false
	for _, item := range items {
		if item.Type == "text" {
			text.WriteString(item.Text)
		}
		if item.Type == "tool_use" {
			hasTools = true
		}
	}
	if text.Len() > 0 {
		r.emit(harness.Event{Kind: harness.AssistantMessage, Text: text.String(), ContinuesWithTool: hasTools})
	}
	if stopReason == "max_tokens" {
		r.terminalErr = harness.ErrOutputTruncated
	}
	var metaByID map[string]toolUseMeta
	if len(meta) > 0 {
		metaByID = make(map[string]toolUseMeta, len(meta))
		for _, m := range meta {
			if m.ID != "" {
				metaByID[m.ID] = m
			}
		}
	}
	for _, item := range items {
		if item.Type != "tool_use" {
			continue
		}
		m, hasMeta := metaByID[item.ID]
		var mp *toolUseMeta
		if hasMeta {
			mp = &m
		}
		origin := r.resolveOrigin(item.Name, mp)
		if item.ID != "" {
			if r.tools == nil {
				r.tools = make(map[string]toolOrigin)
			}
			r.tools[item.ID] = origin
		}
		ev := harness.ToolEvent{ID: item.ID, Name: origin.tool, NameKnown: origin.tool != "", Args: item.Input, ArgsKnown: item.Input != nil}
		if origin.server != "" {
			ev.SourceKind, ev.SourceName = "mcp", origin.server
		}
		r.emit(harness.Event{Kind: harness.ToolStarted, Tool: ev})
	}
}

func (r *turnReader) toolResults(items []content, rawResult json.RawMessage) {
	count := 0
	for _, item := range items {
		if item.Type == "tool_result" {
			count++
		}
	}
	var structured any
	if count == 1 && len(rawResult) > 0 {
		var envelope struct {
			StructuredContent any `json:"structuredContent"`
		}
		if json.Unmarshal(rawResult, &envelope) == nil && envelope.StructuredContent != nil {
			structured = envelope.StructuredContent
		}
	}
	for _, item := range items {
		if item.Type != "tool_result" {
			continue
		}
		origin, known := r.tools[item.ToolUseID]
		ev := harness.ToolEvent{ID: item.ToolUseID, Failed: item.IsError}
		if known {
			ev.Name, ev.NameKnown = origin.tool, origin.tool != ""
			if origin.server != "" {
				ev.SourceKind, ev.SourceName = "mcp", origin.server
			}
		}
		if item.Content != nil || structured != nil || item.IsError {
			payload := map[string]any{"content": normalizeToolContent(item.Content)}
			if structured != nil {
				payload["structuredContent"] = structured
			}
			if item.IsError {
				payload["isError"] = true
			}
			if known && origin.server != "" && origin.tool != "" {
				payload["details"] = map[string]any{"server": origin.server, "tool": origin.tool}
			}
			ev.Result, ev.ResultKnown = payload, true
		}
		r.emit(harness.Event{Kind: harness.ToolFinished, Tool: ev})
	}
}

func (r *turnReader) resolveOrigin(raw string, meta *toolUseMeta) toolOrigin {
	if origin, ok := r.origins[raw]; ok {
		return origin
	}
	if meta != nil && meta.ServerDisplayName != "" && meta.ToolName != "" && raw == "mcp__"+meta.ServerDisplayName+"__"+meta.ToolName {
		return toolOrigin{server: meta.ServerDisplayName, tool: meta.ToolName}
	}
	if rest, ok := strings.CutPrefix(raw, "mcp__"); ok {
		for _, server := range r.servers {
			if tool, matched := strings.CutPrefix(rest, server+"__"); matched && tool != "" {
				return toolOrigin{server: server, tool: tool}
			}
		}
		if server, tool, split := strings.Cut(rest, "__"); split && server != "" && tool != "" {
			return toolOrigin{server: server, tool: tool}
		}
	}
	return toolOrigin{tool: raw}
}

func normalizeToolContent(v any) any {
	switch value := v.(type) {
	case nil:
		return []any{}
	case string:
		if value == "" {
			return []any{}
		}
		return []any{map[string]any{"type": "text", "text": value}}
	default:
		return v
	}
}

func (r *turnReader) verifyInitMCP(p packet) error {
	if len(r.required) == 0 {
		return nil
	}
	status := make(map[string]string, len(p.MCPServers))
	for _, srv := range p.MCPServers {
		status[srv.Name] = srv.Status
	}
	var names []string
	for name := range r.required {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if status[name] != "connected" {
			return &MissingMCPServerError{Server: name, Cause: fmt.Errorf("native MCP status %q", status[name])}
		}
		for _, tool := range r.required[name] {
			if !slices.Contains(p.Tools, "mcp__"+name+"__"+tool) {
				return &MissingMCPServerError{Server: name, Cause: fmt.Errorf("native init missing tool %s", tool)}
			}
		}
	}
	return nil
}

// Recent runtimes may echo the admitted root next to tool result messages.
// An echoed user string is not a ToolResult and must not change admission.
func parseContent(raw json.RawMessage) ([]content, error) {
	if len(raw) == 0 || raw[0] != '[' {
		return nil, nil
	}
	var items []content
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, errors.New("invalid Claude Code content blocks")
	}
	return items, nil
}
