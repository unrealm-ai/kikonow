package repository

import (
	"context"
	"errors"
)

// Only a completed main-chat Agent response (not the Runner event) can become a
// message. Pin replies to the Inbox authorized by the original user input.
// Materialization is intentional: authorization functions are expensive on
// historical inputs. Resolve the relational candidates (including deduplication
// and the optional Turn filter) before evaluating their current permissions.
const channelProcessReplyCandidate = `WITH candidates AS MATERIALIZED (
 SELECT t.id AS turn_id,i.session_id,t.finished_at,t.result_summary,n.id AS inbox_id,
 n.binding_id,n.connection_generation,b.provider,i.id AS callback_input_id,n.input_id AS origin_input_id,
 n.principal_id,n.conversation_id
 FROM manager_turns t JOIN manager_inputs i ON i.id=t.input_id
 JOIN manager_process_completions p ON (p.session_id,p.process_id)=(i.session_id,i.process_completion_id)
 JOIN manager_sessions s ON s.id=i.session_id
 JOIN manager_channel_inbox n ON n.input_id=p.reply_origin_input_id AND n.conversation_id=s.conversation_id
 JOIN platform_channel_bindings b ON b.id=n.binding_id
 WHERE s.mode='chat' AND t.status='completed' AND n.status='accepted'
 AND btrim(COALESCE(t.result_summary,''))<>''
 AND i.channel_principal_id=n.principal_id AND i.channel_generation=n.connection_generation
 AND NOT EXISTS(SELECT FROM manager_channel_deliveries d WHERE d.inbox_id=n.id AND d.kind='process_reply:'||t.id::text)`

const channelProcessReplyAuthorization = ` FROM candidates
 WHERE manager_runtime_input_actor_allowed(callback_input_id) AND manager_runtime_input_actor_allowed(origin_input_id)
 AND manager_channel_actor_allowed(principal_id,conversation_id,connection_generation)`

func (s *Store) materializeProcessCompletionReplies(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx, channelProcessReplyCandidate+`)
 SELECT turn_id,session_id`+channelProcessReplyAuthorization+`
 ORDER BY row_number() OVER (PARTITION BY session_id ORDER BY finished_at,turn_id),finished_at,turn_id LIMIT 50`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	type item struct{ turn, session string }
	var pending []item
	for rows.Next() {
		var v item
		if err = rows.Scan(&v.turn, &v.session); err != nil {
			return errors.Join(err, rows.Close())
		}
		pending = append(pending, v)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	var result error
	skipped := make(map[string]bool)
	for _, v := range pending {
		if skipped[v.session] {
			continue
		}
		if err = runChannelMaterializationItem(ctx, func(step context.Context) error {
			_, err := s.DB.ExecContext(step, channelProcessReplyCandidate+` AND t.id=$1)
 INSERT INTO manager_channel_deliveries(id,inbox_id,binding_id,connection_generation,kind,text,content_format)
 SELECT gen_random_uuid(),inbox_id,binding_id,connection_generation,'process_reply:'||turn_id::text,result_summary,
 CASE WHEN provider IN ('feishu','dingtalk') THEN 'markdown' ELSE 'text' END`+channelProcessReplyAuthorization+`
 ON CONFLICT(inbox_id,kind) DO NOTHING`, v.turn)
			return err
		}); err != nil {
			s.channelLog(ctx, "channel.materialization_retry", "stage", "process_reply", "session_id", v.session, "turn_id", v.turn, "error_code", channelErrorCode(err))
			skipped[v.session] = true
			result = errors.Join(result, err)
		}
	}
	return result
}
