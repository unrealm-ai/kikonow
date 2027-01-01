package feishusetup

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func TestExpandAppAvailabilityUsesFixedAppAndOnlySetsAllEmployees(t *testing.T) {
	for _, mode := range []string{"success", "guard_denied", "scope_denied"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			guardRan := false
			denied := errors.New("binding changed")
			c := &Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				switch calls {
				case 1:
					if r.Method != "POST" || r.URL.String() != api+"/auth/v3/tenant_access_token/internal" {
						t.Fatalf("unexpected authorization call: %s %s", r.Method, r.URL)
					}
					return response(`{"code":0,"tenant_access_token":"token-fixture"}`), nil
				case 2:
					if !guardRan || r.Method != "PATCH" || r.URL.String() != api+"/application/v6/applications/cli_test/visibility" || r.Header.Get("Authorization") != "Bearer token-fixture" {
						t.Fatal("did not pin the active app or run the binding guard")
					}
					body, err := io.ReadAll(r.Body)
					if err != nil || string(body) != `{"is_visible_to_all":true}` {
						t.Fatalf("changed anything beyond app availability: %s", body)
					}
					if mode == "scope_denied" {
						return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"code":99991672}`))}, nil
					}
					return response(`{"code":0}`), nil
				default:
					t.Fatal("unexpected repeated provider call")
					return nil, nil
				}
			})}
			err := c.ExpandAppAvailability(t.Context(), "cli_test", "fixture-secret", func() error {
				guardRan = true
				if mode == "guard_denied" {
					return denied
				}
				return nil
			})
			switch mode {
			case "guard_denied":
				if calls != 1 || !errors.Is(err, denied) {
					t.Fatal("revoked binding wasn't stopped before write", calls, err)
				}
			case "scope_denied":
				f, fOK := errors.AsType[*service.Error](err)
				if calls != 2 || !fOK || f.Code != "feishu_app_availability_rejected" {
					t.Fatal("missing scope looked successful", calls, err)
				}
			default:
				if calls != 2 || err != nil {
					t.Fatal(calls, err)
				}
			}
		})
	}
}
