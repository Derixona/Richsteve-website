package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUserIDFromContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if _, ok := UserIDFromContext(req); ok {
		t.Fatalf("expected no user ID on a bare request")
	}

	ctx := context.WithValue(req.Context(), userIDContextKey, "42")
	req = req.WithContext(ctx)
	userID, ok := UserIDFromContext(req)
	if !ok || userID != "42" {
		t.Fatalf("UserIDFromContext() = (%q, %v), want (\"42\", true)", userID, ok)
	}
}

func TestRoleFromContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	ctx := context.WithValue(req.Context(), roleContextKey, "TEACHER")
	req = req.WithContext(ctx)
	role, ok := RoleFromContext(req)
	if !ok || role != "teacher" {
		t.Fatalf("RoleFromContext() = (%q, %v), want (\"teacher\", true)", role, ok)
	}
}

func TestNormalizeRole(t *testing.T) {
	cases := map[string]string{
		"Admin":         "admin",
		" ADMIN_STAFF ": "staff",
		"teacher":       "teacher",
		"":              "",
	}
	for in, want := range cases {
		if got := normalizeRole(in); got != want {
			t.Errorf("normalizeRole(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRequireRoleAllowsMatchingRole(t *testing.T) {
	handlerCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
	})

	mw := RequireRole("admin", "staff")(next)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	ctx := context.WithValue(req.Context(), roleContextKey, "staff")
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if !handlerCalled {
		t.Fatalf("expected handler to be called for an allowed role")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestRequireRoleRejectsMismatchedRole(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("handler should not be called for a disallowed role")
	})

	mw := RequireRole("admin")(next)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	ctx := context.WithValue(req.Context(), roleContextKey, "student")
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden, got %d", rec.Code)
	}
}

func TestRequireRoleRejectsMissingRole(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("handler should not be called without a role in context")
	})

	mw := RequireRole("admin")(next)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d", rec.Code)
	}
}

func TestIsHTMLRequest(t *testing.T) {
	cases := []struct {
		name   string
		method string
		accept string
		xhr    string
		want   bool
	}{
		{
			name:   "browser navigation header",
			method: http.MethodGet,
			accept: "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8",
			want:   true,
		},
		{
			name:   "simple text/html",
			method: http.MethodGet,
			accept: "text/html",
			want:   true,
		},
		{
			name:   "HEAD request with html accept",
			method: http.MethodHead,
			accept: "text/html",
			want:   true,
		},
		{
			name:   "api json accept",
			method: http.MethodGet,
			accept: "application/json",
			want:   false,
		},
		{
			name:   "image request from img tag",
			method: http.MethodGet,
			accept: "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8",
			want:   false,
		},
		{
			name:   "ajax request with XMLHttpRequest header",
			method: http.MethodGet,
			accept: "text/html",
			xhr:    "XMLHttpRequest",
			want:   false,
		},
		{
			name:   "json prioritized ahead of html",
			method: http.MethodGet,
			accept: "application/json, text/html;q=0.9",
			want:   false,
		},
		{
			name:   "html prioritized ahead of json",
			method: http.MethodGet,
			accept: "text/html, application/json;q=0.5",
			want:   true,
		},
		{
			name:   "post method never html redirect",
			method: http.MethodPost,
			accept: "text/html",
			want:   false,
		},
		{
			name:   "put method never html redirect",
			method: http.MethodPut,
			accept: "text/html",
			want:   false,
		},
		{
			name:   "delete method never html redirect",
			method: http.MethodDelete,
			accept: "text/html",
			want:   false,
		},
		{
			name:   "empty accept header",
			method: http.MethodGet,
			accept: "",
			want:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/test", nil)
			if tc.accept != "" {
				req.Header.Set("Accept", tc.accept)
			}
			if tc.xhr != "" {
				req.Header.Set("X-Requested-With", tc.xhr)
			}
			if got := isHTMLRequest(req); got != tc.want {
				t.Errorf("isHTMLRequest() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSanitizeReturnPath(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"/student/dashboard", "/student/dashboard"},
		{"/student/payment", "/student/payment"},
		{"/student/payment?session=2026", "/student/payment?session=2026"},
		{"/admin/payments", "/admin/payments"},
		{"/admin-staff/dashboard", "/admin-staff/dashboard"},
		{"/teacher/dashboard", "/teacher/dashboard"},
		{"/parent/dashboard", "/parent/dashboard"},
		// Open redirect attacks
		{"https://evil.com", ""},
		{"http://evil.com", ""},
		{"//evil.com/student/dashboard", ""},
		{"/\\evil.com", ""},
		{"\\evil.com", ""},
		{"javascript:alert(1)", ""},
		// CRLF injection attacks
		{"/student/dashboard\r\nLocation: evil.com", ""},
		{"/student/dashboard\nSet-Cookie: evil=1", ""},
		// Loopback paths
		{"/login", ""},
		{"/logout", ""},
		{"/", ""},
		{"", ""},
		{"   ", ""},
	}

	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			got := sanitizeReturnPath(tc.input)
			if got != tc.want {
				t.Errorf("sanitizeReturnPath(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestAuthMiddleWareSignedOutHTMLRedirectsToLogin(t *testing.T) {
	portals := []string{
		"/admin/dashboard",
		"/admin-staff/dashboard",
		"/teacher/dashboard",
		"/student/dashboard",
		"/parent/dashboard",
		"/student/payment",
		"/admin/payments",
	}

	mw := AuthMiddleWare(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("protected handler should not be reached by a signed-out user")
	}))

	for _, target := range portals {
		t.Run(target, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, target, nil)
			req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

			rec := httptest.NewRecorder()
			mw.ServeHTTP(rec, req)

			if rec.Code != http.StatusSeeOther {
				t.Fatalf("expected 303 See Other, got %d", rec.Code)
			}

			loc := rec.Header().Get("Location")
			if !strings.HasPrefix(loc, "/login?return_to=") {
				t.Fatalf("expected redirect to /login with return_to, got %q", loc)
			}

			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("expected Cache-Control: no-store, got %q", rec.Header().Get("Cache-Control"))
			}

			// Ensure response body is not raw JSON error
			if strings.Contains(rec.Body.String(), `{"error":"Unauthorized"}`) {
				t.Errorf("expected redirect without raw JSON error body, got %q", rec.Body.String())
			}
		})
	}
}

