//go:build !device_demo

package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDefaultBuildDoesNotMountDevices(t *testing.T) {
	mux := http.NewServeMux()
	mountDeviceBridge(t.Context(), mux, nil, nil, nil)
	for _, path := range []string{"/api/v1/device-pairings", "/api/v1/platform/devices", "/api/v1/workspaces/example/devices", "/mcp/plugin-connections/device-bridge/test"} {
		for _, method := range []string{"POST", "GET"} {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
			if rec.Code != http.StatusNotFound {
				t.Errorf("unexpected %s %s: %d", method, path, rec.Code)
			}
		}
	}
}
