package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSameOriginWrites(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, origin, referer, site string
		want                                      int
	}{
		{"same origin", "POST", "/login", "http://school.test", "", "same-origin", 204},
		{"cross origin", "POST", "/login", "http://evil.test", "", "", 403},
		{"sibling domain", "POST", "/register", "http://child.school.test", "", "same-site", 403},
		{"null origin", "POST", "/login", "null", "", "", 403},
		{"referer fallback", "PUT", "/change-password", "", "http://evil.test/page", "", 403},
		{"same referer", "POST", "/logout", "", "http://school.test/page", "", 204},
		{"fetch metadata", "POST", "/logout", "", "", "cross-site", 403},
		{"scheme mismatch", "POST", "/logout", "https://school.test", "", "", 403},
		{"nonbrowser client", "POST", "/login", "", "", "", 204},
		{"read navigation", "GET", "/login", "http://evil.test", "", "cross-site", 204},
		{"signed webhook exemption", "POST", "/payment/webhook", "http://paystack.test", "", "", 204},
		{"webhook prefix not exempt", "POST", "/payment/webhook/extra", "http://evil.test", "", "", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "http://school.test"+tc.path, nil)
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Referer", tc.referer)
			r.Header.Set("Sec-Fetch-Site", tc.site)
			w := httptest.NewRecorder()
			SameOriginWrites(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d", w.Code, tc.want)
			}
		})
	}
}
func TestSameOriginWritesTLSProxy(t *testing.T) {
	r := httptest.NewRequest("POST", "http://school.test/login", nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("Origin", "https://school.test")
	w := httptest.NewRecorder()
	SameOriginWrites(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, r)
	if w.Code != 204 {
		t.Fatalf("status %d", w.Code)
	}
}

// Behind a TLS-terminating proxy or preview host, this process sees an
// internal Host and plain http while the browser's Origin is the public
// https host. The browser-attested Sec-Fetch-Site and the proxy's forwarded
// host/proto headers must carry the request through; a cross-site fetch
// metadata value must still refuse it no matter what the headers claim.
func TestSameOriginWritesProxyHeaders(t *testing.T) {
	for _, tc := range []struct {
		name    string
		origin  string
		headers map[string]string
		want    int
	}{
		{"forwarded host and proto", "https://3000-abc.e2b.app", map[string]string{
			"X-Forwarded-Host": "3000-abc.e2b.app", "X-Forwarded-Proto": "https",
		}, 204},
		{"forwarded host with default port", "https://3000-abc.e2b.app", map[string]string{
			"X-Forwarded-Host": "3000-abc.e2b.app:443", "X-Forwarded-Proto": "https",
		}, 204},
		{"rfc7239 forwarded", "https://3000-abc.e2b.app", map[string]string{
			"Forwarded": `for=203.0.113.1;proto=https;host=3000-abc.e2b.app`,
		}, 204},
		{"browser attested same-origin", "https://3000-abc.e2b.app", map[string]string{
			"Sec-Fetch-Site": "same-origin",
		}, 204},
		{"cross-site stays refused despite forwarded headers", "https://evil.test", map[string]string{
			"X-Forwarded-Host": "evil.test", "X-Forwarded-Proto": "https", "Sec-Fetch-Site": "cross-site",
		}, 403},
		{"forwarded host mismatch", "https://evil.test", map[string]string{
			"X-Forwarded-Host": "3000-abc.e2b.app", "X-Forwarded-Proto": "https",
		}, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The internal address this process actually sees behind the proxy.
			r := httptest.NewRequest("POST", "http://internal:3000/login", nil)
			r.Header.Set("Origin", tc.origin)
			for key, value := range tc.headers {
				r.Header.Set(key, value)
			}
			w := httptest.NewRecorder()
			SameOriginWrites(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d", w.Code, tc.want)
			}
		})
	}
}
