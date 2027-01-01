package workitems

import (
	"context"
	"errors"
	"net/http"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

type memoryMCPStore interface {
	service.EmployeeMemoryStore
	ResolvePlanMCPScope(context.Context, service.WorkScope) (service.PlanMCPScope, error)
}

func registerMemoryServer(mux *http.ServeMux, rawStore service.WorkToolStore, secret string) error {
	store, ok := rawStore.(memoryMCPStore)
	if !ok {
		return nil
	}
	srv, err := buildMemoryServer(store)
	if err != nil {
		return err
	}
	mux.Handle("/mcp/work-items/memory", scopedHandler(srv, secret, "mcp-memory", service.WorkInputHeader))
	return nil
}

func buildMemoryServer(store memoryMCPStore) (*sdk.Server, error) {
	server := sdk.NewServer(&sdk.Implementation{Name: "employee_memory", Version: "1.0.0"}, nil)

	rememberSpec, err := loadCardTool("memory_remember", true)
	if err != nil {
		return nil, err
	}
	sdk.AddTool(server, rememberSpec, func(ctx context.Context, _ *sdk.CallToolRequest, args service.RememberMemoryInput) (*sdk.CallToolResult, any, error) {
		scope, ok := ctx.Value(scopeKey{}).(service.WorkScope)
		if !ok {
			return nil, nil, errors.New("unauthenticated")
		}
		resolved, err := store.ResolvePlanMCPScope(ctx, scope)
		if err != nil {
			return mcpErrorResult(err)
		}
		if err = service.ValidateRememberMemoryInput(&args); err != nil {
			return mcpErrorResult(err)
		}
		out, err := store.UpsertEmployeeMemory(ctx, resolved.WorkspaceID, "", resolved.AgentID, args)
		if err != nil {
			return mcpErrorResult(err)
		}
		return nil, out, nil
	})

	searchSpec, err := loadCardTool("memory_search", true)
	if err != nil {
		return nil, err
	}
	sdk.AddTool(server, searchSpec, func(ctx context.Context, _ *sdk.CallToolRequest, args service.MemorySearchQuery) (*sdk.CallToolResult, any, error) {
		scope, ok := ctx.Value(scopeKey{}).(service.WorkScope)
		if !ok {
			return nil, nil, errors.New("unauthenticated")
		}
		resolved, err := store.ResolvePlanMCPScope(ctx, scope)
		if err != nil {
			return mcpErrorResult(err)
		}
		items, err := store.SearchEmployeeMemories(ctx, resolved.WorkspaceID, "", resolved.AgentID, args)
		if err != nil {
			return mcpErrorResult(err)
		}
		return nil, map[string]any{"items": items}, nil
	})

	recallSpec, err := loadCardTool("memory_recall_tasks", true)
	if err != nil {
		return nil, err
	}
	type recallArgs struct {
		Query string `json:"query,omitempty"`
		Limit int    `json:"limit,omitempty"`
	}
	sdk.AddTool(server, recallSpec, func(ctx context.Context, _ *sdk.CallToolRequest, args recallArgs) (*sdk.CallToolResult, any, error) {
		scope, ok := ctx.Value(scopeKey{}).(service.WorkScope)
		if !ok {
			return nil, nil, errors.New("unauthenticated")
		}
		resolved, err := store.ResolvePlanMCPScope(ctx, scope)
		if err != nil {
			return mcpErrorResult(err)
		}
		lim := args.Limit
		if lim <= 0 {
			lim = 10
		}
		if lim > 30 {
			lim = 30
		}
		items, err := store.RecallEmployeeTaskMemories(ctx, resolved.WorkspaceID, "", resolved.AgentID, args.Query, lim)
		if err != nil {
			return mcpErrorResult(err)
		}
		return nil, map[string]any{"items": items}, nil
	})

	orgSpec, err := loadCardTool("org_lookup", true)
	if err != nil {
		return nil, err
	}
	type orgArgs struct {
		Query string `json:"query,omitempty"`
		Kind  string `json:"kind,omitempty"`
		Limit int    `json:"limit,omitempty"`
	}
	sdk.AddTool(server, orgSpec, func(ctx context.Context, _ *sdk.CallToolRequest, args orgArgs) (*sdk.CallToolResult, any, error) {
		scope, ok := ctx.Value(scopeKey{}).(service.WorkScope)
		if !ok {
			return nil, nil, errors.New("unauthenticated")
		}
		resolved, err := store.ResolvePlanMCPScope(ctx, scope)
		if err != nil {
			return mcpErrorResult(err)
		}
		kind := args.Kind
		if kind == "" {
			kind = "all"
		}
		lim := args.Limit
		if lim <= 0 {
			lim = 15
		}
		if lim > 50 {
			lim = 50
		}
		out, err := store.LookupWorkspaceOrg(ctx, resolved.WorkspaceID, "", args.Query, kind, lim)
		if err != nil {
			return mcpErrorResult(err)
		}
		return nil, out, nil
	})

	return server, nil
}
