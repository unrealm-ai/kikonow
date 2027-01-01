package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func (s *Store) SaveCompactionCheckpoint(ctx context.Context, sessionID string, in service.SaveCompactionCheckpointInput) (service.CompactionCheckpoint, error) {
	var out service.CompactionCheckpoint
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	var workspaceID, agentID string
	err = tx.QueryRowContext(ctx, `SELECT workspace_id,agent_id FROM manager_sessions WHERE id=$1 FOR SHARE`, sessionID).
		Scan(&workspaceID, &agentID)
	if err != nil {
		return out, visibleError(err)
	}
	cards := in.PreservedTaskCards
	if cards == nil {
		cards = []service.PreservedTaskCard{}
	}
	cardsJSON, err := json.Marshal(cards)
	if err != nil {
		return out, err
	}
	checkpointID := service.NewID()
	extractedIDs := make([]string, 0, len(in.ExtractedMemories))
	for _, mem := range in.ExtractedMemories {
		if len(mem.SourceRef) == 0 || string(mem.SourceRef) == "{}" {
			refJSON, marshalErr := json.Marshal(map[string]string{
				"kind":          "compaction_checkpoint",
				"session_id":    sessionID,
				"checkpoint_id": checkpointID,
			})
			if marshalErr != nil {
				return out, marshalErr
			}
			mem.SourceRef = refJSON
		}
		saved, upsertErr := upsertEmployeeMemoryTx(ctx, tx, workspaceID, "", agentID, mem)
		if upsertErr != nil {
			return out, upsertErr
		}
		extractedIDs = append(extractedIDs, saved.ID)
	}
	idsJSON, err := json.Marshal(extractedIDs)
	if err != nil {
		return out, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO manager_session_compaction_checkpoints(
 id,workspace_id,session_id,agent_id,harness,turn_count,estimated_tokens,context_window,summary,preserved_task_cards,extracted_memory_ids)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,ARRAY(SELECT (jsonb_array_elements_text($11::jsonb))::uuid))
 RETURNING created_at`,
		checkpointID, workspaceID, sessionID, agentID, in.Harness, in.TurnCount, in.EstimatedTokens,
		in.ContextWindow, in.Summary, cardsJSON, idsJSON).Scan(&out.CreatedAt)
	if err != nil {
		return out, err
	}
	out.ID, out.WorkspaceID, out.SessionID, out.AgentID = checkpointID, workspaceID, sessionID, agentID
	out.Harness, out.TurnCount, out.EstimatedTokens, out.ContextWindow = in.Harness, in.TurnCount, in.EstimatedTokens, in.ContextWindow
	out.Summary, out.PreservedTaskCards, out.ExtractedMemoryIDs = in.Summary, cards, extractedIDs
	return out, tx.Commit()
}

func (s *Store) LatestCompactionCheckpoint(ctx context.Context, sessionID string) (*service.CompactionCheckpoint, error) {
	var out service.CompactionCheckpoint
	var rawCards, rawMemIDs []byte
	err := s.DB.QueryRowContext(ctx, `SELECT id,workspace_id,session_id,agent_id,harness,turn_count,estimated_tokens,context_window,summary,
 preserved_task_cards,COALESCE(to_jsonb(extracted_memory_ids),'[]'::jsonb),created_at
 FROM manager_session_compaction_checkpoints
 WHERE session_id=$1 ORDER BY created_at DESC, id DESC LIMIT 1`, sessionID).
		Scan(&out.ID, &out.WorkspaceID, &out.SessionID, &out.AgentID, &out.Harness, &out.TurnCount, &out.EstimatedTokens,
			&out.ContextWindow, &out.Summary, &rawCards, &rawMemIDs, &out.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out.PreservedTaskCards = []service.PreservedTaskCard{}
	if len(rawCards) > 0 {
		if err = json.Unmarshal(rawCards, &out.PreservedTaskCards); err != nil {
			return nil, err
		}
	}
	if out.ExtractedMemoryIDs, err = unmarshalStringSlice(rawMemIDs); err != nil {
		return nil, err
	}
	return &out, nil
}
