package device

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestDeviceRejectsOutOfScopeResults(t *testing.T) {
	for _, test := range []struct{ tool, body string }{
		{"device_create_text", `{"bytes":1,"path":"/absolute"}`},
		{"device_create_text", `{"bytes":32769,"path":"report.txt"}`},
		{"device_read_text", `{"truncated":true,"text":"` + strings.Repeat("x", 32769) + `"}`},
		{"device_read_text", `{"text":"missing truncation flag"}`},
		{"device_run_action", `{"exit_code":0,"line_count":-1}`},
		{"device_run_action", `{"exit_code":0,"line_count":3,"secret":"x"}`},
		{"device_window_snapshot", `{"snapshot_id":"test","elements":[{"element_id":"e","label":"input","role":"AXSecureTextField","actions":[]}]}`},
		{"device_window_snapshot", `{"snapshot_id":"test","elements":[{"element_id":"e","label":"label","role":"AXStaticText","actions":["press"]}]}`},
		{"device_press", `{"ok":false}`},
		{"device_set_text", `{"ok":true,"text":"must not echo"}`},
	} {
		if validResult(test.tool, json.RawMessage(test.body)) {
			t.Errorf("accepted unexpected %s result", test.tool)
		}
	}
}

func TestDeviceStopBeforeResultDelivery(t *testing.T) {
	h, g, scope := testBridge(t)
	ctx := t.Context()
	permitted := true
	id, done := dispatchCreate(t, ctx, h, g, scope, func(context.Context) error {
		if permitted {
			return nil
		}
		return fail(403, "window_closed")
	})
	if e := h.permit(ctx, g, id, false); e != nil {
		t.Fatal(e)
	}
	// The action may have happened. Its body cannot go to a stopped Turn.
	permitted = false
	if e := h.complete(g, id, createSuccess()); e != nil {
		t.Fatal(e)
	}
	expectCode(t, <-done, "window_closed")
	if g.receipts[id].outcome.Result != nil {
		t.Fatal("result was retained after stop")
	}
}
