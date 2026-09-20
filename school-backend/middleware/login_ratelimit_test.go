package middleware

import (
	"net/http"
	"net/http/httptest"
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
