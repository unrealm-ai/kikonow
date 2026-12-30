package harness

import "encoding/json"

// TokenUsage contains disjoint counters from a single completed model message.
// It never contains the prompt, provider metadata or billing information.
type TokenUsage struct {
	Input      int64 `json:"input_tokens"`
	Output     int64 `json:"output_tokens"`
	CacheRead  int64 `json:"cache_read_tokens"`
	CacheWrite int64 `json:"cache_write_tokens"`
}

// TurnUsage belongs to one serial event writer, then travels with the turn
// into the existing completion transaction. Completion retries replace totals.
type TurnUsage struct {
	TokenUsage
	seen, missing bool
}

func (u *TurnUsage) Observe(v *TokenUsage) {
	if u == nil {
		return
	}
	if v == nil {
		u.missing = true
		return
	}
	u.seen = true
	u.Input += v.Input
	u.Output += v.Output
	u.CacheRead += v.CacheRead
	u.CacheWrite += v.CacheWrite
}

func (u *TurnUsage) JSON() []byte {
	if u == nil || !u.seen {
		return nil
	}
	body, err := json.Marshal(struct {
		TokenUsage
		Partial bool `json:"partial,omitempty"`
	}{u.TokenUsage, u.missing})
	if err != nil {
		return nil
	}
	return body
}
