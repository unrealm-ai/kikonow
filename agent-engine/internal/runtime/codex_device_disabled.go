//go:build !device_demo

package runtime

import (
	"github.com/unrealm-ai/kikonow/agent-engine/internal/codexlab"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikonow/agent-engine/internal/repository"
)

func projectCodexDevice(*integration.Backend, repository.Work, repository.Turn, integration.HarnessConfig, map[string]codexlab.MCPServer) {
}
