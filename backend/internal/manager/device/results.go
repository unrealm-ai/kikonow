package device

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

// Only finite error codes can reach logs and the platform device list.
func allowedError(code string) bool {
	switch code {
	case "", "device_unavailable", "permission_denied", "invalid_arguments", "unsafe_path", "file_not_found", "already_exists",
		"invalid_text", "file_too_large", "command_failed", "command_timeout", "stale_snapshot", "window_changed",
		"outcome_unknown", "expired", "cancelled":
		return true
	}
	return false
}

func validResult(tool string, raw json.RawMessage) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	switch tool {
	case "device_read_text":
		var r struct {
			Text      *string `json:"text"`
			Truncated *bool   `json:"truncated"`
		}
		return d.Decode(&r) == nil && r.Text != nil && len(*r.Text) <= 32<<10 && r.Truncated != nil
	case "device_create_text":
		var r struct {
			Path  string `json:"path"`
			Bytes *int   `json:"bytes"`
		}
		return d.Decode(&r) == nil && len(r.Path) > 0 && len(r.Path) <= 1024 && !strings.HasPrefix(r.Path, "/") && r.Bytes != nil && *r.Bytes >= 0 && *r.Bytes <= 32<<10
	case "device_run_action":
		var r struct {
			Exit  *int `json:"exit_code"`
			Lines *int `json:"line_count"`
		}
		return d.Decode(&r) == nil && r.Exit != nil && *r.Exit == 0 && r.Lines != nil && *r.Lines >= 0 && *r.Lines <= 16<<20
	case "device_window_snapshot":
		return validWindow(d)
	case "device_set_text", "device_press":
		var r struct {
			OK bool `json:"ok"`
		}
		return d.Decode(&r) == nil && r.OK
	}
	return false
}

func validWindow(d *json.Decoder) bool {
	var r struct {
		ID       string `json:"snapshot_id"`
		Elements []struct {
			ID      string   `json:"element_id"`
			Role    string   `json:"role"`
			Label   *string  `json:"label"`
			Value   *string  `json:"value"`
			Actions []string `json:"actions"`
		} `json:"elements"`
	}
	if d.Decode(&r) != nil || len(r.ID) == 0 || len(r.ID) > 128 || r.Elements == nil || len(r.Elements) > 32 {
		return false
	}
	seen := map[string]bool{}
	for _, v := range r.Elements {
		if v.ID == "" || len(v.ID) > 128 || seen[v.ID] || v.Label == nil || len(*v.Label) > 4096 || v.Value != nil && len(*v.Value) > 4096 ||
			!slices.Contains([]string{"AXTextField", "AXButton", "AXStaticText"}, v.Role) || v.Actions == nil || len(v.Actions) > 1 {
			return false
		}
		permitted := []string{"AXButton:press", "AXTextField:set_text"}
		if len(v.Actions) == 1 && !slices.Contains(permitted, v.Role+":"+v.Actions[0]) {
			return false
		}
		seen[v.ID] = true
	}
	return true
}
