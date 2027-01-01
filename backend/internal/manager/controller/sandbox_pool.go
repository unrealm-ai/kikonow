package controller

import (
	"net/http"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func (s *Server) sandboxPoolRoutes(m *http.ServeMux) {
	tpl := "/api/v1/workspaces/{workspace_id}/sandbox-templates"
	m.HandleFunc("GET "+tpl, s.wrap("listSandboxTemplates", s.listSandboxTemplates))
	m.HandleFunc("POST "+tpl, s.wrap("createSandboxTemplate", s.createSandboxTemplate))
	m.HandleFunc("DELETE "+tpl+"/{template_id}", s.wrap("deleteSandboxTemplate", s.deleteSandboxTemplate))

	base := "/api/v1/workspaces/{workspace_id}/sandboxes"
	m.HandleFunc("GET "+base, s.wrap("listWorkspaceSandboxes", s.listWorkspaceSandboxes))
	m.HandleFunc("POST "+base, s.wrap("createWorkspaceSandbox", s.createWorkspaceSandbox))
	m.HandleFunc("GET "+base+"/{sandbox_id}", s.wrap("getWorkspaceSandbox", s.getWorkspaceSandbox))
	m.HandleFunc("PATCH "+base+"/{sandbox_id}", s.wrap("updateWorkspaceSandbox", s.updateWorkspaceSandbox))
	m.HandleFunc("POST "+base+"/{sandbox_id}/destroy", s.wrap("destroyWorkspaceSandbox", s.destroyWorkspaceSandbox))
	m.HandleFunc("POST "+base+"/{sandbox_id}/attachments", s.wrap("attachSandboxSession", s.attachSandboxSession))
	m.HandleFunc("POST "+base+"/{sandbox_id}/attachments/{attachment_id}/release", s.wrap("releaseSandboxAttachment", s.releaseSandboxAttachment))
}

func (s *Server) listSandboxTemplates(r *http.Request, actor string) (any, int, error) {
	items, err := s.Service.ListSandboxTemplates(r.Context(), workspace(r), actor)
	return map[string]any{"items": items}, 200, err
}

func (s *Server) createSandboxTemplate(r *http.Request, actor string) (any, int, error) {
	var in service.SandboxTemplateCreate
	if err := decode(r, &in); err != nil {
		return nil, 400, err
	}
	v, err := s.Service.CreateSandboxTemplate(r.Context(), workspace(r), actor, in)
	return v, 201, err
}

func (s *Server) deleteSandboxTemplate(r *http.Request, actor string) (any, int, error) {
	err := s.Service.DeleteSandboxTemplate(r.Context(), workspace(r), actor, r.PathValue("template_id"))
	return map[string]bool{"deleted": err == nil}, 200, err
}

func (s *Server) listWorkspaceSandboxes(r *http.Request, actor string) (any, int, error) {
	includeAll := r.URL.Query().Get("include_all") == "1" || r.URL.Query().Get("include_all") == "true"
	items, err := s.Service.ListWorkspaceSandboxes(r.Context(), workspace(r), actor, includeAll)
	return map[string]any{"items": items}, 200, err
}

func (s *Server) createWorkspaceSandbox(r *http.Request, actor string) (any, int, error) {
	var in service.WorkspaceSandboxCreate
	if err := decode(r, &in); err != nil {
		return nil, 400, err
	}
	v, err := s.Service.CreateWorkspaceSandbox(r.Context(), workspace(r), actor, in)
	return v, 201, err
}

func (s *Server) getWorkspaceSandbox(r *http.Request, actor string) (any, int, error) {
	v, err := s.Service.GetWorkspaceSandbox(r.Context(), workspace(r), actor, r.PathValue("sandbox_id"))
	return v, 200, err
}

func (s *Server) updateWorkspaceSandbox(r *http.Request, actor string) (any, int, error) {
	var in service.WorkspaceSandboxUpdate
	if err := decode(r, &in); err != nil {
		return nil, 400, err
	}
	v, err := s.Service.UpdateWorkspaceSandbox(r.Context(), workspace(r), actor, r.PathValue("sandbox_id"), in)
	return v, 200, err
}

func (s *Server) destroyWorkspaceSandbox(r *http.Request, actor string) (any, int, error) {
	v, err := s.Service.DestroyWorkspaceSandbox(r.Context(), workspace(r), actor, r.PathValue("sandbox_id"))
	return v, 200, err
}

func (s *Server) attachSandboxSession(r *http.Request, actor string) (any, int, error) {
	var in service.SandboxAttachmentCreate
	if err := decode(r, &in); err != nil {
		return nil, 400, err
	}
	v, err := s.Service.AttachSandboxSession(r.Context(), workspace(r), actor, r.PathValue("sandbox_id"), in)
	return v, 201, err
}

func (s *Server) releaseSandboxAttachment(r *http.Request, actor string) (any, int, error) {
	v, err := s.Service.ReleaseSandboxAttachment(r.Context(), workspace(r), actor, r.PathValue("sandbox_id"), r.PathValue("attachment_id"))
	return v, 200, err
}
