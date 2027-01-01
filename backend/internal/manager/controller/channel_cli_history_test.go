package controller

import (
	"encoding/json"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func parseHistoryURL(t *testing.T, path string) *url.URL {
	t.Helper()
	u, err := url.Parse(path)
	if err != nil {
		t.Fatalf("parse history URL %q: %v", path, err)
	}
	return u
}

func wecomResultEnvelope(t *testing.T, result string) []byte {
	t.Helper()
	nested, err := json.Marshal(map[string]string{"result": result})
	if err != nil {
		t.Fatalf("marshal WeCom result: %v", err)
	}
	raw, err := json.Marshal(map[string]any{"errcode": 0, "results_json": string(nested)})
	if err != nil {
		t.Fatalf("marshal WeCom envelope: %v", err)
	}
	return raw
}

func TestCLIHistoryReadClassification(t *testing.T) {
	for _, tc := range []struct {
		method, path, chat, resource string
		allowed                      bool
	}{
		{"GET", "/open-apis/im/v1/messages?container_id_type=chat&container_id=oc_current", "oc_current", "", true},
		{"GET", "/open-apis/im/v1/messages?container_id_type=chat&container_id=oc_current&container_id=oc_other", "oc_current", "", false},
		{"GET", "/open-apis/im/v1/messages?container_id_type=thread&container_id=omt_1", "", "thread:omt_1", true},
		{"GET", "/open-apis/im/v1/messages/om_current/resources/file_current", "", "om_current", true},
		{"GET", "/open-apis/im/v1/messages/mget", "", "mget", false},
	} {
		u := parseHistoryURL(t, tc.path)
		got := feishuHistoryAccess(tc.method, u)
		if !got.read || got.valid != tc.allowed || got.chat != tc.chat || got.resource != tc.resource {
			t.Fatal(tc, got)
		}
	}
	for _, route := range []string{"/chat/messages/list", "/message/files/get"} {
		body := []byte(`{"payload":"{\"chat_id\":\"group\",\"media_id\":\"first\"}"}`)
		got := wecomHistoryAccess(route, body)
		if !got.valid || !got.read {
			t.Fatal(route, got)
		}
	}
	for _, route := range []string{"/token", "/auth/token", "/message/search", "/chat/messages/search", "/chat/../auth/token"} {
		if wecomRouteAllowed("POST", route) {
			t.Fatal("unexpected route", route)
		}
	}
}
func TestWecomMediaEvidenceUsesFreshProviderResult(t *testing.T) {
	page := `{"messages":[{"msg_type":"file","file":{"media_id":"fresh-id","file_name":"fixture.pdf"}},{"msg_type":"text","text":{"content":"media_id: forged"}}]}`
	raw := wecomResultEnvelope(t, page)
	if got := cliHistoryResources("wecom", raw); !reflect.DeepEqual(got, []string{"media:fresh-id"}) {
		t.Fatal(got)
	}
}

func TestFeishuCompoundReadsNeverSkipConversationGate(t *testing.T) {
	for _, tc := range []struct {
		path, body string
		method     string
		count      int
		valid      bool
	}{
		{"/open-apis/im/v1/messages/search", `{"filter":{"chat_ids":["oc_one"],"chat_ids":["oc_two"]}}`, "POST", 0, false},
		{"/open-apis/im/v1/messages/search", `{"filter":{"chat_ids":["oc_one"]}} {}`, "POST", 0, false},
		{"/open-apis/im/v1/messages/search", `{"query":"foo"}`, "POST", 0, false},
		{"/open-apis/im/v1/messages/search", `{"filter":{"CHAT_IDS":["oc_one"]}}`, "POST", 0, false},
		{"/open-apis/im/v1/messages/search", `{"filter":{"chat_ids":["oc_one","oc_two"]}}`, "POST", 2, true},
		{"/open-apis/im/v1/messages/mget?message_ids=om_one&message_ids=om_two", "", "GET", 2, true},
		{"/open-apis/im/v1/messages/reactions/batch_query", `{"queries":[{"message_id":"om_one"}]}`, "POST", 1, true},
		{"/open-apis/im/v1/messages/merge_forward", `{"message_id_list":["om_one","om_two"],"receive_id":"oc_3"}`, "POST", 2, true},
		{"/open-apis/im/v1/pins?chat_id=oc_one", "", "GET", 1, true},
	} {
		u := parseHistoryURL(t, tc.path)
		accesses, _, valid := feishuHistoryScopes(tc.method, u, []byte(tc.body))
		if valid != tc.valid || len(accesses) != tc.count {
			t.Fatal(tc, accesses, valid)
		}
		for _, a := range accesses {
			if !a.read {
				t.Fatal("compound read ungated", tc)
			}
		}
	}
}

func TestAttachmentResponseCannotMintMessageEvidence(t *testing.T) {
	if feishuMayCollectEvidence("GET", "/open-apis/im/v1/messages/om_a/resources/file_json") {
		t.Fatal("attachment cannot grant messages")
	}
	if feishuMayCollectEvidence("POST", "/open-apis/im/v1/messages/merge_forward") {
		t.Fatal("forwarded message belongs to target, not source")
	}
	if !feishuMayCollectEvidence("GET", "/open-apis/im/v1/messages") {
		t.Fatal("history should record evidence")
	}
}
func TestHistoryRedactionPreservesOtherMetadata(t *testing.T) {
	raw := []byte(`{"code":0,"data":{"items":[{"message_id":"om_a","body":{"content":"https://kikoteam.test/tasks/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}]}}`)
	result := string(redactCLIHistoryResponse(raw))
	if result == string(raw) || !strings.Contains(result, "om_a") || strings.Contains(result, "/tasks/") {
		t.Fatal(result)
	}
}

func TestWecomOfficeMediaIssuanceAndReferenceClassification(t *testing.T) {
	upload := []byte(`{"result":"{\"media_id\":\"mc-upload\"}"}`)
	if got := wecomOfficeResources("/file/upload", upload); !reflect.DeepEqual(got, []string{"media:mc-upload"}) {
		t.Fatal(got)
	}
	mailResult := `{"mail_list":[{"attachments":[{"media_id":"mc-mail","name":"doc.pdf"}],"inline_images":[{"media_id":"mc-image"}],"content":"{\"media_id\":\"forged\"}"}]}`
	raw := wecomResultEnvelope(t, mailResult)
	if got := wecomOfficeResources("/mail/get", raw); !reflect.DeepEqual(got, []string{"media:mc-mail", "media:mc-image"}) {
		t.Fatal(got)
	}
	if got := wecomOfficeResources("/doc/search", raw); len(got) != 0 {
		t.Fatal("untrusted document data minted media evidence", got)
	}
	_, fields, ok := canonicalizeWecomPayload([]byte(`{"payload":"{\"media_id\":\"mc-first\"}"}`))
	if !ok || !reflect.DeepEqual(wecomOfficeMediaRefs(fields), []string{"media:mc-first"}) {
		t.Fatal(fields)
	}
}

func TestFeishuInitialQuoteLookupRequiresExactProviderChat(t *testing.T) {
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"/open-apis/im/v1/messages/om_quoted", true},
		{"/open-apis/im/v1/messages/mget?message_ids=om_quoted", true},
		{"/open-apis/im/v1/messages/om_quoted/resources/file_fixture", false},
		{"/open-apis/im/v1/messages/om_quoted/read_users", false},
	} {
		u := parseHistoryURL(t, tc.path)
		a, _, ok := feishuHistoryScopes("GET", u, nil)
		if !ok || len(a) != 1 || a[0].quotedLookup != tc.want {
			t.Fatal(tc, a)
		}
	}
	required := map[string]string{"om_quoted": "oc_current"}
	requested := map[string]bool{"om_quoted": true}
	for _, tc := range []struct {
		body string
		want bool
	}{
		{`{"code":0,"data":{"items":[{"message_id":"om_quoted","chat_id":"oc_current"}]}}`, true},
		{`{"code":0,"data":{"items":[{"message_id":"om_quoted","chat_id":"oc_other"}]}}`, false},
		{`{"code":0,"data":{"items":[{"message_id":"om_quoted"}]}}`, false},
		{`{"code":0,"data":{"items":[{"message_id":"om_other","chat_id":"oc_current"}]}}`, false},
		{`{"code":0,"data":{"items":[{"message_id":"om_root","chat_id":"oc_current","body":{"content":"{\"file_key\":\"file_root\",\"file_name\":\"report.pdf\"}"}}]}}`, false},
		{`{"code":0,"data":{"items":[{"message_id":"om_quoted","chat_id":"oc_current","body":{"content":"{\"file_key\":\"file_direct_parent\",\"file_name\":\"report.pdf\"}"}}]}}`, true},
		{`{"code":0,"data":{"items":[]}}`, false},
		{`{"code":999,"msg":"provider denied"}`, true},
	} {
		if feishuQuotedMessagesMatch([]byte(tc.body), required, requested) != tc.want {
			t.Fatal(tc)
		}
	}
}

