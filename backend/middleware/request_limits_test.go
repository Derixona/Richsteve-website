package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func readAll(t *testing.T) (http.Handler, *bool) {
	reached := false
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		if _, err := io.ReadAll(r.Body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
		}
	}), &reached
}

func TestDeclaredOversizeBodyIsRefusedBeforeTheHandler(t *testing.T) {
	next, reached := readAll(t)
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(strings.Repeat("x", 5<<20)))
	rec := httptest.NewRecorder()
	LimitRequestBody(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("got %d", rec.Code)
	}
	if *reached {
		t.Fatal("the handler ran")
	}
}

// A chunked body declares no length, so the reader has to stop it.
func TestUndeclaredOversizeBodyIsStoppedAtTheLimit(t *testing.T) {
	next, _ := readAll(t)
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(strings.Repeat("x", 2<<20)))
	req.ContentLength = -1
	rec := httptest.NewRecorder()
	LimitRequestBody(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestMultipartGetsTheLargerAllowance(t *testing.T) {
	next, reached := readAll(t)
	req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(strings.Repeat("x", 11<<20)))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	rec := httptest.NewRecorder()
	LimitRequestBody(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !*reached {
		t.Fatalf("a legal application got %d", rec.Code)
	}
}

func TestCanonicalHost(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

	// Production configuration: canonical origin set, allowLoopback is false (default)
	hProd := CanonicalHost("https://richsteveschool.com.ng")(ok)
	prodCases := []struct {
		method, host, target string
		forwardedHost        string
		want                 int
	}{
		// Canonical host passes through
		{"GET", "richsteveschool.com.ng", "/login", "", http.StatusOK},
		{"GET", "RICHSTEVESCHOOL.COM.NG", "/", "", http.StatusOK},
		// Production redirects Render domain
		{"GET", "richsteve-school.onrender.com", "/login?x=1", "", http.StatusMovedPermanently},
		{"HEAD", "richsteve-school.onrender.com", "/", "", http.StatusMovedPermanently},
		// Production must NEVER exempt loopback addresses (defending against host header injection)
		{"GET", "localhost", "/", "", http.StatusMovedPermanently},
		{"GET", "localhost:8080", "/", "", http.StatusMovedPermanently},
		{"GET", "127.0.0.1", "/academics", "", http.StatusMovedPermanently},
		{"GET", "127.0.0.1:8080", "/gallery", "", http.StatusMovedPermanently},
		{"GET", "[::1]", "/apply", "", http.StatusMovedPermanently},
		{"GET", "[::1]:8080", "/about", "", http.StatusMovedPermanently},
		// Arbitrary malicious hosts
		{"GET", "evil.attacker.com", "/", "", http.StatusMovedPermanently},
		{"GET", "evil.attacker.com:8080", "/", "", http.StatusMovedPermanently},
		// Spoofed X-Forwarded-Host header is NOT trusted
		{"GET", "richsteve-school.onrender.com", "/", "richsteveschool.com.ng", http.StatusMovedPermanently},
		{"GET", "evil.attacker.com", "/", "localhost:8080", http.StatusMovedPermanently},
		// Health & webhook exemptions
		{"GET", "richsteve-school.onrender.com", "/health", "", http.StatusOK},
		{"GET", "richsteve-school.onrender.com", "/healthz", "", http.StatusOK},
		{"POST", "richsteve-school.onrender.com", "/payment/webhook", "", http.StatusOK},
		{"POST", "richsteve-school.onrender.com", "/login", "", http.StatusOK},
	}
	for _, c := range prodCases {
		req := httptest.NewRequest(c.method, c.target, nil)
		req.Host = c.host
		if c.forwardedHost != "" {
			req.Header.Set("X-Forwarded-Host", c.forwardedHost)
		}
		rec := httptest.NewRecorder()
		hProd.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("Production %s %s%s (X-Forwarded-Host=%q): got %d, want %d", c.method, c.host, c.target, c.forwardedHost, rec.Code, c.want)
		}
		if c.want == http.StatusMovedPermanently && !strings.HasPrefix(rec.Header().Get("Location"), "https://richsteveschool.com.ng/") {
			t.Errorf("Location = %q", rec.Header().Get("Location"))
		}
	}

	// Development configuration: canonical origin set, allowLoopback is explicitly true
	hDev := CanonicalHost("https://richsteveschool.com.ng", true)(ok)
	devCases := []struct {
		method, host, target string
		want                 int
	}{
		// Canonical host passes through
		{"GET", "richsteveschool.com.ng", "/login", http.StatusOK},
		// Development permits loopback hosts
		{"GET", "localhost", "/login", http.StatusOK},
		{"GET", "localhost:8080", "/", http.StatusOK},
		{"GET", "127.0.0.1", "/academics", http.StatusOK},
		{"GET", "127.0.0.1:8080", "/gallery", http.StatusOK},
		{"GET", "[::1]", "/apply", http.StatusOK},
		{"GET", "[::1]:8080", "/about", http.StatusOK},
		// Development STILL redirects non-loopback external hosts if canonicalOrigin is set
		{"GET", "richsteve-school.onrender.com", "/login?x=1", http.StatusMovedPermanently},
		{"GET", "evil.attacker.com", "/", http.StatusMovedPermanently},
	}
	for _, c := range devCases {
		req := httptest.NewRequest(c.method, c.target, nil)
		req.Host = c.host
		rec := httptest.NewRecorder()
		hDev.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("Development %s %s%s: got %d, want %d", c.method, c.host, c.target, rec.Code, c.want)
		}
	}

	// Disabled configuration (empty canonicalOrigin e.g. normal local development):
	req := httptest.NewRequest("GET", "/", nil)
	req.Host = "anything.example"
	rec := httptest.NewRecorder()
	CanonicalHost("")(ok).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("disabled: got %d", rec.Code)
	}
}

