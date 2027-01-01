package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStrictJSONRequestBoundary(t *testing.T) {
	for _, raw := range []string{
		"", "null", "[]", `{"Name":"wrong case"}`, `{"extra":true}`,
		`{"name":"a","name":"b"}`, `{"name":"a","na\u006de":"b"}`,
		`{"payload":{"x":1,"x":2}}`, `{"name":"invalid` + string([]byte{0xff}) + `"}`,
		`{"name":"\ud800"}`, `{} {}`, `{} trailing`,
		`{"payload":` + strings.Repeat("[", 64) + "0" + strings.Repeat("]", 64) + "}",
	} {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(raw))
		var dst struct {
			Name    string          `json:"name"`
			Payload json.RawMessage `json:"payload"`
		}
		if err := decode(r, &dst); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	var valid struct {
		Name    string          `json:"name"`
		Payload json.RawMessage `json:"payload"`
	}
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(` {"name":"你好","payload":{"n":9007199254740993}} `))
	if err := decode(r, &valid); err != nil || valid.Name != "你好" || string(valid.Payload) != `{"n":9007199254740993}` {
		t.Fatalf("valid request: %+v, %v", valid, err)
	}
	r = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"too large"}`))
	r.Body = http.MaxBytesReader(httptest.NewRecorder(), r.Body, 4)
	if err := decode(r, &valid); err == nil {
		t.Fatal("ignored request limit")
	}
}
func TestOptionalJSONRequestAndDepth(t *testing.T) {
	var v struct {
		Payload json.RawMessage `json:"payload"`
	}
	for _, body := range []string{"", `{"payload":null}`, `{"payload":` + strings.Repeat("[", 63) + "0" + strings.Repeat("]", 63) + "}"} {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		if err := decodeJSONBody(r, &v, true); err != nil {
			t.Errorf("rejected %q: %v", body, err)
		}
	}
}
