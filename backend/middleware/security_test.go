package middleware

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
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

	// default-src must stay unset. See the comment on contentSecurityPolicy:
	// nothing served by this origin needs it, and a fetch directive naming the
	// wrong origin blocks the load rather than degrading.
	if strings.Contains(csp, "default-src") {
		t.Errorf("Content-Security-Policy sets default-src, which would restrict "+
			"loads this origin currently permits:\n\t%s", csp)
	}

	// The two escapes that would undo the allow-list below. 'unsafe-eval' lets
	// a string be executed as code, which defeats naming hosts at all; a bare
	// wildcard lets anything load. Neither is needed by the popup.
	for _, escape := range []string{"'unsafe-eval'", "*"} {
		if strings.Contains(csp, escape) {
			t.Errorf("Content-Security-Policy contains %q, which is far broader than the "+
				"Paystack popup requires:\n\t%s", escape, csp)
		}
	}
}

// TestContentSecurityPolicyAllowsExactlyThePaystackPopupHosts is the counterpart
// to the script-vector test above.
//
// student/payment.html loads https://js.paystack.co/v2/inline.js and opens the
// checkout in an iframe on checkout.paystack.com, so both hosts have to be
// allowed or Pay Now cannot open a popup at all. The assertion is deliberately
// on the exact hosts: an allowance that drifted to a wildcard, or that followed
// the script into a directive it has no business in, is the way this permission
// stops being narrow, and nothing else in the suite would notice.
func TestContentSecurityPolicyAllowsExactlyThePaystackPopupHosts(t *testing.T) {
	rec := runThroughSecurityHeaders(t, httptest.NewRequest(http.MethodGet, "/", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Fatal("no Content-Security-Policy header was set")
	}

	directives := parseCSPDirectives(csp)

	// The script the page actually loads.
	if !strings.Contains(strings.Join(directives["script-src"], " "), "https://js.paystack.co") {
		t.Errorf("Content-Security-Policy does not allow https://js.paystack.co in script-src, "+
			"so Paystack Popup V2 (/v2/inline.js) is blocked, window.PaystackPop is "+
			"undefined, and Pay Now silently falls back to the hosted checkout:\n\t%s", csp)
	}

	// The frame the popup renders the checkout in.
	if !strings.Contains(strings.Join(directives["frame-src"], " "), "https://checkout.paystack.com") {
		t.Errorf("Content-Security-Policy does not allow https://checkout.paystack.com in "+
			"frame-src, so the popup has nowhere to render the checkout:\n\t%s", csp)
	}

	// Every other fetch on this site is same-origin, so connect-src must keep
	// 'self'. Dropping it would break the fee table, the result pages and the
	// admin screens while the popup still worked -- a failure that would read
	// as unrelated to payments.
	if !containsDirectiveValue(directives["connect-src"], "'self'") {
		t.Errorf("Content-Security-Policy's connect-src does not include 'self', so this "+
			"site's own fetches stop working:\n\t%s", csp)
	}

	// connect-src is a NARROWING, not a widening, and it is worth stating why,
	// because "the CSP gained a third-party origin" reads like the opposite.
	//
	// Before Popup V2 this policy set no connect-src at all. An unset fetch
	// directive is not a restriction -- it falls back to default-src, which is
	// also unset, so the browser permitted XHR and fetch to any origin
	// whatsoever. Naming 'self' and Paystack's API is strictly less than that.
	//
	// Paystack's API is named because the popup script resolves the transaction
	// from the browser. If it turns out not to need it, deleting that host is a
	// further narrowing and nothing else has to change.
	if !containsDirectiveValue(directives["connect-src"], "https://api.paystack.co") {
		t.Errorf("Content-Security-Policy's connect-src no longer names Paystack's API. If "+
			"that is deliberate, delete this assertion too -- the popup script is what "+
			"needs it:\n\t%s", csp)
	}

	// The allowance must not leak into a directive that would let Paystack (or
	// anything that compromised it) do more than load a script, render a frame,
	// and reach its own API.
	//
	// script-src executes, frame-src renders, connect-src reaches. Anywhere else
	// -- form-action, base-uri, img-src, style-src -- a Paystack host would mean
	// something the popup does not need, which is how a narrow permission turns
	// into a broad one without anyone deciding to broaden it.
	allowed := map[string]bool{"script-src": true, "frame-src": true, "connect-src": true}
	for name, values := range directives {
		if allowed[name] {
			continue
		}
		for _, value := range values {
			if strings.Contains(value, "paystack.com") || strings.Contains(value, "paystack.co") {
				t.Errorf("Content-Security-Policy names a Paystack host in %s (%q), which is "+
					"wider than the popup needs -- only script-src, frame-src and connect-src "+
					"should:\n\t%s", name, value, csp)
			}
		}
	}
}

// parseCSPDirectives splits a policy into directive name -> values, so the tests
// can ask which directive a host appears in rather than only whether the string
// occurs somewhere in the header.
func parseCSPDirectives(csp string) map[string][]string {
	directives := make(map[string][]string)
	for _, clause := range strings.Split(csp, ";") {
		fields := strings.Fields(clause)
		if len(fields) == 0 {
			continue
		}
		directives[fields[0]] = fields[1:]
	}
	return directives
}

func containsDirectiveValue(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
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

// The hash has to match the base layout byte for byte, or the theme script is silently
// blocked and every page flashes the wrong colours.
func TestThemeScriptHashMatchesTheShell(t *testing.T) {
	for _, shell := range []string{"../../frontend/templates/layouts/base.html"} {
		body, err := os.ReadFile(shell)
		if err != nil {
			t.Fatalf("read %s: %v", shell, err)
		}
		inline := regexp.MustCompile(`(?s)<script>(.*?)</script>`).FindAllSubmatch(body, -1)
		if len(inline) != 1 {
			t.Fatalf("%s has %d inline scripts; the CSP allows exactly the one it names", shell, len(inline))
		}
		sum := sha256.Sum256(inline[0][1])
		if got := "sha256-" + base64.StdEncoding.EncodeToString(sum[:]); got != themeScriptHash {
			t.Errorf("%s: the inline script hashes to %s, the CSP allows %s", shell, got, themeScriptHash)
		}
	}
}

func TestScriptsCannotRunInline(t *testing.T) {
	rec := httptest.NewRecorder()
	SecurityHeaders(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	policy := rec.Header().Get("Content-Security-Policy")
	scriptSrc, _, _ := strings.Cut(policy, ";")
	if strings.Contains(scriptSrc, "unsafe-inline") || strings.Contains(scriptSrc, "unsafe-eval") {
		t.Fatalf("script-src allows inline or eval: %s", scriptSrc)
	}
}

func TestSchoolMapFramePermissionIsNarrow(t *testing.T) {
	directives := parseCSPDirectives(contentSecurityPolicy)
	if !containsDirectiveValue(directives["frame-src"], "https://www.google.com") {
		t.Fatal("campus map blocked by frame-src")
	}
	if !containsDirectiveValue(directives["frame-src"], "https://checkout.paystack.com") || !containsDirectiveValue(directives["frame-ancestors"], "'none'") {
		t.Fatal("checkout or clickjacking protection changed")
	}
	for directive, values := range directives {
		if directive == "frame-src" {
			continue
		}
		for _, value := range values {
			if value == "https://www.google.com" || value == "https://*.google.com" {
				t.Fatal("Google iframe permission broadened into", directive)
			}
		}
	}
}
