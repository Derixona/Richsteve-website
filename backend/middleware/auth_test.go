package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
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
