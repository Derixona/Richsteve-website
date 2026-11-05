package middleware

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// loginTestServer wires the limiter in front of a stub login handler that
// answers with the status the test asks for, so the limiter's behaviour can be
// observed without a database or a real credential check.
func loginTestServer(t *testing.T, throttle *loginThrottle, status int) http.Handler {
	t.Helper()
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
	})
	return loginRateLimitWith(throttle)(inner)
}

// attempt fires one login request from the given peer address.
func attempt(handler http.Handler, addr string) int {
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.RemoteAddr = addr
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec.Code
}

// TestLoginRateLimitBlocksAfterRepeatedFailures is the core brute-force case:
// an address that keeps getting the password wrong is eventually refused, and
// the refusal is a 429 rather than another credential check.
func TestLoginRateLimitBlocksAfterRepeatedFailures(t *testing.T) {
	throttle := newLoginThrottle()
	handler := loginTestServer(t, throttle, http.StatusUnauthorized)

	const addr = "203.0.113.7:5555"
	for i := 0; i < loginMaxFailures; i++ {
		if got := attempt(handler, addr); got != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d, want %d while under the limit", i+1, got, http.StatusUnauthorized)
		}
	}

	if got := attempt(handler, addr); got != http.StatusTooManyRequests {
		t.Errorf("attempt %d = %d, want %d once the limit is reached",
			loginMaxFailures+1, got, http.StatusTooManyRequests)
	}
}

// TestLoginRateLimitIsPerAddress checks that one address being throttled does
// not lock anybody else out -- the limiter must not become a way to deny
// service to the whole school.
func TestLoginRateLimitIsPerAddress(t *testing.T) {
	throttle := newLoginThrottle()
	handler := loginTestServer(t, throttle, http.StatusUnauthorized)

	const attacker = "203.0.113.7:5555"
	for i := 0; i < loginMaxFailures+1; i++ {
		attempt(handler, attacker)
	}
	if got := attempt(handler, attacker); got != http.StatusTooManyRequests {
		t.Fatalf("attacker was not throttled: got %d", got)
	}

	if got := attempt(handler, "198.51.100.9:5555"); got != http.StatusUnauthorized {
		t.Errorf("a different address = %d, want %d; one client's failures must not "+
			"throttle another", got, http.StatusUnauthorized)
	}
}

// TestLoginRateLimitSuccessClearsFailures pins the behaviour that keeps the
// limiter from punishing a person: mistyping twice and then signing in
// correctly must leave a full allowance behind.
func TestLoginRateLimitSuccessClearsFailures(t *testing.T) {
	throttle := newLoginThrottle()
	const addr = "203.0.113.7:5555"

	failing := loginTestServer(t, throttle, http.StatusUnauthorized)
	for i := 0; i < loginMaxFailures-1; i++ {
		attempt(failing, addr)
	}

	succeeding := loginTestServer(t, throttle, http.StatusOK)
	if got := attempt(succeeding, addr); got != http.StatusOK {
		t.Fatalf("the successful login was refused: got %d", got)
	}

	// The failures before it must be gone, so a full run of failures is
	// available again rather than one attempt away from a lockout.
	for i := 0; i < loginMaxFailures; i++ {
		if got := attempt(failing, addr); got != http.StatusUnauthorized {
			t.Fatalf("attempt %d after a success = %d, want %d; the success did not "+
				"clear the recorded failures", i+1, got, http.StatusUnauthorized)
		}
	}
}

// TestLoginRateLimitWindowExpires checks the refusal is temporary. Without
// this, the limiter would be a permanent lockout of any address that once
// failed ten times -- including one behind a shared NAT.
func TestLoginRateLimitWindowExpires(t *testing.T) {
	now := time.Now()
	throttle := newLoginThrottle()
	throttle.now = func() time.Time { return now }

	handler := loginTestServer(t, throttle, http.StatusUnauthorized)
	const addr = "203.0.113.7:5555"
	for i := 0; i < loginMaxFailures+1; i++ {
		attempt(handler, addr)
	}
	if got := attempt(handler, addr); got != http.StatusTooManyRequests {
		t.Fatalf("expected to be throttled, got %d", got)
	}

	// Step past the window and the allowance must be back.
	now = now.Add(loginFailureWindow + time.Second)
	if got := attempt(handler, addr); got != http.StatusUnauthorized {
		t.Errorf("after the window expired = %d, want %d (the refusal must not be "+
			"permanent)", got, http.StatusUnauthorized)
	}
}

// TestLoginRateLimitCountsNonCredentialFailures checks that a malformed request
// costs an attempt too. If only 401s counted, a script could send unlimited
// invalid bodies for free.
func TestLoginRateLimitCountsNonCredentialFailures(t *testing.T) {
	throttle := newLoginThrottle()
	handler := loginTestServer(t, throttle, http.StatusBadRequest)
	const addr = "203.0.113.7:5555"

	for i := 0; i < loginMaxFailures; i++ {
		attempt(handler, addr)
	}
	if got := attempt(handler, addr); got != http.StatusTooManyRequests {
		t.Errorf("a run of 400s was not counted: got %d, want %d", got, http.StatusTooManyRequests)
	}
}

