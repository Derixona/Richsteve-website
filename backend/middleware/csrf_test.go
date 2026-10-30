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
