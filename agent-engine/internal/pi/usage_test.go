package pi

import (
	"encoding/json"
	"testing"

	"github.com/unrealm-ai/kikonow/agent-engine/internal/harness"
)

func TestTurnUsageProjection(t *testing.T) {
	var u harness.TurnUsage
	if u.JSON() != nil {
		t.Fatal("missing usage must stay unknown")
	}
	for _, raw := range []any{nil, map[string]any{"input": -1.0, "output": 1.0}, map[string]any{"input": 0.0, "output": 0.0}, map[string]any{"input": 1.5, "output": 3.0}} {
		if messageUsage(raw) != nil {
			t.Fatal("invalid counters accepted")
		}
	}
	for _, raw := range []any{map[string]any{"input": 10.0, "output": 2.0, "cacheRead": 3.0, "cost": "omit"}, nil, map[string]any{"input": 5.0, "output": 4.0, "cacheWrite": 7.0}} {
		ev, ok := ProjectUpdate(Update{"type": "message_end", "message": map[string]any{"role": "assistant", "usage": raw}})
		if !ok {
			t.Fatal("assistant completion was dropped")
		}
		u.Observe(ev.Usage)
	}
	var got map[string]any
	if err := json.Unmarshal(u.JSON(), &got); err != nil || len(got) != 5 || got["input_tokens"] != 15.0 || got["output_tokens"] != 6.0 || got["cache_read_tokens"] != 3.0 || got["cache_write_tokens"] != 7.0 || got["partial"] != true {
		t.Fatalf("unexpected aggregate %s", u.JSON())
	}
	first := string(u.JSON())
	if first != string(u.JSON()) {
		t.Fatal("non-idempotent serialization")
	}
}
