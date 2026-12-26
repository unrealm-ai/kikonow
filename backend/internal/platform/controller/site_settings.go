package controller

import (
	"net/http"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

const (
	sitePublicPath        = "/api/v1/site"
	siteAdminSettingsPath = "/api/v1/platform/site-settings"
)

func (s *Server) siteSettingsRoutes(m *http.ServeMux) {
	if s.Site == nil {
		return
	}
	m.HandleFunc("GET "+sitePublicPath, s.wrap("GET "+sitePublicPath, s.getPublicSite))
	m.HandleFunc("GET "+siteAdminSettingsPath, s.wrap("GET "+siteAdminSettingsPath, s.getSiteSettings))
	m.HandleFunc("PATCH "+siteAdminSettingsPath, s.wrap("PATCH "+siteAdminSettingsPath, s.patchSiteSettings))
}

type publicSiteResponse struct {
	service.SiteConfig
	Legal *service.PublicLegalSummary `json:"legal,omitempty"`
}

func (s *Server) getPublicSite(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	out, err := s.Site.GetPublic(r.Context())
	if err != nil {
		return nil, 0, err
	}
	resp := publicSiteResponse{SiteConfig: out}
	if s.Legal != nil {
		legal, legalErr := s.Legal.GetPublicSummary(r.Context())
		if legalErr != nil {
			return nil, 0, legalErr
		}
		resp.Legal = &legal
	}
	return resp, http.StatusOK, nil
}

func (s *Server) getSiteSettings(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	out, err := s.Site.Get(r.Context(), actor.ID)
	return out, http.StatusOK, err
}

func (s *Server) patchSiteSettings(w http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	var patch service.SiteSettingsPatch
	if err := decode(r, &patch); err != nil {
		return nil, 0, err
	}
	out, err := s.Site.Save(r.Context(), actor.ID, patch)
	if err == nil && s.Logger != nil {
		s.Logger.InfoContext(r.Context(), "Platform site settings saved",
			"event", "platform.site_updated",
			"trace_id", w.Header().Get("X-Request-ID"),
			"actor_id", actor.ID,
			"version", out.Version,
			"has_qr", out.WechatGroupQR != "",
			"emails_count", len(out.ContactEmails),
			"has_phone", out.ContactPhone != "",
			"has_icp", out.ICPFiling != "",
			"has_public_security", out.PublicSecurityFiling != "",
			"has_company_name", out.CompanyName != "",
			"has_company_website", out.CompanyWebsite != "",
		)
	}
	return out, http.StatusOK, err
}
