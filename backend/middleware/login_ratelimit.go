package middleware

import (
	"bytes"
	"encoding/json"
	"io"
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
	return t.allowUpTo(key, loginMaxFailures)
}

// allowUpTo is allow with an explicit limit.
func (t *loginThrottle) allowUpTo(key string, limit int) bool {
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

	return len(kept) < limit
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
// Normally it is the peer address. X-Forwarded-For is client-supplied and
// untrusted, so a limiter keyed on it could be bypassed by inventing a new
// value on every request.
//
// BEHIND A LOAD BALANCER, THOUGH, THE PEER ADDRESS IS NOT THE CALLER. Render
// (where this application is deployed) terminates TLS at its load balancer and
// forwards every request to the service over HTTP; the service therefore sees
// the balancer as its peer for every user. Keying on that shared address
// silently turns the per-client limiter into a GLOBAL one: ten failed
// passwords from anywhere on the internet would refuse every teacher, parent
// and student for the next fifteen minutes. The proof is in the comment on
// this deployment's own forwarding, not in a header the application can
// inspect.
//
// So the forwarded address is used -- but only when the immediate peer is a
// private, loopback or link-local address. Such a peer cannot be a client on
// the public internet: an attacker cannot complete a TCP handshake with a
// private source address from outside. A deployment that exposes the service
// directly (local development, or a host without a proxy) keeps the original
// behaviour untouched. The header is parsed defensively: CF-Connecting-IP is
// preferred because the live deployment sits behind Cloudflare, which sets it
// to the real client and overwrites any client-supplied value; otherwise the
// RIGHTMOST X-Forwarded-For entry is used, because each proxy appends the
// address it saw, making the last entry the one added by the nearest trusted
// hop. Nothing here is used for authentication -- it only decides which
// bucket a failed attempt is counted in.
func loginThrottleKey(r *http.Request) string {
	peer := peerHost(r)
	if peer == "" {
		return "unknown"
	}
	if ip := net.ParseIP(peer); ip != nil && isProxyPeer(ip) {
		if client := forwardedClientIP(r); client != "" {
			return client
		}
	}
	return peer
}

// peerHost returns the host part of the connection's remote address.
func peerHost(r *http.Request) string {
	remote := strings.TrimSpace(r.RemoteAddr)
	if remote == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(remote); err == nil {
		return host
	}
	return remote
}

// isProxyPeer reports whether an address can only be a proxy or a local
// caller, never an internet client.
func isProxyPeer(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()
}

// forwardedClientIP extracts the caller's address from the forwarding headers,
// or returns "" when there is none that parses as an IP.
func forwardedClientIP(r *http.Request) string {
	// Cloudflare overwrites CF-Connecting-IP at its edge, so it cannot be
	// chosen by the caller even though it arrives as a request header.
	if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
		if ip := parseIPValue(cf); ip != nil {
			return ip.String()
		}
	}

	xff := r.Header.Get("X-Forwarded-For")
	if strings.TrimSpace(xff) == "" {
		return ""
	}
	parts := strings.Split(xff, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		if ip := parseIPValue(strings.TrimSpace(parts[i])); ip != nil {
			return ip.String()
		}
	}
	return ""
}

// parseIPValue accepts a bare IP, a bracketed IPv6 address, or either with a
// port, and returns nil for anything else.
func parseIPValue(value string) net.IP {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	}
	value = strings.Trim(value, "[]")
	return net.ParseIP(value)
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

// loginMaxAccountFailures limits guesses against one account from ANY number of
// addresses, which the per-address limit cannot see. It is deliberately higher than the
// per-address limit and expires with the same window: anyone can provoke it for a known
// account, so it must slow a distributed attack without becoming an easy way to keep
// someone out for long.
const loginMaxAccountFailures = 30

// loginAccountKey reads the identifier out of the login body, and puts the body back
// for the handler. A body that is not JSON yields no key; the address limit still applies.
func loginAccountKey(r *http.Request) string {
	if r.Body == nil {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if err != nil {
		return ""
	}
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), r.Body))
	var creds struct {
		Email string `json:"email"`
		ID    string `json:"id"`
	}
	if json.Unmarshal(body, &creds) != nil {
		return ""
	}
	identifier := strings.TrimSpace(creds.Email)
	if identifier == "" {
		identifier = strings.TrimSpace(creds.ID)
	}
	if identifier == "" {
		return ""
	}
	return "account:" + strings.ToLower(identifier)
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
			accountKey := loginAccountKey(r)

			if !throttle.allow(key) || (accountKey != "" && !throttle.allowUpTo(accountKey, loginMaxAccountFailures)) {
				log.Printf("event=rate_limited path=%q scope=login", r.URL.Path)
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
				if accountKey != "" {
					throttle.recordSuccess(accountKey)
				}
				return
			}
			throttle.recordFailure(key)
			if accountKey != "" {
				throttle.recordFailure(accountKey)
			}
		})
	}
}
