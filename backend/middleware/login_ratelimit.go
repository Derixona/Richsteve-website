package middleware

import (
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Brute-force protection for the login endpoint.
//
// WHY THIS EXISTS. POST /login accepted an unlimited number of password
// guesses from anyone on the internet. Nothing else on this server is a
// credential oracle -- the login response is identical for "no such account"
// and "wrong password", so an attacker cannot enumerate users -- but an
// unlimited oracle is still an oracle: a script can work through a dictionary
// against a known email address as fast as the network allows, and nothing in
// the application notices or slows it down. Passwords on this system are
// bcrypt-hashed, which buys time per guess, and this is what stops the number
// of guesses being unbounded.
//
// Only FAILED attempts count. That distinction matters for real use: a parent
// who logs in successfully is not penalised for having mistyped their password
// twice beforehand, and a successful login clears whatever was recorded.
//
// WHAT IT IS NOT. This is not a lockout. The window is short and the counter
// expires, so an attacker cannot use it to lock a known account out of the
// system indefinitely -- and since the key is the caller's address and not the
// account being attacked, one attacker cannot lock out a legitimate user at
// all.
//
// The counts are PER SERVER PROCESS and held in memory, exactly like the
// feedback throttle (see handlers/feedback.go). They reset on restart and are
// not shared between instances. That is a deliberate trade: the alternative is
// writing a row per login attempt into the database, which would make the
// school's own database a record of who tried to sign in and when. A
// deployment that runs several instances would want a shared counter, and this
// is the piece to change.
const (
	// loginMaxFailures is how many failed attempts one address may make
	// within loginFailureWindow before it is refused.
	loginMaxFailures = 10
	// loginFailureWindow is how long a failure is remembered. Ten attempts in
	// fifteen minutes is far more than any person needs and far less than a
	// dictionary attack requires.
	loginFailureWindow = 15 * time.Minute
	// loginThrottleMaxClients bounds the limiter's memory. At the bound the
	// map is cleared rather than allowed to grow without limit -- see allow().
	loginThrottleMaxClients = 10000
)

// loginThrottle holds the failed-attempt history, keyed by client address.
type loginThrottle struct {
	mu      sync.Mutex
	clients map[string][]time.Time
	// now is injectable so a test can advance time without sleeping.
	now func() time.Time
}

func newLoginThrottle() *loginThrottle {
	return &loginThrottle{clients: map[string][]time.Time{}, now: time.Now}
}

// allow reports whether this client may attempt a login now.
func (t *loginThrottle) allow(key string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := t.now()
	cutoff := now.Add(-loginFailureWindow)

	// Clear the whole map when it grows past the bound rather than letting
	// this limiter become the memory exhaustion it exists to prevent. As with
	// the feedback throttle, an attacker with a large address pool can reset
	// the counters this way; what is lost for that moment is rate limiting,
	// not authentication.
	if len(t.clients) > loginThrottleMaxClients {
		log.Printf("login: throttle map exceeded %d clients; resetting to bound memory use", loginThrottleMaxClients)
		t.clients = map[string][]time.Time{}
	}

	failures := t.clients[key]
	kept := failures[:0]
	for _, at := range failures {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) == 0 {
		delete(t.clients, key)
	} else {
		t.clients[key] = kept
	}

	return len(kept) < loginMaxFailures
}

// recordFailure notes one failed login from this client.
func (t *loginThrottle) recordFailure(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.clients[key] = append(t.clients[key], t.now())
}

// recordSuccess clears this client's failures, so a person who has just proved
// they know the password starts again with a full allowance.
func (t *loginThrottle) recordSuccess(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.clients, key)
}

// loginThrottleKey identifies the caller for rate-limiting purposes.
//
// It uses the peer address and deliberately NOT X-Forwarded-For: that header is
// supplied by the client unless a trusted proxy rewrites it, so keying on it
// would let an attacker bypass the limit by inventing a new value on every
// request. A rate limiter keyed on attacker-controlled input is not a rate
// limiter. (handlers/feedback.go makes the same choice for the same reason.)
func loginThrottleKey(r *http.Request) string {
	remote := strings.TrimSpace(r.RemoteAddr)
	if remote == "" {
		return "unknown"
	}
	if host, _, err := net.SplitHostPort(remote); err == nil {
		return host
	}
	return remote
}

// statusRecorder captures the status code a handler wrote, so the throttle can
// tell a successful login from a refused one without the login handler needing
// to know this wrapper exists.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(status int) {
	s.status = status
	s.ResponseWriter.WriteHeader(status)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

// LoginRateLimit wraps the login handler with the failed-attempt limiter
// described above.
//
// The throttle it uses is created here and held for the lifetime of the
// process, which is what makes the counts accumulate across requests. The
// injectable variant below exists only so a test can drive the clock.
func LoginRateLimit() func(http.Handler) http.Handler {
	return loginRateLimitWith(newLoginThrottle())
}

func loginRateLimitWith(throttle *loginThrottle) func(http.Handler) http.Handler {
	if throttle == nil {
		throttle = newLoginThrottle()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := loginThrottleKey(r)

			if !throttle.allow(key) {
				log.Printf("login: refusing an attempt from %s; too many failed attempts", key)
				w.Header().Set("Retry-After", "900")
				writeAuthError(w, http.StatusTooManyRequests,
					"Too many failed sign-in attempts. Please wait a few minutes and try again.")
				return
			}

			recorder := &statusRecorder{ResponseWriter: w}
			next.ServeHTTP(recorder, r)

			// A 2xx is a login that succeeded: the credentials were right, so
			// whatever was recorded for this address is no longer evidence of
			// anything. Everything else -- 400, 401, 403, 5xx -- is either a
			// refused sign-in or a malformed request, and both are counted so
			// that a script cannot probe for free with invalid bodies.
			if recorder.status >= 200 && recorder.status < 300 {
				throttle.recordSuccess(key)
				return
			}
			throttle.recordFailure(key)
		})
	}
}
