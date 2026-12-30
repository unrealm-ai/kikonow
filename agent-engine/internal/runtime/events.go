// Package runtime executes one serial worker per assigned Session.
package runtime

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/harness"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/repository"
)

func NewID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

type toolState struct {
	ID, Status                        string
	Name, Title                       *string
	SourceKind                        string
	SourceName                        *string
	Number                            int
	Input, Output                     any
	InputKnown, OutputKnown, Terminal bool
	StartedAt, FinishedAt             *time.Time
}
type eventSink interface {
	Event(context.Context, repository.Work, repository.Turn, string, map[string]any) error
	ChannelFinal(context.Context, repository.Work, repository.Turn, map[string]any, []repository.ChannelParagraph) error
}

type eventWriter struct {
	workBoundary          string
	workUnresolved        bool
	humanRequest          string
	humanUnresolved       bool
	ctx                   context.Context
	store                 eventSink
	work                  repository.Work
	turn                  repository.Turn
	text                  strings.Builder
	tools                 map[string]*toolState
	err                   error
	answer                string
	intermediate          map[string]string
	allowNativeCommentary bool
}

func (e *eventWriter) update(u harness.Event) {
	if e.err != nil {
		return
	}
	kind := u.Kind
	switch kind {
	case harness.AssistantDelta:
		e.text.WriteString(u.Text)
		return
	case harness.AssistantMessage:
		e.turn.Usage.Observe(u.Usage)
		e.endMessage(u)
		return
	case harness.ToolStarted, harness.ToolUpdated, harness.ToolFinished:
	default:
		return
	}
	e.flush("completed")
	if e.err != nil {
		return
	}
	id := u.Tool.ID
	if id == "" {
		return
	}
	state := e.tools[id]
	if state == nil {
		state = &toolState{ID: NewID(), Number: len(e.tools) + 1, Status: "pending", SourceKind: "unknown"}
		e.tools[id] = state
	}
	if state.Terminal {
		return
	}
	if name := u.Tool.Name; u.Tool.NameKnown {
		state.Name, state.Title = &name, &name
	}
	if u.Tool.SourceKind != "" {
		state.SourceKind = u.Tool.SourceKind
	}
	if sourceName := u.Tool.SourceName; sourceName != "" {
		state.SourceName = &sourceName
	}
	state.Status = "running"
	if kind == harness.ToolFinished {
		state.Status = "completed"
		if u.Tool.Failed {
			state.Status = "failed"
		}
	}
	if input := u.Tool.Args; u.Tool.ArgsKnown {
		state.Input = input
		state.InputKnown = true
	}
	if output := u.Tool.Result; u.Tool.ResultKnown {
		state.Output = output
		state.OutputKnown = true
	} else if output := u.Tool.PartialResult; u.Tool.PartialResultKnown {
		state.Output = output
		state.OutputKnown = true
	}
	if state.Name != nil && (*state.Name == "mcp__task_progress__task_card_update_progress" || *state.Name == "task_card_update_progress") {
		// The authorized task event carries the committed plan. Tool diagnostics
		// (also visible on scoped share links) must not duplicate its contents.
		state.Input, state.Output = nil, nil
		state.InputKnown, state.OutputKnown = false, false
		e.publishTool(state)
		return
	}
	if state.Name != nil && (e.privateHumanTool(*state.Name, u, state) || e.privateWorkTool(*state.Name, u, state)) {
		e.publishTool(state)
		return
	}
	// Actual MCP origin is supplied by Pi's structured result metadata.
	if raw, ok := state.Output.(map[string]any); ok {
		if details, ok := raw["details"].(map[string]any); ok {
			tool, t := details["tool"].(string)
			server, s := details["server"].(string)
			if t && s {
				state.Name = &tool
				state.SourceKind = "mcp"
				state.SourceName = &server
			}
		}
	}
	e.publishTool(state)
}
func (e *eventWriter) privateHumanTool(name string, update harness.Event, state *toolState) bool {
	name, mcp := strings.CutPrefix(name, "mcp__"+humanMCPServer+"__")
	if tool, ok := strings.CutPrefix(name, "mcp__kiko_card_boundary__"); ok {
		name, mcp = tool, true
	}
	switch name {
	case "task_card_confirmation_request":
		raw, _ := update.Tool.Result.(map[string]any)
		details, _ := raw["details"].(map[string]any)
		if id, ok := details["human_request_id"].(string); ok && id != "" && state.Status == "completed" {
			e.humanRequest = id
		}
		if unresolved, _ := details["human_request_unresolved"].(bool); unresolved {
			e.humanUnresolved = true
		}
	case "task_card_confirmation_replace", "task_card_confirmation_list_candidates", "list_human_recipients", "task_card_confirmation_list", "task_card_confirmation_answer", "task_card_confirmation_receipt":
	default:
		return false
	}
	if mcp {
		server := humanMCPServer
		state.Name, state.Title = &name, &name
		state.SourceKind, state.SourceName = "mcp", &server
	}
	state.Input, state.Output = nil, nil
	state.InputKnown, state.OutputKnown = false, false
	return true
}

