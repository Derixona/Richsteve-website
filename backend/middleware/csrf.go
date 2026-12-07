package middleware

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// SameOriginWrites rejects cross-origin browser mutations, including login
// CSRF. SameSite cookies alone do not protect against sibling subdomains.
// Non-browser clients without browser origin metadata remain compatible.
// Paystack authenticates its server-to-server callback with an HMAC instead.
//
// Two browser signals are used, in order:
//
//  1. Fetch metadata (Sec-Fetch-Site). The browser computes it and web content
//     cannot forge it -- Sec-* headers are forbidden headers. "same-origin"
//     is therefore accepted outright, which is what makes the app work behind
//     a TLS-terminating proxy or preview host whose public host/scheme differ
//     from what this process sees (r.Host is the internal address, the scheme
//     looks like plain http). "cross-site" and "same-site" (a sibling
//     subdomain) are refused.
//  2. For browsers without fetch metadata, the Origin (falling back to
//     Referer) must match this app's public host and scheme. The public host
//     is r.Host, or the proxy-supplied X-Forwarded-Host / Forwarded host when
//     present. Browsers cannot attach those headers to a cross-origin form
//     submission, and a fetch that sets them is a non-simple request whose
//     CORS preflight this app never approves -- so trusting them here does not
//     open a cross-origin hole, and it keeps the check working for older
//     browsers behind a proxy.
func SameOriginWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions || r.URL.Path == "/payment/webhook" {
			next.ServeHTTP(w, r)
			return
		}
		switch strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))) {
		case "cross-site", "same-site":
			writeAuthError(w, http.StatusForbidden, "Cross-origin requests are not permitted")
			return
		case "same-origin":
			next.ServeHTTP(w, r)
			return
		}
		source := r.Header.Get("Origin")
		if source == "" {
			source = r.Header.Get("Referer")
		}
		if source != "" {
			origin, err := url.Parse(source)
			scheme := "http"
			if requestIsHTTPS(r) {
				scheme = "https"
			}
			if err != nil || origin.User != nil || origin.Host == "" ||
				!originHostMatches(r, origin.Host) || !strings.EqualFold(origin.Scheme, scheme) {
				writeAuthError(w, http.StatusForbidden, "Cross-origin requests are not permitted")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// originHostMatches reports whether the Origin host is this app's host: either
// the Host the request arrived with, or the public host a proxy says it
// forwarded for (X-Forwarded-Host, else the RFC 7239 Forwarded header).
func originHostMatches(r *http.Request, originHost string) bool {
	if hostEqual(originHost, r.Host) {
		return true
	}
	if forwarded := forwardedHost(r); forwarded != "" {
		return hostEqual(originHost, forwarded)
	}
	return false
}

// hostEqual compares two hosts case-insensitively, ignoring an explicitly
// stated default port (":443"/":80"), which browsers omit from Origin but a
// proxy may include in X-Forwarded-Host. A non-default port (":3000") is
// significant and must match.
func hostEqual(a, b string) bool {
	return strings.EqualFold(stripDefaultPort(a), stripDefaultPort(b))
}

func stripDefaultPort(host string) string {
	host = strings.TrimSpace(host)
	for _, suffix := range []string{":443", ":80"} {
		if strings.HasSuffix(host, suffix) {
			return host[:len(host)-len(suffix)]
		}
	}
	return host
}

// forwardedHost returns the public host reported by a proxy, or "" when the
// request carries no forwarding headers.
func forwardedHost(r *http.Request) string {
	if host := firstHeaderValue(r.Header.Get("X-Forwarded-Host")); host != "" {
		return host
	}
	return forwardedField(r, "host")
}

// forwardedProto returns the public scheme reported by a proxy
// (X-Forwarded-Proto, else the Forwarded header's proto), or "".
func forwardedProto(r *http.Request) string {
	if proto := firstHeaderValue(r.Header.Get("X-Forwarded-Proto")); proto != "" {
		return proto
	}
	if proto := firstHeaderValue(r.Header.Get("X-Forwarded-Protocol")); proto != "" {
		return proto
	}
	return forwardedField(r, "proto")
}

// forwardedField extracts one field (host/proto/for) from the first entry of
// an RFC 7239 Forwarded header, e.g. `Forwarded: for=1.2.3.4;proto=https;host=x`.
func forwardedField(r *http.Request, field string) string {
	header := firstHeaderValue(r.Header.Get("Forwarded"))
	for _, part := range strings.Split(header, ";") {
		key, value, found := strings.Cut(part, "=")
		if !found || !strings.EqualFold(strings.TrimSpace(key), field) {
			continue
		}
		value = strings.TrimSpace(value)
		if unquoted, err := strconv.Unquote(value); err == nil {
			value = unquoted
		}
		return value
	}
	return ""
}

// firstHeaderValue returns the first entry of a possibly list-valued header.
func firstHeaderValue(value string) string {
	first, _, _ := strings.Cut(value, ",")
	return strings.TrimSpace(first)
}
