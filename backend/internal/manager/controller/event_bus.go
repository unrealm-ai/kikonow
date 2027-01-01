package controller

import (
	"net/http"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func (s *Server) eventBusRoutes(mux *http.ServeMux) {
	base := "/api/v1/workspaces/{workspace_id}"
	mux.HandleFunc("GET "+base+"/event-routes", s.wrap("listEventRoutes", s.listEventRoutes))
	mux.HandleFunc("POST "+base+"/event-routes", s.wrap("createEventRoute", s.createEventRoute))
	mux.HandleFunc("PATCH "+base+"/event-routes/{route_id}", s.wrap("updateEventRoute", s.updateEventRoute))
	mux.HandleFunc("DELETE "+base+"/event-routes/{route_id}", s.wrap("deleteEventRoute", s.deleteEventRoute))
	mux.HandleFunc("GET "+base+"/event-deliveries", s.wrap("listEventDeliveries", s.listEventDeliveries))
}

func (s *Server) listEventRoutes(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	items, err := s.Service.ListEventRoutes(r.Context(), workspace(r), actor)
	return map[string]any{"items": items}, 200, err
}

func (s *Server) createEventRoute(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	var in service.WorkspaceEventRouteCreate
	if err := decode(r, &in); err != nil {
		return nil, 400, err
	}
	out, err := s.Service.CreateEventRoute(r.Context(), workspace(r), actor, in)
	return out, 201, err
}

func (s *Server) updateEventRoute(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	var in service.WorkspaceEventRoutePatch
	if err := decode(r, &in); err != nil {
		return nil, 400, err
	}
	out, err := s.Service.UpdateEventRoute(r.Context(), workspace(r), actor, r.PathValue("route_id"), in)
	return out, 200, err
}

func (s *Server) deleteEventRoute(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	err := s.Service.DeleteEventRoute(r.Context(), workspace(r), actor, r.PathValue("route_id"))
	return map[string]bool{"deleted": err == nil}, 200, err
}

func (s *Server) listEventDeliveries(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r, "limit"); err != nil {
		return nil, 400, err
	}
	lim, err := parseOptionalLimit(r.URL.Query().Get("limit"), 30)
	if err != nil {
		return nil, 400, err
	}
	items, err := s.Service.ListEventDeliveries(r.Context(), workspace(r), actor, lim)
	return map[string]any{"items": items}, 200, err
}
