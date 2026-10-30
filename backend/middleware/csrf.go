package middleware

import (
	"net/http"
	"net/url"
	"strings"
)

// SameOriginWrites rejects cross-origin browser mutations, including login
// CSRF. SameSite cookies alone do not protect against sibling subdomains.
// Non-browser clients without browser origin metadata remain compatible.
// Paystack authenticates its server-to-server callback with an HMAC instead.
func SameOriginWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions || r.URL.Path == "/payment/webhook" {
			next.ServeHTTP(w, r)
			return
		}
		site := r.Header.Get("Sec-Fetch-Site")
		if site == "cross-site" || site == "same-site" {
			writeAuthError(w, http.StatusForbidden, "Cross-origin requests are not permitted")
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
			if err != nil || origin.User != nil || !strings.EqualFold(origin.Host, r.Host) || origin.Scheme != scheme {
				writeAuthError(w, http.StatusForbidden, "Cross-origin requests are not permitted")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
