// Package compaction provides cross-harness context window resolution, budget
// monitoring, and structured rollover summary synthesis across Pi (Chat & Task),
// Codex, and Claude Code runtimes.
package compaction

import (
	"fmt"
	"strings"
)

const (
	DefaultContextWindow = 200_000

	StrategyNone               = "none"
	StrategyPiAsync            = "pi_async"
	StrategyPiTaskCompact      = "pi_task_compact"
	StrategyStructuredRollover = "structured_rollover"
)

type PreservedTaskCard struct {
	TaskID              string `json:"task_id"`
	Title               string `json:"title,omitempty"`
	State               string `json:"state,omitempty"`
	PlanVersion         int    `json:"plan_version,omitempty"`
	WaitingConfirmation bool   `json:"waiting_confirmation,omitempty"`
}

type BudgetInput struct {
	Harness         string
	Mode            string // "chat" or "task"
	ModelID         string
	ConfiguredLimit int
	EstimatedTokens int
	ThresholdRatio  float64 // Optional override in (0, 1); defaults to 0.75 (chat) / 0.80 (task)
}

type BudgetDecision struct {
	ContextWindow int
	UsageRatio    float64
	ShouldCompact bool
	Strategy      string
}

// ResolveContextWindow returns the effective model context window in tokens,
// honoring explicit ModelProfile configuration before inferring from model family.
func ResolveContextWindow(configured int, modelID string) int {
	if configured > 0 {
		return configured
	}
	id := strings.ToLower(strings.TrimSpace(modelID))
	switch {
	case strings.Contains(id, "gemini-2.5"), strings.Contains(id, "gemini-1.5"), strings.Contains(id, "gemini-2.0"),
		strings.Contains(id, "gpt-4.1"):
		return 1_000_000
	case strings.Contains(id, "claude-"):
		return 200_000
	case strings.Contains(id, "deepseek"), strings.Contains(id, "gpt-4o"), strings.Contains(id, "qwen"), strings.Contains(id, "o3"), strings.Contains(id, "o4"):
		return 128_000
	default:
		return DefaultContextWindow
	}
}

// EvaluateBudget decides whether a turn should compact context and which
// cross-harness compaction strategy applies.
func EvaluateBudget(in BudgetInput) BudgetDecision {
	window := ResolveContextWindow(in.ConfiguredLimit, in.ModelID)
	ratio := 0.0
	if window > 0 && in.EstimatedTokens > 0 {
		ratio = float64(in.EstimatedTokens) / float64(window)
	}
	threshold := in.ThresholdRatio
	if threshold <= 0 || threshold >= 1 {
		if in.Mode == "task" {
			threshold = 0.80
		} else {
			threshold = 0.75
		}
	}
	strategy := StrategyNone
	shouldCompact := ratio >= threshold
	if shouldCompact {
		switch strings.ToLower(strings.TrimSpace(in.Harness)) {
		case "", "pi":
			if in.Mode == "task" {
				strategy = StrategyPiTaskCompact
			} else {
				strategy = StrategyPiAsync
			}
		default:
			// Codex and Claude Code use structured rollover checkpoints so active
			// task card state survives context resets and engine restarts.
			strategy = StrategyStructuredRollover
		}
	}
	return BudgetDecision{
		ContextWindow: window,
		UsageRatio:    ratio,
		ShouldCompact: shouldCompact,
		Strategy:      strategy,
	}
}

// BuildRolloverPrompt synthesizes a deterministic continuation header preserving
// active task card invariants, plan versions, and prior compacted decisions.
func BuildRolloverPrompt(summary string, cards []PreservedTaskCard) string {
	var b strings.Builder
	b.WriteString("## Persisted Context Checkpoint\n")
	if len(cards) > 0 {
		b.WriteString("### Active Task Cards\n")
		for _, c := range cards {
			fmt.Fprintf(&b, "- task_id=%s", c.TaskID)
			if c.Title != "" {
				fmt.Fprintf(&b, " title=%q", c.Title)
			}
			if c.State != "" {
				fmt.Fprintf(&b, " state=%s", c.State)
			}
			if c.PlanVersion > 0 {
				fmt.Fprintf(&b, " plan_version=v%d", c.PlanVersion)
			}
			if c.WaitingConfirmation {
				b.WriteString(" waiting_confirmation=true")
			}
			b.WriteByte('\n')
		}
	}
	if trimmed := strings.TrimSpace(summary); trimmed != "" {
		b.WriteString("### Compacted History Summary\n")
		b.WriteString(trimmed)
		b.WriteByte('\n')
	}
	return b.String()
}
