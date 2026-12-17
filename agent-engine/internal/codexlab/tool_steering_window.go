package codexlab

import (
	"net/http"
	"sync"
)

// ToolSteeringWindow is installed only for Claude Code. A pending MCP
// response keeps the native turn open long enough for Claude to enqueue an
// input at its next tool boundary; it isn't a second authorization check.
type ToolSteeringWindow struct {
	mu     sync.Mutex
	active int
}

func (s *ToolSteeringWindow) Available() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active > 0
}

// Hold acquires the current response boundary. The caller must release it
// after the native queue acknowledgement (or a short deadline).
func (s *ToolSteeringWindow) Hold() func() {
	s.mu.Lock()
	if s.active == 0 {
		s.mu.Unlock()
		return nil
	}
	return s.mu.Unlock
}

func (s *ToolSteeringWindow) wrap(w http.ResponseWriter) (*steeringResponse, func()) {
	s.mu.Lock()
	s.active++
	s.mu.Unlock()
	out := &steeringResponse{ResponseWriter: w, window: s}
	return out, out.beforeResponse
}

type steeringResponse struct {
	http.ResponseWriter
	window *ToolSteeringWindow
	once   sync.Once
}

func (w *steeringResponse) beforeResponse() {
	w.once.Do(func() {
		w.window.mu.Lock()
		w.window.active--
		w.window.mu.Unlock()
	})
}
func (w *steeringResponse) WriteHeader(code int) {
	w.beforeResponse()
	w.ResponseWriter.WriteHeader(code)
}
func (w *steeringResponse) Write(p []byte) (int, error) {
	w.beforeResponse()
	return w.ResponseWriter.Write(p)
}
func (w *steeringResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }
