package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// runThroughSecurityHeaders drives one request through the middleware and
// returns the recorder it wrote to.
func runThroughSecurityHeaders(t *testing.T, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)
	return rec
}

// TestSecurityHeadersAreAlwaysSet pins the headers whose absence was the
// finding. They must be on every response, because the response an attacker
// most wants to control the type of is the one this server serves from a file
// an unprivileged user uploaded.
func TestSecurityHeadersAreAlwaysSet(t *testing.T) {
	rec := runThroughSecurityHeaders(t, httptest.NewRequest(http.MethodGet, "/", nil))

	want := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "strict-origin-when-cross-origin",
	}
	for header, value := range want {
		if got := rec.Header().Get(header); got != value {
			t.Errorf("%s = %q, want %q", header, got, value)
		}
	}
}

// TestContentSecurityPolicyClosesTheScriptVector checks the policy still
// restricts script-src, which is the directive that decides whether an
// injected <script> runs. If this list ever loses that clause the header is
// decorative, so the assertion is on the directive and not on the whole string.
func TestContentSecurityPolicyClosesTheScriptVector(t *testing.T) {
	rec := runThroughSecurityHeaders(t, httptest.NewRequest(http.MethodGet, "/", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Fatal("no Content-Security-Policy header was set")
	}

	for _, clause := range []string{
		"script-src",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	} {
		if !strings.Contains(csp, clause) {
			t.Errorf("Content-Security-Policy is missing %q:\n\t%s", clause, csp)
		}
	}

	// The checkout script lives on Paystack's host, so a policy that forgot it
	// would break the payment page. This is asserted here as well as in the
	// comment because "the CSP silently broke payments" is the failure mode
	// worth catching.
	if !strings.Contains(csp, "https://js.paystack.co") {
		t.Errorf("Content-Security-Policy does not allow the Paystack checkout script, "+
			"so the payment page would break:\n\t%s", csp)
	}

	// default-src must stay unset: the Paystack inline script makes network
	// calls from origins it does not document, and a default-src would apply to
	// them. See the comment on contentSecurityPolicy.
	if strings.Contains(csp, "default-src") {
		t.Errorf("Content-Security-Policy sets default-src, which would restrict the "+
			"Paystack checkout's own network calls:\n\t%s", csp)
	}
}

// TestHSTSOnlyOverTLS pins the condition that keeps the header off a plain-HTTP
// development server, where it would make the browser refuse the origin for a
// year.
func TestHSTSOnlyOverTLS(t *testing.T) {
	cases := []struct {
		name string
		req  *http.Request
		want bool
	}{
		{
			name: "plain http gets no HSTS",
			req:  httptest.NewRequest(http.MethodGet, "http://example.test/", nil),
			want: false,
		},
		{
			name: "proxy reports https",
			req: func() *http.Request {
				r := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
				r.Header.Set("X-Forwarded-Proto", "HTTPS")
				return r
			}(),
			want: true,
		},
		{
			name: "direct TLS",
			req:  httptest.NewRequest(http.MethodGet, "https://example.test/", nil),
			want: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := runThroughSecurityHeaders(t, tc.req).Header().Get("Strict-Transport-Security")
			if tc.want && got == "" {
				t.Error("expected Strict-Transport-Security to be set")
			}
			if !tc.want && got != "" {
				t.Errorf("expected no Strict-Transport-Security, got %q", got)
			}
		})
	}
}
