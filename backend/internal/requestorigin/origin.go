// Package requestorigin validates same-origin writes for host installations with no fixed environment address.
// Its result describes this request, not a canonical URL for third-party callbacks.
package requestorigin

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

func FromIPRequest(r *http.Request, trusted []netip.Prefix) string {
	host := r.Host
	ipText := host
	var portNumber uint64
	if h, port, err := net.SplitHostPort(host); err == nil {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return ""
		}
		ipText = h
		portNumber = n
	} else if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		ipText = host[1 : len(host)-1]
	} else if strings.Contains(host, ":") {
		return ""
	}
	bracketed := strings.HasPrefix(host, "[")
	authority := "localhost"
	if bracketed || !strings.EqualFold(ipText, "localhost") {
		ip, err := netip.ParseAddr(ipText)
		if err != nil || ip.Zone() != "" || bracketed != ip.Is6() {
			return ""
		}
		// Browsers serialize IPv6 and default ports canonically.
		authority = ip.String()
		if ip.Is6() {
			authority = "[" + authority + "]"
		}
	}
	scheme := RequestScheme(r, trusted)
	if portNumber != 0 && !isDefaultPort(scheme, portNumber) {
		authority += ":" + strconv.FormatUint(portNumber, 10)
	}
	return (&url.URL{Scheme: scheme, Host: authority}).String()
}

func isDefaultPort(scheme string, port uint64) bool {
	return scheme == "http" && port == 80 || scheme == "https" && port == 443
}

// RequestScheme ignores forwarded host and uses forwarded scheme only from an explicitly trusted peer.
func RequestScheme(r *http.Request, trusted []netip.Prefix) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if peerHost, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		if peer, err := netip.ParseAddr(peerHost); err == nil {
			for _, p := range trusted {
				if p.Contains(peer.Unmap()) {
					forwarded := r.Header.Values("X-Forwarded-Proto")
					if len(forwarded) == 1 && (forwarded[0] == "http" || forwarded[0] == "https") {
						scheme = forwarded[0]
					}
					break
				}
			}
		}
	}
	return scheme
}

type Lookup func(context.Context) (string, error)

// fromConfiguredAddress allows only the canonical database-configured address.
// IP and localhost requests bypass the lookup entirely.
func fromConfiguredAddress(r *http.Request, trusted []netip.Prefix, lookup Lookup) string {
	if direct := FromIPRequest(r, trusted); direct != "" || lookup == nil {
		return direct
	}
	scheme := RequestScheme(r, trusted)
	if strings.ContainsAny(r.Host, "/@%\\?#[], \t\r\n") {
		return ""
	}
	raw, err := url.Parse(scheme + "://" + strings.ToLower(r.Host))
	if err != nil || raw.Hostname() == "" || strings.HasSuffix(raw.Host, ":") {
		return ""
	}
	authority := raw.Hostname()
	if port := raw.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return ""
		}
		if !isDefaultPort(scheme, n) {
			authority = net.JoinHostPort(authority, strconv.FormatUint(n, 10))
		}
	}
	candidate := scheme + "://" + authority
	configured, err := lookup(r.Context())
	if err != nil || configured != candidate {
		return ""
	}
	return configured
}

// ValidWrite preserves the existing CSRF header requirement and permits an
// absent Origin for clients that do not send one. A dynamic host must still
// have a valid request authority, and an Origin must exactly match it.
func ValidWrite(r *http.Request, fixed string, dynamic bool, trusted []netip.Prefix, lookup Lookup) bool {
	if r.Header.Get("X-CSRF-Protection") != "1" {
		return false
	}
	if dynamic {
		fixed = fromConfiguredAddress(r, trusted, lookup)
		if fixed == "" {
			return false
		}
	}
	got := r.Header.Values("Origin")
	return len(got) == 0 || len(got) == 1 && (got[0] == "" || got[0] == fixed)
}