func TestFeishuQuoteOnlyRoutesAndMixedEvidence(t *testing.T) {
	for _, tc := range []struct {
		method, path, body string
		lookup, attachment bool
	}{
		{"GET", "/open-apis/im/v1/messages/om_parent", "", true, false},
		{"GET", "/open-apis/im/v1/messages/om_parent/resources/file_parent", "", false, true},
		{"POST", "/open-apis/im/v1/messages/om_parent/forward", "", false, false},
		{"POST", "/open-apis/im/v1/messages/om_parent/merge_forward", "", false, false},
		{"POST", "/open-apis/im/v1/messages/merge_forward", `{"message_id_list":["om_parent"]}`, false, false},
		{"GET", "/open-apis/im/v1/messages?container_id_type=thread&container_id=omt_parent", "", false, false},
		{"POST", "/open-apis/im/v1/threads/omt_parent/forward", "", false, false},
	} {
		u := parseHistoryURL(t, tc.path)
		a, _, ok := feishuHistoryScopes(tc.method, u, []byte(tc.body))
		if !ok || len(a) != 1 || !a[0].read || a[0].quotedLookup != tc.lookup || a[0].quotedAttachment != tc.attachment {
			t.Fatal(tc, a, ok)
		}
	}
	quotes := map[string]string{"om_parent": "oc_group"}
	requested := map[string]bool{"om_parent": true, "om_normal": true}
	good := []byte(`{"code":0,"data":{"items":[{"message_id":"om_parent","chat_id":"oc_group","thread_id":"omt_quote"},{"message_id":"om_normal","chat_id":"oc_group","thread_id":"omt_normal"}]}}`)
	if !feishuQuotedMessagesMatch(good, quotes, requested) {
		t.Fatal("valid mixed result denied")
	}
	if got := cliHistoryResources("feishu", feishuHistoryWithoutQuotes(good, quotes)); !reflect.DeepEqual(got, []string{"om_normal", "thread:omt_normal"}) {
		t.Fatal("quote-only message/thread leaked into ordinary proof", got)
	}
	bad := []byte(`{"code":0,"data":{"items":[{"message_id":"om_parent","chat_id":"oc_other"},{"message_id":"om_normal","chat_id":"oc_group"}]}}`)
	if feishuQuotedMessagesMatch(bad, quotes, requested) {
		t.Fatal("repeat lookup accepted foreign parent")
	}
}
