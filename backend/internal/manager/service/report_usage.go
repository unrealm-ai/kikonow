package service

import (
	"encoding/json"
	"time"
)

// ReportUsage never promotes absent or malformed usage to a zero-cost call.
type ReportUsage struct {
	Source     string `json:"source"`
	State      string `json:"state"`
	Input      *int64 `json:"input_tokens"`
	Output     *int64 `json:"output_tokens"`
	CacheRead  *int64 `json:"cache_read_tokens"`
	CacheWrite *int64 `json:"cache_write_tokens"`
	Partial    bool   `json:"partial,omitempty"`
}

func NewReportUsage(source string) ReportUsage {
	return ReportUsage{Source: source, State: "unavailable"}
}

func (u *ReportUsage) Add(raw []byte) {
	var v ReportUsage
	if json.Unmarshal(raw, &v) != nil || !validCount(v.Input) || !validCount(v.Output) || !validCount(v.CacheRead) || !validCount(v.CacheWrite) {
		u.Partial = true
		if u.Input != nil {
			u.State = "partial"
		}
		return
	}
	if u.Input == nil {
		u.Input, u.Output, u.CacheRead, u.CacheWrite = new(int64), new(int64), new(int64), new(int64)
	}
	*u.Input += *v.Input
	*u.Output += *v.Output
	*u.CacheRead += *v.CacheRead
	*u.CacheWrite += *v.CacheWrite
	u.Partial = u.Partial || v.Partial
	u.State = "complete"
	if u.Partial {
		u.State = "partial"
	}
}

func validCount(n *int64) bool { return n != nil && *n >= 0 && *n <= 1<<50 }

type ReportMetrics struct {
	Turns        int    `json:"turn_count"`
	Elapsed      *int64 `json:"elapsed_ms"`
	FirstMessage *int64 `json:"first_message_ms"`
	FirstToken   *int64 `json:"first_token_ms"`
}

func ElapsedMillis(start, end *time.Time) *int64 {
	if start == nil || end == nil || end.Before(*start) {
		return nil
	}
	n := end.Sub(*start).Milliseconds()
	return &n
}
