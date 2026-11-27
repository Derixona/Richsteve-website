package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// These drive the REAL route table: guards are only proven by a request through it.
// A nil database is enough, because each is answered before any handler queries.

func TestAnonymousRequestsCannotReachProtectedNewRoutes(t *testing.T) {
	router := newRouter(nil)
	cases := []struct{ method, path string }{
		{"GET", "/registration/9/document"},
		{"HEAD", "/registration/9/document"},
		{"GET", "/registration/undelivered"},
		{"POST", "/registration/9/resend-credentials"},
		{"POST", "/api/royalty/publish"},
		{"POST", "/api/royalty/photo"},
		{"POST", "/api/gallery"},
		{"DELETE", "/api/gallery/3"},
		{"GET", "/admin/royalty"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s anonymously: got %d, want 401", c.method, c.path, rec.Code)
		}
	}
}

// Gallery management has been removed from administrator control; direct URLs return 404.
func TestAdminGalleryIsRemovedAndInaccessible(t *testing.T) {
	router := newRouter(nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/gallery", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /admin/gallery got %d, want 404 Not Found", rec.Code)
	}
}

// Documents must not be reachable through the static mounts, whichever way asked.
func TestDocumentsAreNotServedAsStaticFiles(t *testing.T) {
	router := newRouter(nil)
	for _, path := range []string{"/static/uploads/documents/x.pdf", "/static/uploads/royalty/x.png", "/static/uploads/gallery/x.png"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d", path, rec.Code)
		}
	}
}

func TestOversizeLoginIsRefusedWith413(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/login", strings.NewReader(strings.Repeat("x", 5<<20)))
	newRouter(nil).ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("got %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("the refusal skipped the security headers")
	}
}

func TestCrossSiteWritesAreRefusedOnNewAnonymousRoutes(t *testing.T) {
	for _, path := range []string{"/password/forgot", "/password/reset"} {
		req := httptest.NewRequest("POST", path, strings.NewReader(`{}`))
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		rec := httptest.NewRecorder()
		newRouter(nil).ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s cross-site: got %d", path, rec.Code)
		}
	}
}

// RSA-018: uptime monitors commonly probe with HEAD.
func TestHeadIsAcceptedOnPublicPagesAndHealth(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(false))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.MatchExpectationsInOrder(false)
	t.Chdir("..")
	router := newRouter(db)
	for _, path := range []string{"/health", "/healthz", "/about", "/forgot-password", "/reset-password", "/academics"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("HEAD", path, nil))
		if rec.Code == http.StatusMethodNotAllowed || rec.Code == http.StatusNotFound {
			t.Errorf("HEAD %s: got %d", path, rec.Code)
		}
	}
}

func TestServerHasFullRequestTimeouts(t *testing.T) {
	s := newHTTPServer(":0", http.NewServeMux())
	if s.ReadTimeout <= 0 || s.WriteTimeout <= s.ReadTimeout || s.ReadHeaderTimeout <= 0 || s.IdleTimeout <= 0 {
		t.Fatalf("timeouts: read=%v write=%v header=%v idle=%v", s.ReadTimeout, s.WriteTimeout, s.ReadHeaderTimeout, s.IdleTimeout)
	}
}

func TestMigrateRequiresConfirmationOutsideALocalEnvironment(t *testing.T) {
	if migrationAuthorized(false, false) == nil {
		t.Error("a deployed environment could migrate without confirmation")
	}
	if migrationAuthorized(false, true) != nil || migrationAuthorized(true, false) != nil {
		t.Error("an authorized migration was refused")
	}
}