// TestLoginRateLimitUsesPeerAddressNotForwardedHeader pins the choice that
// makes the limiter work at all. X-Forwarded-For is client-supplied unless a
// trusted proxy rewrites it, so keying on it would let an attacker reset their
// own allowance on every request.
func TestLoginRateLimitUsesPeerAddressNotForwardedHeader(t *testing.T) {
	throttle := newLoginThrottle()
	handler := loginTestServer(t, throttle, http.StatusUnauthorized)
	const addr = "203.0.113.7:5555"

	for i := 0; i < loginMaxFailures+1; i++ {
		attempt(handler, addr)
	}

	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.RemoteAddr = addr
	// A fresh forged value each time must not buy a fresh allowance.
	req.Header.Set("X-Forwarded-For", "10.0.0.99")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("spoofing X-Forwarded-For bypassed the limiter: got %d, want %d",
			rec.Code, http.StatusTooManyRequests)
	}
}

// TestLoginRateLimitUsesForwardedClientBehindProxy covers the deployment the
// application actually runs on: Render terminates TLS and forwards over HTTP,
// so the peer is the load balancer (a private address) for every user. Without
// the forwarded address, ten failures would lock out the whole school.
func TestLoginRateLimitUsesForwardedClientBehindProxy(t *testing.T) {
	throttle := newLoginThrottle()
	handler := loginTestServer(t, throttle, http.StatusUnauthorized)

	behindProxy := func(client string) int {
		req := httptest.NewRequest(http.MethodPost, "/login", nil)
		// The load balancer's address, identical for every caller.
		req.RemoteAddr = "10.20.30.40:1234"
		// Cloudflare's edge overwrites this with the real client address.
		req.Header.Set("CF-Connecting-IP", client)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}

	for i := 0; i < loginMaxFailures; i++ {
		behindProxy("198.51.100.7")
	}
	if got := behindProxy("198.51.100.7"); got != http.StatusTooManyRequests {
		t.Errorf("the failing client = %d, want %d", got, http.StatusTooManyRequests)
	}
	// A different parent behind the same balancer must still be able to sign
	// in. This is the regression the shared private peer address produced.
	if got := behindProxy("198.51.100.8"); got != http.StatusUnauthorized {
		t.Errorf("an unrelated client = %d, want %d (the limiter went global)",
			got, http.StatusUnauthorized)
	}
}

// TestLoginThrottleKey pins the key choice directly, including the parsing
// that keeps a malformed header from becoming a bypass or a shared bucket.
func TestLoginThrottleKey(t *testing.T) {
	cases := []struct {
		name   string
		remote string
		cf     string
		xff    string
		want   string
	}{
		{
			name:   "direct public peer ignores forged forwarded headers",
			remote: "203.0.113.9:5555",
			cf:     "10.0.0.1",
			xff:    "10.0.0.2",
			want:   "203.0.113.9",
		},
		{
			name:   "cloudflare header wins behind a private proxy peer",
			remote: "10.0.0.5:443",
			cf:     "198.51.100.7",
			xff:    "not-an-ip",
			want:   "198.51.100.7",
		},
		{
			name:   "rightmost forwarded hop is used without the cloudflare header",
			remote: "10.0.0.5:443",
			xff:    "203.0.113.99, 198.51.100.8",
			want:   "198.51.100.8",
		},
		{
			name:   "forwarded value with a port is parsed",
			remote: "192.168.1.10:443",
			xff:    "198.51.100.9:6000",
			want:   "198.51.100.9",
		},
		{
			name:   "unparseable forwarded headers fall back to the peer",
			remote: "10.0.0.5:443",
			cf:     "unknown",
			xff:    "also/not/ip",
			want:   "10.0.0.5",
		},
		{
			name:   "ipv6 loopback proxy and forwarded client",
			remote: "[::1]:443",
			cf:     "2001:db8::1",
			want:   "2001:db8::1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/login", nil)
			req.RemoteAddr = tc.remote
			if tc.cf != "" {
				req.Header.Set("CF-Connecting-IP", tc.cf)
			}
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			if got := loginThrottleKey(req); got != tc.want {
				t.Errorf("loginThrottleKey() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestStatusRecorderCapturesImplicitOK guards the wrapper itself: a handler
// that writes a body without ever calling WriteHeader has implicitly answered
// 200, and failing to notice that would count every successful login as a
// failure.
func TestStatusRecorderCapturesImplicitOK(t *testing.T) {
	rec := httptest.NewRecorder()
	sr := &statusRecorder{ResponseWriter: rec}
	if _, err := sr.Write([]byte("{}")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if sr.status != http.StatusOK {
		t.Errorf("status = %d, want %d", sr.status, http.StatusOK)
	}
}

// A distributed attack on one account comes from many addresses, which the
// per-address limit cannot see.
func TestLoginIsLimitedPerAccountAcrossAddresses(t *testing.T) {
	refused := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	h := loginRateLimitWith(newLoginThrottle())(refused)
	send := func(i int, identifier string) int {
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"`+identifier+`","password":"x"}`))
		req.RemoteAddr = fmt.Sprintf("8.8.%d.%d:1", i/250, i%250)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 0; i < loginMaxAccountFailures; i++ {
		if got := send(i, "Victim@Example.com"); got != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, got)
		}
	}
	if got := send(1000, "victim@example.com"); got != http.StatusTooManyRequests {
		t.Fatalf("the account limit did not apply, ignoring case: %d", got)
	}
	if got := send(1001, "someone-else@example.com"); got != http.StatusUnauthorized {
		t.Fatalf("another account was affected: %d", got)
	}
}

// The handler still receives the whole body.
func TestLoginBodySurvivesTheAccountCheck(t *testing.T) {
	var got string
	echo := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = string(b)
	})
	body := `{"email":"a@example.com","password":"secret"}`
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body))
	loginRateLimitWith(newLoginThrottle())(echo).ServeHTTP(httptest.NewRecorder(), req)
	if got != body {
		t.Fatalf("handler read %q", got)
	}
}