func TestRateLimitIsPerClient(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	h := RateLimit(2, time.Hour)(ok)
	send := func(addr string) int {
		req := httptest.NewRequest("POST", "/password/forgot", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for i, want := range []int{200, 200, 429} {
		if got := send("8.8.8.8:1"); got != want {
			t.Errorf("request %d: got %d, want %d", i, got, want)
		}
	}
	if got := send("8.8.4.4:1"); got != 200 {
		t.Errorf("another client: got %d", got)
	}
}

func TestLimiterWindowExpiresAndMemoryIsBounded(t *testing.T) {
	l := &fixedWindowLimiter{max: 1, window: time.Minute, clients: map[string]*windowCount{}}
	now := time.Now()
	first, _ := l.allow("a", now)
	second, wait := l.allow("a", now.Add(10*time.Second))
	if !first || second {
		t.Fatal("limit not applied")
	}
	if wait != 50*time.Second {
		t.Fatalf("the wait reported is %v, want the rest of the window", wait)
	}
	if later, _ := l.allow("a", now.Add(2*time.Minute)); !later {
		t.Fatal("window did not expire")
	}
	for i := 0; i < fixedWindowMaxClients+50; i++ {
		l.allow(strings.Repeat("k", 1)+time.Duration(i).String(), now)
	}
	if len(l.clients) > fixedWindowMaxClients {
		t.Fatalf("table grew to %d", len(l.clients))
	}
}

func TestPanicIsAnsweredAndTheQueryIsNeverLogged(t *testing.T) {
	boom := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic("boom") })
	rec := httptest.NewRecorder()
	RecoverAndLogFailures(boom).ServeHTTP(rec, httptest.NewRequest("GET", "/x?token=secret", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "boom") {
		t.Fatal("panic detail reached the client")
	}
}

func TestRetryAfterIsTheRealRemainingWindow(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	h := RateLimit(1, time.Hour)(ok)
	send := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/register", nil)
		req.RemoteAddr = "8.8.8.8:1"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	send()
	rec := send()
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("got %d", rec.Code)
	}
	seconds, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	if err != nil || seconds < 3500 || seconds > 3601 {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
}

// A client on the public internet cannot choose its bucket with a forged header.
func TestForgedForwardingHeadersDoNotEscapeTheLimit(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	h := RateLimit(2, time.Hour)(ok)
	limited := 0
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest("POST", "/register", nil)
		req.RemoteAddr = "8.8.8.8:1"
		req.Header.Set("X-Forwarded-For", "10.0.0."+strconv.Itoa(i))
		req.Header.Set("CF-Connecting-IP", "1.1.1."+strconv.Itoa(i))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited != 3 {
		t.Fatalf("%d of 5 requests were limited, want 3", limited)
	}
}

// Families behind different proxied addresses do not share a bucket.
func TestClientsBehindTheProxyHaveTheirOwnBuckets(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	h := RateLimit(1, time.Hour)(ok)
	send := func(client string) int {
		req := httptest.NewRequest("POST", "/register", nil)
		req.RemoteAddr = "10.1.2.3:1"
		req.Header.Set("CF-Connecting-IP", client)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if send("41.58.0.1") != 200 || send("41.58.0.2") != 200 {
		t.Fatal("different clients shared a bucket")
	}
	if send("41.58.0.1") != http.StatusTooManyRequests {
		t.Fatal("the same client was not limited")
	}
}

func TestConcurrentRequestsCannotExceedTheLimit(t *testing.T) {
	var passed atomic.Int32
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { passed.Add(1) })
	h := RateLimit(10, time.Hour)(ok)
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("POST", "/register", nil)
			req.RemoteAddr = "8.8.8.8:1"
			h.ServeHTTP(httptest.NewRecorder(), req)
		}()
	}
	wg.Wait()
	if got := passed.Load(); got != 10 {
		t.Fatalf("%d requests passed, want exactly 10", got)
	}
}