func (e *eventWriter) privateWorkTool(name string, update harness.Event, state *toolState) bool {
	server := workMCPServer
	name, mcp := strings.CutPrefix(name, "mcp__"+server+"__")
	if tool, ok := strings.CutPrefix(name, "mcp__kiko_card_boundary__"); ok {
		name, mcp, server = tool, true, "kiko_card_boundary"
	}
	switch name {
	case "task_card_handoff":
		raw, _ := update.Tool.Result.(map[string]any)
		details, _ := raw["details"].(map[string]any)
		if id, ok := details["work_boundary_id"].(string); ok && id != "" && state.Status == "completed" {
			e.workBoundary = id
		}
		if unresolved, _ := details["work_boundary_unresolved"].(bool); unresolved {
			e.workUnresolved = true
		}
	default:
		return false
	}
	if mcp {
		state.Name, state.Title = &name, &name
		state.SourceKind, state.SourceName = "mcp", &server
	}
	state.Input, state.Output = nil, nil
	state.InputKnown, state.OutputKnown = false, false
	return true
}

func (e *eventWriter) endMessage(u harness.Event) {
	// The finalized native message is authoritative, not its streamed deltas.
	e.text.Reset()
	e.text.WriteString(u.Text)
	status := "completed"
	if u.Interrupted {
		status = "interrupted"
	}
	// Pi closes the assistant message before starting its tool calls. Only
	// finalized user-facing text with a native continuation is eligible.
	if u.Commentary {
		// Codex explicitly marks completed commentary. Only a user chat
		// can deliver it; task, restricted-confirmation and report turns
		// must not publish this as a final response.
		if e.work.Mode == "chat" && !e.turn.Input.CorrectionOnly && e.allowNativeCommentary {
			e.flushMessage(status, true)
		} else {
			e.text.Reset()
		}
		return
	}
	if e.work.Mode == "chat" && !e.turn.Input.CorrectionOnly && status == "completed" && u.ContinuesWithTool {
		e.flushMessage(status, true)
		return
	}
	e.flush(status)
}

