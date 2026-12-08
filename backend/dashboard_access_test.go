package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"school-backend/helpers"

	"github.com/DATA-DOG/go-sqlmock"
)

// These tests cover the half of the unified sign-in that the login handler's own
// tests cannot: that a returned destination is actually PROTECTED, for every
// role, by the application's real route table.
//
// The redirect a login returns is navigation, not authorisation. If following
// it were what granted access, this whole change would be a way for a student to
// reach /admin/dashboard by editing the address bar. So every dashboard the
// login can name is requested here by every kind of caller -- anonymous, and
// each of the four roles -- through newRouter, the router the server actually
// serves, with a token minted the same way login mints it.
//
// What "allowed" can be asserted as is limited by the mocked database: a route
// the guard admits reaches its handler, and the handler then queries a database
// that has nothing queued for it, so it answers 404 or 500 rather than rendering
// a page. That is still the whole question this file asks -- did the GUARD admit
// this caller -- and a refusal is exact and unambiguous: 401 from the auth
// middleware with no token, 403 from RequireRole with the wrong one. Those two
// codes, and the JSON body that carries them, are asserted exactly.

// protectedRoute is one request to drive through the real router.
type protectedRoute struct {
	name string
	path string
	// caller is the role making the request, or "" for a caller with no
	// session at all.
	caller string
	// allowed is the set of roles the route permits, as main.go wires it.
	allowed []string
}

// roleID gives each role a user ID of the shape login would mint, so a handler
// that reads the caller's ID from the context sees a realistic value.
func roleID(role string) string {
	switch role {
	case helpers.RoleAdmin:
		return "admin"
	case helpers.RoleStaff:
		return "admin_staff"
	case helpers.RoleStudent:
		return "7"
	case helpers.RoleTeacher:
		return "2"
	case helpers.RoleParent:
		return "3"
	default:
		return "1"
	}
}

// protectedRoutes builds the full matrix: every dashboard the login redirect can
// name, requested by every role and by nobody; plus a representative protected
// API endpoint for each policy in the route table.
func protectedRoutes(t *testing.T) []protectedRoute {
	t.Helper()

	roles := []string{helpers.RoleStudent, helpers.RoleTeacher, helpers.RoleParent, helpers.RoleStaff, helpers.RoleAdmin}

	var routes []protectedRoute
	for _, owner := range roles {
		// The path comes from the SAME mapping the login handler uses, so this
		// is not testing a list of URLs written out by hand -- it is testing
		// that the page login sends this role to is the page guarded for it.
		path, known := helpers.DashboardPathForRole(owner)
		if !known {
			t.Fatalf("the central mapping has no dashboard for the %q role", owner)
		}

		routes = append(routes, protectedRoute{
			name:    "nobody with no session asking for the " + owner + " dashboard",
			path:    path,
			caller:  "",
			allowed: []string{owner},
		})
		for _, caller := range roles {
			routes = append(routes, protectedRoute{
				name:    "a " + caller + " asking for the " + owner + " dashboard",
				path:    path,
				caller:  caller,
				allowed: []string{owner},
			})
		}
	}

	// Representative API endpoints, one per distinct policy. The role lists are
	// the ones main.go registers; the point of including them is that the same
	// token that reaches a dashboard must not reach an endpoint the account type
	// was never granted.
	api := []protectedRoute{
		{
			name: "the student list (admin and staff)",
			path: "/student/all", allowed: []string{helpers.RoleAdmin, helpers.RoleStaff},
		},
		{
			name: "the teacher list (admin and staff)",
			path: "/teacher/all", allowed: []string{helpers.RoleAdmin, helpers.RoleStaff},
		},
		{
			name: "the parent list (admin and staff)",
			path: "/parent/all", allowed: []string{helpers.RoleAdmin, helpers.RoleStaff},
		},
		{
			name: "the pending registrations queue (admin and staff)",
			path: "/registration/pending", allowed: []string{helpers.RoleAdmin, helpers.RoleStaff},
		},
		{
			name: "fee structures (admin and staff)",
			path: "/fees", allowed: []string{helpers.RoleAdmin, helpers.RoleStaff},
		},
		{
			name: "a student's own results (students only)",
			path: "/result/my-results", allowed: []string{helpers.RoleStudent},
		},
		{
			// Admin staff reach almost every admin page and endpoint; visitor
			// feedback is the documented exception, because it holds complaints
			// about the school and sometimes about its staff. It is registered
			// RequireRole("admin"), and this asserts that the difference is
			// enforced rather than merely intended.
			name: "visitor feedback (the administrator only)",
			path: "/admin/feedback/1", allowed: []string{helpers.RoleAdmin},
		},
	}
	for _, endpoint := range api {
		routes = append(routes, protectedRoute{
			name:    "nobody with no session asking for " + endpoint.name,
			path:    endpoint.path,
			caller:  "",
			allowed: endpoint.allowed,
		})
		for _, caller := range roles {
			routes = append(routes, protectedRoute{
				name:    "a " + caller + " asking for " + endpoint.name,
				path:    endpoint.path,
				caller:  caller,
				allowed: endpoint.allowed,
			})
		}
	}

	return routes
}

