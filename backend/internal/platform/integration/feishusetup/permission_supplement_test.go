package feishusetup

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

func TestPermissionSupplementOnlyPreparesExactAppScopeUpdate(t *testing.T) {
	var calls int
	client := Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != accounts || r.Method != http.MethodPost || r.ParseForm() != nil || r.Form.Get("action") != "begin" {
			t.Fatal("unexpected provider request")
		}
		return response(`{"device_code":"test-device","verification_uri_complete":"https://open.feishu.cn/page/launcher?user_code=fixture&createOnly=true","expire_in":900,"interval":5}`), nil
	})}
	scopes := []string{"wiki:space:retrieve", "drive:file:download"}
	link, err := client.BeginPermissionUpdate(context.Background(), "cli_existing", scopes)
	if err != nil || calls != 1 || link.DeviceCode != "" || link.ExpiresIn != 600 {
		t.Fatal(link, err, calls)
	}
	u, err := url.Parse(link.URL)
	if err != nil || u.Query().Get("clientID") != "cli_existing" || u.Query().Has("createOnly") {
		t.Fatal("link is not an existing app operation", err)
	}
	packed, err := base64.RawURLEncoding.DecodeString(u.Query().Get("addons"))
	if err != nil {
		t.Fatal(err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	}()
	var addons map[string]json.RawMessage
	var actual map[string][]string
	if err = json.NewDecoder(reader).Decode(&addons); err != nil || len(addons) != 2 || string(addons["preset"]) != "false" {
		t.Fatal(addons, err)
	}
	if err = json.Unmarshal(addons["scopes"], &actual); err != nil || !reflect.DeepEqual(actual, map[string][]string{"tenant": scopes}) {
		t.Fatal(actual, err)
	}
}

func TestSupplementInventoryDoesNotReapplyConfiguredOrUnknownScopes(t *testing.T) {
	var data map[string]json.RawMessage
	if err := json.Unmarshal([]byte(`{"scopes":[
	{"scope_name":"one","scope_type":"tenant","grant_status":1},
	{"scope_name":"two","scope_type":"tenant","grant_status":2},
	{"scope_name":"three","scope_type":"tenant","grant_status":9},
	{"scope_name":"two","scope_type":"user","grant_status":1},
	{"scope_name":"four","scope_type":"user","grant_status":1},
	{"scope_name":"five","grant_status":1},
	{"scope_name":"six","scope_type":"tenant","grant_status":1},
	{"scope_name":"six","scope_type":"tenant","grant_status":2}
	]}`), &data); err != nil {
		t.Fatal(err)
	}
	got, err := readSupplementInventory(data)
	if err != nil || got["one"] != "granted" || got["two"] != "awaiting" || got["three"] != "unknown" ||
		got["five"] != "unknown" || got["six"] != "unknown" || len(got) != 5 {
		t.Fatal(got, err)
	}
	data["has_more"] = json.RawMessage("true")
	if _, err := readSupplementInventory(data); err == nil {
		t.Fatal("partial inventory was used to infer missing scopes")
	}
}
