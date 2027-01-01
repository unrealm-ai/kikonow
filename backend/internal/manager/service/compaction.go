package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

type PreservedTaskCard struct {
	TaskID              string `json:"task_id"`
	Title               string `json:"title,omitempty"`
	State               string `json:"state,omitempty"`
	PlanVersion         int    `json:"plan_version,omitempty"`
	WaitingConfirmation bool   `json:"waiting_confirmation,omitempty"`
}

type CompactionCheckpoint struct {
	ID                 string              `json:"id"`
	WorkspaceID        string              `json:"workspace_id"`
	SessionID          string              `json:"session_id"`
	AgentID            string              `json:"agent_id"`
	Harness            string              `json:"harness"`
	TurnCount          int                 `json:"turn_count"`
	EstimatedTokens    int                 `json:"estimated_tokens"`
	ContextWindow      int                 `json:"context_window"`
	Summary            string              `json:"summary"`
	PreservedTaskCards []PreservedTaskCard `json:"preserved_task_cards"`
	ExtractedMemoryIDs []string            `json:"extracted_memory_ids"`
	CreatedAt          time.Time           `json:"created_at"`
}

type SaveCompactionCheckpointInput struct {
	Harness            string                `json:"harness"`
	TurnCount          int                   `json:"turn_count"`
	EstimatedTokens    int                   `json:"estimated_tokens"`
	ContextWindow      int                   `json:"context_window"`
	Summary            string                `json:"summary"`
	PreservedTaskCards []PreservedTaskCard   `json:"preserved_task_cards,omitempty"`
	ExtractedMemories  []RememberMemoryInput `json:"extracted_memories,omitempty"`
}

type CompactionStore interface {
	SaveCompactionCheckpoint(context.Context, string, SaveCompactionCheckpointInput) (CompactionCheckpoint, error)
	LatestCompactionCheckpoint(context.Context, string) (*CompactionCheckpoint, error)
}

func ValidateSaveCompactionCheckpoint(in *SaveCompactionCheckpointInput) error {
	in.Harness = strings.TrimSpace(in.Harness)
	if in.Harness == "" {
		in.Harness = "pi"
	}
	if len(in.Harness) > 64 {
		return Fail("invalid_argument", 400, "Harness 名称无效")
	}
	in.Summary = strings.TrimSpace(in.Summary)
	if in.Summary == "" || utf8.RuneCountInString(in.Summary) > 16000 || strings.ContainsRune(in.Summary, 0) {
		return Fail("invalid_argument", 400, "压缩摘要不能为空且不超过16000字")
	}
	if in.TurnCount < 0 || in.EstimatedTokens < 0 {
		return Fail("invalid_argument", 400, "轮次或估算 Token 数量无效")
	}
	if in.ContextWindow <= 0 {
		in.ContextWindow = 200000
	}
	if len(in.ExtractedMemories) > 20 {
		return Fail("invalid_argument", 400, "单次压缩最多提取 20 条长期记忆")
	}
	for i := range in.ExtractedMemories {
		if err := ValidateRememberMemoryInput(&in.ExtractedMemories[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) compactionStore() (CompactionStore, error) {
	store, ok := s.Store.(CompactionStore)
	if !ok {
		return nil, Fail("compaction_unavailable", 503, "上下文压缩检查点服务不可用")
	}
	return store, nil
}

func (s *Service) SaveCompactionCheckpoint(ctx context.Context, sessionID string, in SaveCompactionCheckpointInput) (CompactionCheckpoint, error) {
	if !ValidID(sessionID) {
		return CompactionCheckpoint{}, Fail("invalid_argument", 400, "会话标识无效")
	}
	if err := ValidateSaveCompactionCheckpoint(&in); err != nil {
		return CompactionCheckpoint{}, err
	}
	store, err := s.compactionStore()
	if err != nil {
		return CompactionCheckpoint{}, err
	}
	return store.SaveCompactionCheckpoint(ctx, sessionID, in)
}

func (s *Service) LatestCompactionCheckpoint(ctx context.Context, sessionID string) (*CompactionCheckpoint, error) {
	if !ValidID(sessionID) {
		return nil, Fail("invalid_argument", 400, "会话标识无效")
	}
	store, err := s.compactionStore()
	if err != nil {
		return nil, err
	}
	return store.LatestCompactionCheckpoint(ctx, sessionID)
}