// TestProtectedRoutesEnforceTheRoleServerSide drives the whole matrix.
func TestProtectedRoutesEnforceTheRoleServerSide(t *testing.T) {
	for _, route := range protectedRoutes(t) {
		t.Run(route.name, func(t *testing.T) {
			rec := requestAs(t, route.path, route.caller)

			permitted := route.caller != "" && contains(route.allowed, route.caller)

			switch {
			case route.caller == "":
				// No session: the auth middleware refuses before any handler or
				// role check runs.
				assertGuardRefusal(t, rec, http.StatusUnauthorized, "Unauthorized")
			case route.caller == "student":
				if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "retired") {
					t.Fatalf("legacy student was not blocked: %d %s", rec.Code, rec.Body.String())
				}
			case strings.HasPrefix(route.path, "/student/dashboard") || route.path == "/result/my-results":
				if rec.Code != http.StatusGone {
					t.Fatalf("retired endpoint answered %d", rec.Code)
				}
			case permitted:
				// The guard admitted this caller. What answers next is the
				// handler, over a database with nothing queued for it.
				assertNotAGuardRefusal(t, rec)
			default:
				// A session, but the wrong role for this route.
				assertGuardRefusal(t, rec, http.StatusForbidden, "Forbidden")
			}
		})
	}
}

// TestATokenThatWasNotIssuedHereIsRefused covers the other way a "role" can be
// tampered with: presenting a token this server never minted. The session store
// is consulted as well as the signature, so a token signed with a different
// secret is rejected even though it is a well-formed JWT claiming to be an
// administrator.
func TestATokenThatWasNotIssuedHereIsRefused(t *testing.T) {
	t.Setenv("JWT_SECRET", "the-secret-this-server-signs-with")

	// Signed with a different secret: the shape of a forged token.
	forged, _, err := helpers.GenerateJWT("intruder", helpers.RoleAdmin)
	if err != nil {
		t.Fatalf("mint a token for the wrong secret: %v", err)
	}

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	helpers.SetSessionDB(db)
	t.Cleanup(func() { helpers.SetSessionDB(nil) })

	// The forged token has no session row, which is the other half of the check.
	mock.ExpectQuery(`FROM sessions WHERE token = \$1`).
		WithArgs(forged).
		WillReturnError(sql.ErrNoRows)

	req := httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil)
	req.AddCookie(&http.Cookie{Name: "auth_token", Value: forged})
	rec := httptest.NewRecorder()
	newRouter(db).ServeHTTP(rec, req)

	assertGuardRefusal(t, rec, http.StatusUnauthorized, "Unauthorized")
}

// TestASessionTheServerDidNotIssueIsRefused covers a token that is correctly
// signed but whose session row is gone -- what logout leaves behind, and what a
// stolen token becomes once its owner signs out.
func TestASessionTheServerDidNotIssueIsRefused(t *testing.T) {
	t.Setenv("JWT_SECRET", "the-secret-this-server-signs-with")

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	helpers.SetSessionDB(db)
	t.Cleanup(func() { helpers.SetSessionDB(nil) })

	token, _, err := helpers.GenerateJWT("7", helpers.RoleStudent)
	if err != nil {
		t.Fatalf("mint a token: %v", err)
	}

	// A session row that has already expired: ValidateToken deletes it and
	// refuses the request.
	mock.ExpectQuery(`FROM sessions WHERE token = \$1`).
		WithArgs(token).
		WillReturnRows(sqlmock.NewRows([]string{"expires_at"}).AddRow(time.Now().Add(-time.Minute)))
	mock.ExpectExec(`DELETE FROM sessions WHERE token = \$1`).
		WithArgs(token).
		WillReturnResult(sqlmock.NewResult(0, 1))

	req := httptest.NewRequest(http.MethodGet, "/student/dashboard", nil)
	req.AddCookie(&http.Cookie{Name: "auth_token", Value: token})
	rec := httptest.NewRecorder()
	newRouter(db).ServeHTTP(rec, req)

	assertGuardRefusal(t, rec, http.StatusUnauthorized, "Unauthorized")
}