func TestAuthMiddleWareSignedOutAPIKeepsJSON401(t *testing.T) {
	mw := AuthMiddleWare(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("protected handler should not be reached by a signed-out user")
	}))

	// GET with Accept: application/json
	req := httptest.NewRequest(http.MethodGet, "/student/dashboard", nil)
	req.Header.Set("Accept", "application/json")
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for API GET, got %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Errorf("expected application/json content-type, got %q", rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), `{"error":"Unauthorized"}`) {
		t.Errorf("expected {\"error\":\"Unauthorized\"}, got %q", rec.Body.String())
	}

	// POST request with Accept: text/html must STILL return 401 JSON
	postReq := httptest.NewRequest(http.MethodPost, "/student/dashboard", nil)
	postReq.Header.Set("Accept", "text/html")
	postRec := httptest.NewRecorder()
	mw.ServeHTTP(postRec, postReq)

	if postRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for POST, got %d", postRec.Code)
	}
	if !strings.Contains(postRec.Header().Get("Content-Type"), "application/json") {
		t.Errorf("expected application/json content-type for POST, got %q", postRec.Header().Get("Content-Type"))
	}
}

func TestAuthMiddleWareInvalidCookieClearsCookieAndRedirects(t *testing.T) {
	mw := AuthMiddleWare(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("protected handler should not be reached with invalid token")
	}))

	req := httptest.NewRequest(http.MethodGet, "/student/dashboard", nil)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.AddCookie(&http.Cookie{Name: "auth_token", Value: "invalid-expired-jwt-token"})

	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 See Other, got %d", rec.Code)
	}

	// Check that the auth_token cookie was expired (cleared)
	cookies := rec.Result().Cookies()
	var authCookieCleared bool
	for _, c := range cookies {
		if c.Name == "auth_token" && c.MaxAge < 0 {
			authCookieCleared = true
			break
		}
	}
	if !authCookieCleared {
		t.Errorf("expected expired auth_token cookie in Set-Cookie header")
	}
}

func TestRequireRoleHTMLRedirectsWhenUnauthenticated(t *testing.T) {
	mw := RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("handler should not be reached")
	}))

	req := httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil)
	req.Header.Set("Accept", "text/html")

	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 See Other, got %d", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Location"), "/login?return_to=") {
		t.Fatalf("expected redirect to /login, got %q", rec.Header().Get("Location"))
	}
}

func TestRequireRoleKeeps403ForAuthenticatedMismatchedRole(t *testing.T) {
	mw := RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("handler should not be reached for mismatched role")
	}))

	req := httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil)
	req.Header.Set("Accept", "text/html")
	ctx := context.WithValue(req.Context(), roleContextKey, "student")
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	// Even for HTML, an authenticated user accessing forbidden role gets 403 Forbidden, not login redirect
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for mismatched role, got %d", rec.Code)
	}
}

func TestRequireAdminOrAdminStaff(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	cases := []struct {
		name       string
		userID     string
		role       string
		wantStatus int
	}{
		{"main admin", "admin", "admin", http.StatusOK},
		{"admin-staff office account", "admin_staff", "staff", http.StatusOK},
		{"admin_staff role spelling", "admin_staff", "admin_staff", http.StatusOK},
		{"admin-staff employee (teachers-table row)", "42", "staff", http.StatusOK},
		{"teacher", "7", "teacher", http.StatusForbidden},
		{"student", "9", "student", http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := WithIdentity(httptest.NewRequest(http.MethodGet, "/", nil), c.userID, c.role)
			rec := httptest.NewRecorder()
			RequireAdminOrAdminStaff(next).ServeHTTP(rec, req)
			if rec.Code != c.wantStatus {
				t.Errorf("got %d, want %d", rec.Code, c.wantStatus)
			}
			if got := IsAdminOrAdminStaff(req); (c.wantStatus == http.StatusOK) != got {
				t.Errorf("IsAdminOrAdminStaff = %v, want %v", got, c.wantStatus == http.StatusOK)
			}
		})
	}
	// No identity at all is an unauthenticated request, not a bare 403.
	rec := httptest.NewRecorder()
	RequireAdminOrAdminStaff(next).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: got %d, want 401", rec.Code)
	}
}

func TestRequireAdminStaff(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	cases := []struct {
		name       string
		userID     string
		role       string
		wantStatus int
	}{
		{"admin-staff office account", "admin_staff", "staff", http.StatusOK},
		{"main admin uses the /admin pages", "admin", "admin", http.StatusForbidden},
		{"admin-staff employee (teachers-table row)", "42", "staff", http.StatusOK},
		{"teacher", "7", "teacher", http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := WithIdentity(httptest.NewRequest(http.MethodGet, "/", nil), c.userID, c.role)
			rec := httptest.NewRecorder()
			RequireAdminStaff(next).ServeHTTP(rec, req)
			if rec.Code != c.wantStatus {
				t.Errorf("got %d, want %d", rec.Code, c.wantStatus)
			}
		})
	}
}
