module github.com/unrealm-ai/kikonow/agent-engine

go 1.27.0

require (
	github.com/gorilla/websocket v1.5.3
	github.com/jackc/pgx/v5 v5.13.0
	github.com/unrealm-ai/kikonow/contracts/environment v0.0.0
	github.com/unrealm-ai/kikonow/contracts/mcp v0.0.0
	github.com/unrealm-ai/kikonow/contracts/prompts v0.0.0
	github.com/unrealm-ai/kikonow/shared/localcodex v0.0.0
	go.yaml.in/yaml/v3 v3.0.6
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	golang.org/x/sync v0.22.0 // indirect
	golang.org/x/text v0.41.0 // indirect
)

replace (
	github.com/unrealm-ai/kikonow/contracts/environment => ../contracts/environment
	github.com/unrealm-ai/kikonow/contracts/mcp => ../contracts/mcp
	github.com/unrealm-ai/kikonow/contracts/prompts => ../contracts/prompts
	github.com/unrealm-ai/kikonow/shared/localcodex => ../shared/localcodex
)
