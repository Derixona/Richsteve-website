package middleware

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// MaxJSONBodyBytes is the default ceiling for a request body (audit RSA-008).
	MaxJSONBodyBytes = 1 << 20
	// MaxMultipartBodyBytes is large enough for the application form, which carries
	// two files of 5 MB each. Handlers apply their own tighter limits.
	MaxMultipartBodyBytes = 12 << 20
)

// LimitRequestBody caps every request body, and refuses a declared oversize body
// before any of it is read. Before this only the upload handlers were capped, so
// the anonymous POST /login would decode a body of any size.
func LimitRequestBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && r.Body != http.NoBody {
			limit := int64(MaxJSONBodyBytes)
			if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
				limit = MaxMultipartBodyBytes
			}
			if r.ContentLength > limit {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Connection", "close")
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "The request is too large."})
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

// ClientAddress is the caller's address as the login limiter determines it: the
// forwarded client address only when the direct peer is a trusted proxy.
func ClientAddress(r *http.Request) string {
	return loginThrottleKey(r)
}

// fixedWindowLimiter counts requests per client over a fixed window.
type fixedWindowLimiter struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	clients map[string]*windowCount
}

type windowCount struct {
	start time.Time
	count int
}

const fixedWindowMaxClients = 10000

// allow reports whether this request may proceed and, when not, how long until the
// client's window ends.
func (l *fixedWindowLimiter) allow(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.clients[key]
	if !ok || now.Sub(entry.start) >= l.window {
		// Bounded memory: under a flood of distinct addresses, expired entries go
		// first, and if that frees nothing the table restarts.
		if !ok && len(l.clients) >= fixedWindowMaxClients {
			for k, v := range l.clients {
				if now.Sub(v.start) >= l.window {
					delete(l.clients, k)
				}
			}
			if len(l.clients) >= fixedWindowMaxClients {
				l.clients = make(map[string]*windowCount)
			}
		}
		l.clients[key] = &windowCount{start: now, count: 1}
		return true, 0
	}
	entry.count++
	return entry.count <= l.max, l.window - now.Sub(entry.start)
}

// RateLimit allows max requests per client address per window on a route, and
// answers 429 beyond that.
func RateLimit(max int, window time.Duration) func(http.Handler) http.Handler {
	limiter := &fixedWindowLimiter{max: max, window: window, clients: make(map[string]*windowCount)}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			allowed, wait := limiter.allow(ClientAddress(r), time.Now())
			if !allowed {
				log.Printf("event=rate_limited path=%q", r.URL.Path)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
				w.WriteHeader(http.StatusTooManyRequests)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "Too many attempts. Please wait a few minutes and try again."})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// isLoopbackHost reports whether a host header (with optional port) refers to
// the local machine (localhost, 127.0.0.1, ::1).
func isLoopbackHost(hostPort string) bool {
	h := strings.TrimSpace(hostPort)
	if strings.HasPrefix(h, "[") && strings.Contains(h, "]") {
		// IPv6 literal e.g. [::1]:8080 or [::1]
		h = h[1:strings.Index(h, "]")]
	} else if strings.Contains(h, ":") {
		h = strings.SplitN(h, ":", 2)[0]
	}
	h = strings.ToLower(strings.TrimSpace(h))
	if h == "localhost" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// CanonicalHost sends browsers from any other host to the one in canonicalOrigin,
// so that a session is only ever issued on the host Paystack and reset links return
// to. The session cookie is host-only, so a sign-in on the default Render host
// would be lost on the way back from a payment (audit RSA-010).
//
// Pass "" to disable it (e.g. in development environments where no external canonical
// origin redirect is configured). Only safe reads are redirected: a POST is never replayed
// elsewhere. /health, /healthz and the Paystack webhook are exempt,
// since the platform and Paystack call those directly.
//
// If allowLoopback is true (permitted ONLY when explicitly configured in non-deployed/
// development environments), requests with loopback Host headers (localhost, 127.0.0.1, ::1)
// are allowed without redirecting to canonicalOrigin. In production/staging (allowLoopback=false),
// loopback Host headers are NEVER exempt and cannot bypass canonical host enforcement.
func CanonicalHost(canonicalOrigin string, allowLoopback ...bool) func(http.Handler) http.Handler {
	origin := strings.TrimRight(strings.TrimSpace(canonicalOrigin), "/")
	host := ""
	if _, after, found := strings.Cut(origin, "://"); found {
		host = strings.ToLower(after)
	}
	exemptLoopback := len(allowLoopback) > 0 && allowLoopback[0]
	return func(next http.Handler) http.Handler {
		if host == "" {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			safeRead := r.Method == http.MethodGet || r.Method == http.MethodHead
			if safeRead && !strings.EqualFold(r.Host, host) &&
				!(exemptLoopback && isLoopbackHost(r.Host)) &&
				r.URL.Path != "/health" &&
				r.URL.Path != "/healthz" &&
				r.URL.Path != "/payment/webhook" {
				http.Redirect(w, r, origin+r.URL.RequestURI(), http.StatusMovedPermanently)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// failureRecorder notes the status a handler chose.
type failureRecorder struct {
	http.ResponseWriter
	status int
}

func (s *failureRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *failureRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// RecoverAndLogFailures answers a panicking handler with a 500 and writes one
// structured line for each server-side failure, which is the signal an operator
// or a log-based alert can act on (audit RSA-027). It logs the path only: query
// strings carry password-reset tokens and payment references.
func RecoverAndLogFailures(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &failureRecorder{ResponseWriter: w}
		start := time.Now()
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				log.Printf(`event=panic method=%s path=%q value=%q`, r.Method, r.URL.Path, panicText(v))
				if rec.status == 0 {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusInternalServerError)
					_ = json.NewEncoder(w).Encode(map[string]string{"error": "Something went wrong. Please try again."})
				}
				return
			}
			if rec.status >= http.StatusInternalServerError {
				log.Printf(`event=server_error method=%s path=%q status=%d duration_ms=%d`, r.Method, r.URL.Path, rec.status, time.Since(start).Milliseconds())
			}
		}()
		next.ServeHTTP(rec, r)
	})
}

func panicText(v any) string {
	if err, ok := v.(error); ok {
		return err.Error()
	}
	if s, ok := v.(string); ok {
		return s
	}
	return "non-error panic"
}