func (e *eventWriter) publishTool(state *toolState) {
	now := time.Now().UTC()
	if state.Status == "running" && state.StartedAt == nil {
		state.StartedAt = &now
	}
	kind := "agent.tool_use"
	var failure any
	if state.Status != "pending" && state.Status != "running" {
		kind = "agent.tool_result"
		state.Terminal = true
		if state.Status != "unknown" {
			state.FinishedAt = &now
		}
	}
	if state.Status == "failed" || state.Status == "unknown" {
		failure = map[string]string{"code": "tool_" + state.Status, "message": "上游工具未提供成功的确定结果"}
		if raw, ok := state.Output.(map[string]any); ok {
			if detail, ok := raw["content"].(map[string]string); ok && detail["error_code"] != "" {
				failure = map[string]string{"code": detail["error_code"], "message": "远程工具调用未成功，结果：" + detail["outcome"]}
			}
		}
	}
	inState, outState := "unavailable", "unavailable"
	if state.InputKnown {
		inState = "available"
	}
	if state.OutputKnown {
		outState = "available"
	}
	fields := map[string]any{"tool_use_id": state.ID, "call_no": strconv.Itoa(state.Number), "name": state.Name, "title": state.Title, "source": map[string]any{"kind": state.SourceKind, "name": state.SourceName}, "status": state.Status, "input": state.Input, "output": state.Output, "input_state": inState, "output_state": outState, "summary": nil, "error": failure, "started_at": state.StartedAt, "finished_at": state.FinishedAt}
	data, err := json.Marshal(fields)
	if err != nil {
		e.err = err
		return
	}
	if len(data) > 8<<20 {
		fields["input"] = nil
		fields["output"] = nil
		fields["input_state"] = "too_large"
		fields["output_state"] = "too_large"
	}
	e.err = e.store.Event(e.ctx, e.work, e.turn, kind, fields)
}
func (e *eventWriter) finish() {
	states := make([]*toolState, 0, len(e.tools))
	for _, s := range e.tools {
		if !s.Terminal {
			states = append(states, s)
		}
	}
	sort.Slice(states, func(i, j int) bool { return states[i].Number < states[j].Number })
	for _, s := range states {
		if e.err != nil {
			return
		}
		s.Status = "unknown"
		e.publishTool(s)
	}
}
func (e *eventWriter) flush(status string) { e.flushMessage(status, false) }

func (e *eventWriter) flushMessage(status string, intermediate bool) {
	if e.err != nil || e.text.Len() == 0 {
		return
	}
	text := e.text.String()
	e.text.Reset()
	kind := ""
	if intermediate {
		kind = "chat_intermediate"
	}
	var final []repository.ChannelParagraph
	if !intermediate && status == "completed" && e.turn.Input.ChannelPrincipalID != nil && len(e.intermediate) > 0 {
		for _, p := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
			if key := normalizedReplyText(p); key != "" {
				final = append(final, repository.ChannelParagraph{Text: p, Intermediate: e.intermediate[key]})
			}
		}
	}
	if intermediate || status == "completed" && len(e.intermediate) > 0 {
		text = uniqueReplyParagraphs(text, e.intermediate)
		if text == "" {
			if len(final) > 0 {
				e.err = e.store.ChannelFinal(e.ctx, e.work, e.turn, nil, final)
			}
			return
		}
	}
	fields := map[string]any{
		"message_id": NewID(), "status": status,
		"content": []any{map[string]string{"type": "text", "text": text}},
	}
	if kind != "" {
		fields["source_kind"] = kind
	} else {
		e.answer = text
	}
	if len(final) > 0 {
		e.err = e.store.ChannelFinal(e.ctx, e.work, e.turn, fields, final)
		return
	}
	e.err = e.store.Event(e.ctx, e.work, e.turn, "agent.message", fields)
	if intermediate && fields["source_kind"] == nil {
		e.answer = text
	}
	// Store may clear the marker for a non-user input. Track only genuine
	// early replies; retaining normal history is not a publication receipt.
	if e.err == nil && fields["source_kind"] == "chat_intermediate" {
		if e.intermediate == nil {
			e.intermediate = make(map[string]string)
		}
		for _, p := range strings.Split(text, "\n\n") {
			e.intermediate[normalizedReplyText(p)], _ = fields["message_id"].(string)
		}
	}
}

func normalizedReplyText(v string) string { return strings.Join(strings.Fields(v), " ") }

func uniqueReplyParagraphs(text string, seen map[string]string) string {
	parts := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n")
	out := parts[:0]
	for _, p := range parts {
		key := normalizedReplyText(p)
		if _, repeated := seen[key]; !repeated && key != "" {
			out = append(out, p)
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n\n"))
}
