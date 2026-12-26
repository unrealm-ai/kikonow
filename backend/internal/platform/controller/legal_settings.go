package controller

import (
	"net/http"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

const (
	legalPublicDocumentPath = "/api/v1/legal/documents/{slug}"
	legalAdminSettingsPath  = "/api/v1/platform/legal-settings"
)

func (s *Server) legalSettingsRoutes(m *http.ServeMux) {
	if s.Legal == nil {
		return
	}
	m.HandleFunc("GET "+legalPublicDocumentPath, s.wrap("GET "+legalPublicDocumentPath, s.getPublicLegalDocument))
	m.HandleFunc("GET "+legalAdminSettingsPath, s.wrap("GET "+legalAdminSettingsPath, s.getLegalSettings))
	m.HandleFunc("PATCH "+legalAdminSettingsPath, s.wrap("PATCH "+legalAdminSettingsPath, s.patchLegalSettings))
}

func (s *Server) getPublicLegalDocument(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	out, err := s.Legal.GetPublicDocument(r.Context(), r.PathValue("slug"))
	return out, http.StatusOK, err
}

func (s *Server) getLegalSettings(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	out, err := s.Legal.Get(r.Context(), actor.ID)
	return out, http.StatusOK, err
}

func (s *Server) patchLegalSettings(w http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	var patch service.LegalSettingsPatch
	if err := decode(r, &patch); err != nil {
		return nil, 0, err
	}
	out, err := s.Legal.Save(r.Context(), actor.ID, patch)
	if err == nil && s.Logger != nil {
		enabledDocs := 0
		for _, doc := range out.Documents {
			if doc.Enabled {
				enabledDocs++
			}
		}
		s.Logger.InfoContext(r.Context(), "Platform legal settings saved",
			"event", "platform.legal_updated",
			"trace_id", w.Header().Get("X-Request-ID"),
			"actor_id", actor.ID,
			"version", out.Version,
			"enabled", out.Enabled,
			"require_consent_on_register", out.RequireConsentOnRegister,
			"documents_count", len(out.Documents),
			"enabled_documents_count", enabledDocs,
		)
	}
	return out, http.StatusOK, err
}
