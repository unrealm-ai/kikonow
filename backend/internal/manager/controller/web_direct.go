package controller

import (
	"net/http"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

type _WebConversationRequest struct {
	AgentID string `json:"agent_id"`
}

func (s *Server) resolveWebConversation(r *http.Request, actor string, request _WebConversationRequest) (service.Conversation, error) {
	return s.Service.ResolveWebConversation(r.Context(), workspace(r), actor, request.AgentID)
}
