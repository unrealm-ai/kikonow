package pi

import "github.com/unrealm-ai/kikonow/agent-engine/internal/harness"

// Pi RPC supplies usage on each assistant message_end, including tool calls.
// Ignore malformed counters and empty placeholders from unmetered providers.
func messageUsage(raw any) *harness.TokenUsage {
	m, _ := raw.(map[string]any)
	var u harness.TokenUsage
	for key, dst := range map[string]*int64{"input": &u.Input, "output": &u.Output, "cacheRead": &u.CacheRead, "cacheWrite": &u.CacheWrite} {
		v, present := m[key]
		if !present && (key == "cacheRead" || key == "cacheWrite") {
			continue
		}
		n, ok := v.(float64)
		if !ok || n < 0 || n > 1<<40 || float64(int64(n)) != n {
			return nil
		}
		*dst = int64(n)
	}
	if u == (harness.TokenUsage{}) {
		return nil
	}
	return &u
}
