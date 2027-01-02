//go:build !device_demo

package runtime

import (
	"testing"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/codexlab"
)

func TestCodexDeviceDisabledInNormalBuild(t *testing.T) {
	b, work, turn, cfg := deviceProjectionFixture(t)
	servers := map[string]codexlab.MCPServer{}
	projectCodexDevice(b, work, turn, cfg, servers)
	if len(servers) != 0 {
		t.Fatal("normal build exposed a device route")
	}
}