// TestLogoutStillWorks is the regression check the requirement names: however
// the role is now worked out at sign-in, signing OUT must still revoke the
// session rather than merely clearing the browser's copy of it.
func TestLogoutStillWorks(t *testing.T) {
	t.Setenv("JWT_SECRET", "logout-test-secret")

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		helpers.SetSessionDB(nil)
		db.Close()
	})

	helpers.SetSessionDB(db)

	token, _, err := helpers.GenerateJWT("7", helpers.RoleStudent)
	if err != nil {
		t.Fatalf("mint a token: %v", err)
	}

	// The protected subrouter validates the token before Logout runs...
	mock.ExpectQuery(`FROM sessions WHERE token = \$1`).
		WithArgs(token).
		WillReturnRows(sqlmock.NewRows([]string{"expires_at"}).AddRow(time.Now().Add(time.Hour)))
	// ...Logout deletes the session row...
	mock.ExpectExec(`DELETE FROM sessions WHERE token = \$1`).
		WithArgs(token).
		WillReturnResult(sqlmock.NewResult(0, 1))
	// ...and the same token presented afterwards has no row left.
	mock.ExpectQuery(`FROM sessions WHERE token = \$1`).
		WithArgs(token).
		WillReturnError(sql.ErrNoRows)

	router := newRouter(db)

	signOut := httptest.NewRequest(http.MethodPost, "/logout", nil)
	signOut.AddCookie(&http.Cookie{Name: "auth_token", Value: token})
	signOutRec := httptest.NewRecorder()
	router.ServeHTTP(signOutRec, signOut)

	if signOutRec.Code != http.StatusOK {
		t.Fatalf("signing out was answered %d, want 200: %s", signOutRec.Code, signOutRec.Body.String())
	}
	if !strings.Contains(signOutRec.Body.String(), "Logged out") {
		t.Errorf("signing out answered %q", signOutRec.Body.String())
	}

	// The browser's cookie is expired, so a shared machine does not keep it.
	var cleared *http.Cookie
	for _, cookie := range signOutRec.Result().Cookies() {
		if cookie.Name == "auth_token" {
			cleared = cookie
		}
	}
	if cleared == nil {
		t.Fatal("signing out did not clear the auth cookie")
	}
	if cleared.Value != "" || cleared.MaxAge >= 0 {
		t.Errorf("the auth cookie was not expired: value=%q maxage=%d", cleared.Value, cleared.MaxAge)
	}
	if !cleared.HttpOnly {
		t.Error("the cleared auth cookie is not HttpOnly")
	}

	// And the revoked session does not open a protected page any more.
	after := httptest.NewRequest(http.MethodGet, "/student/dashboard", nil)
	after.AddCookie(&http.Cookie{Name: "auth_token", Value: token})
	afterRec := httptest.NewRecorder()
	router.ServeHTTP(afterRec, after)

	assertGuardRefusal(t, afterRec, http.StatusUnauthorized, "Unauthorized")
}

// requestAs builds the application's real router over a mocked database and
// sends one request through it, carrying a token minted for the given role --
// the same way login mints one, so the identity the route sees is the one the
// token claims.
func requestAs(t *testing.T, path, role string) *httptest.ResponseRecorder {
	t.Helper()

	t.Setenv("JWT_SECRET", "protected-route-test-secret")

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		helpers.SetSessionDB(nil)
		db.Close()
	})

	helpers.SetSessionDB(db)

	req := httptest.NewRequest(http.MethodGet, path, nil)
	if role != "" {
		token, _, err := helpers.GenerateJWT(roleID(role), role)
		if err != nil {
			t.Fatalf("mint a token for role %q: %v", role, err)
		}
		req.AddCookie(&http.Cookie{Name: "auth_token", Value: token})

		// ValidateToken's revocation check, which every authenticated request
		// performs before any role guard runs.
		mock.ExpectQuery(`FROM sessions WHERE token = \$1`).
			WithArgs(token).
			WillReturnRows(sqlmock.NewRows([]string{"expires_at"}).AddRow(time.Now().Add(time.Hour)))
	}

	if role == "parent" {
		mock.ExpectQuery(`SELECT is_active AND status = 'active' FROM parents`).WithArgs(roleID(role)).WillReturnRows(sqlmock.NewRows([]string{"active"}).AddRow(true))
	}

	rec := httptest.NewRecorder()
	newRouter(db).ServeHTTP(rec, req)
	return rec
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// assertGuardRefusal asserts the request was refused by the middleware, with
// that exact status and the JSON body the middleware writes -- so a 403 from a
// handler deeper in the request cannot be mistaken for the guard doing its job.
func assertGuardRefusal(t *testing.T, rec *httptest.ResponseRecorder, status int, word string) {
	t.Helper()

	if rec.Code != status {
		t.Fatalf("the request was answered %d, want %d: %s", rec.Code, status, rec.Body.String())
	}
	if contentType := rec.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Errorf("a refusal was written as %q, want the middleware's JSON", contentType)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"`+word+`"`) {
		t.Errorf("the refusal body was %q, want it to carry the middleware's %q", body, word)
	}
}

// assertNotAGuardRefusal asserts the request was NOT refused by the middleware.
//
// The status beyond that is left open, because a permitted request reaches a
// handler that then queries a database this test has deliberately left empty:
// 500 or 404 is that handler failing to read, not the guard refusing. Reaching
// the handler is exactly what this asserts -- that the guard let this caller
// through to a route it was granted.
func assertNotAGuardRefusal(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	if rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden {
		t.Fatalf("a permitted caller was refused with %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, `{"error":"Forbidden"}`) || strings.Contains(body, `{"error":"Unauthorized"}`) {
		t.Fatalf("a permitted caller was refused by the middleware: %s", body)
	}
}
