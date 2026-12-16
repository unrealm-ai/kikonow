package requestorigin

import (
	"context"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestIPRequestOrigin(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, tc := range []struct{ authority, peer, forwarded, want string }{
		{"192.0.2.23:18080", "203.0.113.2:81", "https", "http://192.0.2.23:18080"},
		{"192.0.2.23:443", "10.0.0.2:81", "https", "https://192.0.2.23"},
		{"192.0.2.23", "10.0.0.2:81", "https, http", "http://192.0.2.23"},
		{"[2001:db8::17]:18080", "", "", "http://[2001:db8::17]:18080"},
		{"[2001:db8::17]", "", "", "http://[2001:db8::17]"},
		{"example.test", "", "", ""},
		{"localhost:18080", "", "", "http://localhost:18080"},
		{"192.0.2.23:65536", "", "", ""},
		{"192.0.2.23:0", "", "", ""},
	} {
		r := httptest.NewRequest("POST", "http://example.test/", nil)
		r.Host, r.RemoteAddr = tc.authority, tc.peer
		r.Header.Set("X-Forwarded-Proto", tc.forwarded)
		r.Header.Set("X-Forwarded-Host", "198.51.100.11")
		if got := FromIPRequest(r, trusted); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.authority, got, tc.want)
		}
	}
}

func TestDynamicWriteConfiguredAddress(t *testing.T) {
	const configured = "https://kiko.example.test"
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, tc := range []struct {
		host, origin, remote, forwarded, saved string
		valid                                  bool
		lookups                                int
	}{
		{"kiko.example.test:443", configured, "10.0.0.4:443", "https", configured, true, 1},
		{"kiko.example.test", configured, "192.0.2.1:4222", "https", configured, false, 1},
		{"other.example.test", configured, "10.0.0.4:443", "https", configured, false, 1},
		{"kiko.example.test", "https://other.example.test", "10.0.0.4:443", "https", configured, false, 1},
		{"kiko.example.test", configured, "10.0.0.4:443", "https", "", false, 1},
		{"192.0.2.1:18080", "http://192.0.2.1:18080", "192.0.2.1:4222", "", configured, true, 0},
		{"localhost:18080", "http://localhost:18080", "192.0.2.1:4222", "", configured, true, 0},
	} {
		r := httptest.NewRequest("POST", "http://example.test/", nil)
		r.Host, r.RemoteAddr = tc.host, tc.remote
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("X-CSRF-Protection", "1")
		r.Header.Set("X-Forwarded-Proto", tc.forwarded)
		r.Header.Set("X-Forwarded-Host", "kiko.example.test")
		calls := 0
		got := ValidWrite(r, "", true, trusted, func(context.Context) (string, error) { calls++; return tc.saved, nil })
		if got != tc.valid || calls != tc.lookups {
			t.Errorf("%+v: got %t in %d calls", tc, got, calls)
		}
	}
}
