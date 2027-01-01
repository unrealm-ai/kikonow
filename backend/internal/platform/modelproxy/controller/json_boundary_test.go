package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModelRequestAcceptsExtensionsAndRejectsAmbiguousJSON(t *testing.T) {
	const model = "8d7e43fe-2694-4976-b931-64457d43c0f1"
	const prefix = `{"model":"` + model + `"`
	for _, raw := range []string{
		prefix + `,"model":"` + model + `"}`,
		prefix + `,"stream_options":{"x":1,"x":2}}`,
		prefix + `} {}`,
	} {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(raw))
		if _, _, err := readBody(httptest.NewRecorder(), r); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(prefix+`,"provider_option":9007199254740993}`))
	body, id, err := readBody(httptest.NewRecorder(), r)
	if err != nil || id != model || string(body["provider_option"]) != "9007199254740993" {
		t.Fatalf("id=%s body=%s err=%v", id, body["provider_option"], err)
	}
}
