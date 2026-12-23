package service

import (
	"context"
	"strings"
	"time"
)

// SubmitChannelInput opens the main chat and appends the Inbox message under
// the same conversation lock and admission, including when it is the first message.
func (s *Service) SubmitChannelInput(ctx context.Context, workspace, conversation, text string) (Input, bool, error) {
	actor, ok := ChannelActorFrom(ctx)
	if !ok || !ValidID(actor.InboxID) || !ValidID(conversation) {
		return Input{}, false, Fail("invalid_argument", 400, "渠道输入无效")
	}
	target := Target{Workspace: workspace, Actor: actor.ID, Conversation: conversation, ChannelInbox: true}
	key := "channel_" + strings.ReplaceAll(actor.InboxID, "-", "")
	return s.submitFocused(ctx, target, key, text, "", nil, nil, nil)
}

func openInputSession(tx SessionTx, target Target) (string, error) {
	if !target.ChannelInbox {
		return target.Session, nil
	}
	st := tx.State()
	if st.Session.ID != "" {
		return st.Session.ID, nil
	}
	if err := admitted(st); err != nil {
		return "", err
	}
	cfg, err := tx.Configuration("chat")
	if err != nil {
		return "", err
	}
	v := Session{ID: NewID(), WorkspaceID: target.Workspace, AgentID: st.AgentID, ConversationID: target.Conversation,
		CreatedBy: target.Actor, Mode: "chat", Lifecycle: "active", Revision: 1, Configuration: cfg, CreatedAt: time.Now().UTC()}
	if err := tx.InsertSession(v); err != nil {
		return "", err
	}
	return v.ID, tx.SnapshotEvent()
}
