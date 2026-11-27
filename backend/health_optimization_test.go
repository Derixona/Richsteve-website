package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"school-backend/handlers"
	"school-backend/middleware"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

var errTestDBOutage = errors.New("dial tcp 10.0.0.1:5432: connect: connection refused (host=neon-pg-pooler.internal user=app_user password=super_secret)")

// TestPhase1Requirement1And2_HealthzReturns200AndValidJSON verifies that:
// 1. GET /healthz returns HTTP 200.
// 2. Response JSON is valid: {"status":"ok"}.
func TestPhase1Requirement1And2_HealthzReturns200AndValidJSON(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	router := newRouter(db)

	for _, path := range []string{"/healthz", "/health"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want %d", path, rec.Code, http.StatusOK)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Errorf("%s Content-Type = %q, want application/json", path, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("%s Cache-Control = %q, want no-store", path, cc)
		}

		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s response is not valid JSON: %v (raw: %s)", path, err, rec.Body.String())
		}
		if body["status"] != "ok" {
			t.Errorf("%s status field = %q, want ok", path, body["status"])
		}
		if len(body) != 1 {
			t.Errorf("%s response body has %d fields, want exactly 1: %v", path, len(body), body)
		}
	}
}

// TestPhase1Requirement3_HealthzAndHealthArePermanentlyDatabaseFree verifies that:
// 3. /healthz and /health perform zero database operations under ALL circumstances.
// Any query parameters (e.g. ?check=db) or headers (e.g. X-Diagnostic-Check: db) are permanently ignored.
func TestPhase1Requirement3_HealthzAndHealthArePermanentlyDatabaseFree(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	// Zero expectations: any database query or ping will fail the test immediately.

	router := newRouter(db)

	probeRequests := []*http.Request{
		httptest.NewRequest(http.MethodGet, "/healthz", nil),
		httptest.NewRequest(http.MethodHead, "/healthz", nil),
		httptest.NewRequest(http.MethodGet, "/healthz?check=db", nil),
		httptest.NewRequest(http.MethodGet, "/health", nil),
		httptest.NewRequest(http.MethodHead, "/health", nil),
		httptest.NewRequest(http.MethodGet, "/health?check=db", nil),
	}
	// Add header probe
	reqWithHeader := httptest.NewRequest(http.MethodGet, "/health", nil)
	reqWithHeader.Header.Set("X-Diagnostic-Check", "db")
	probeRequests = append(probeRequests, reqWithHeader)

	for _, req := range probeRequests {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s status = %d, want %d", req.Method, req.URL.RequestURI(), rec.Code, http.StatusOK)
		}
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("database operation was unexpectedly executed during liveness probe: %v", err)
	}

	// Verify both endpoints function with a nil db handle
	routerNil := newRouter(nil)
	for _, path := range []string{"/healthz", "/health"} {
		recNil := httptest.NewRecorder()
		routerNil.ServeHTTP(recNil, httptest.NewRequest(http.MethodGet, path, nil))
		if recNil.Code != http.StatusOK {
			t.Fatalf("GET %s with nil DB status = %d, want %d", path, recNil.Code, http.StatusOK)
		}
	}
}

// TestPhase1Requirement4_HealthzRemainsAvailableDuringDatabaseOutage verifies that:
// 4. /healthz and /health remain available during database outages, provided the HTTP server is already running.
func TestPhase1Requirement4_HealthzRemainsAvailableDuringDatabaseOutage(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	mock.ExpectPing().WillReturnError(errTestDBOutage)
	db.Close() // closed connection

	router := newRouter(db)

	for _, path := range []string{"/healthz", "/health"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s during database outage status = %d, want %d", path, rec.Code, http.StatusOK)
		}
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["status"] != "ok" {
			t.Fatalf("GET %s during database outage returned invalid body: %v (raw: %s)", path, err, rec.Body.String())
		}
	}
}

// TestPhase1Requirement5_DatabaseDiagnosticsProtectedAndWork verifies that:
// 5. Existing database diagnostics work for authenticated administrators and are protected against unauthenticated callers.
func TestPhase1Requirement5_DatabaseDiagnosticsProtectedAndWork(t *testing.T) {
	t.Run("admin_health_when_database_is_healthy", func(t *testing.T) {
		db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()
		mock.ExpectPing() // for /api/admin/health
		mock.ExpectPing() // for /readyz

		// Test /api/admin/health with admin identity
		handlerAdminHealth := middleware.RequireRole("admin")(http.HandlerFunc(handlers.AdminHealth(db)))
		reqHealth := httptest.NewRequest(http.MethodGet, "/api/admin/health", nil)
		reqHealth = middleware.WithIdentity(reqHealth, "admin-1", "admin")
		recHealth := httptest.NewRecorder()
		handlerAdminHealth.ServeHTTP(recHealth, reqHealth)

		if recHealth.Code != http.StatusOK {
			t.Fatalf("GET /api/admin/health status = %d, want %d", recHealth.Code, http.StatusOK)
		}
		var bodyHealth map[string]interface{}
		_ = json.Unmarshal(recHealth.Body.Bytes(), &bodyHealth)
		if bodyHealth["status"] != "ok" || bodyHealth["database"] != "connected" {
			t.Errorf("unexpected body on /api/admin/health: %v", bodyHealth)
		}
		if _, ok := bodyHealth["pool"]; !ok {
			t.Errorf("expected pool stats on /api/admin/health")
		}

		// Test /readyz with admin identity
		handlerReadyz := middleware.RequireRole("admin")(http.HandlerFunc(handlers.Health(db)))
		reqReadyz := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		reqReadyz = middleware.WithIdentity(reqReadyz, "admin-1", "admin")
		recReadyz := httptest.NewRecorder()
		handlerReadyz.ServeHTTP(recReadyz, reqReadyz)

		if recReadyz.Code != http.StatusOK {
			t.Fatalf("GET /readyz status = %d, want %d", recReadyz.Code, http.StatusOK)
		}
		var bodyReadyz map[string]string
		_ = json.Unmarshal(recReadyz.Body.Bytes(), &bodyReadyz)
		if bodyReadyz["status"] != "ok" {
			t.Errorf("GET /readyz status = %q, want ok", bodyReadyz["status"])
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("expectations not met: %v", err)
		}
	})

	t.Run("admin_health_when_database_is_down", func(t *testing.T) {
		db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer db.Close()
		mock.ExpectPing().WillReturnError(errTestDBOutage) // for /api/admin/health
		mock.ExpectPing().WillReturnError(errTestDBOutage) // for /readyz

		// Test /api/admin/health
		handlerAdminHealth := middleware.RequireRole("admin")(http.HandlerFunc(handlers.AdminHealth(db)))
		reqHealth := httptest.NewRequest(http.MethodGet, "/api/admin/health", nil)
		reqHealth = middleware.WithIdentity(reqHealth, "admin-1", "admin")
		recHealth := httptest.NewRecorder()
		handlerAdminHealth.ServeHTTP(recHealth, reqHealth)

		if recHealth.Code != http.StatusServiceUnavailable {
			t.Fatalf("GET /api/admin/health status = %d, want %d", recHealth.Code, http.StatusServiceUnavailable)
		}
		var bodyHealth map[string]interface{}
		_ = json.Unmarshal(recHealth.Body.Bytes(), &bodyHealth)
		if bodyHealth["status"] != "degraded" || bodyHealth["database"] != "unreachable" {
			t.Errorf("unexpected body on degraded /api/admin/health: %v", bodyHealth)
		}

		// Test /readyz
		handlerReadyz := middleware.RequireRole("admin")(http.HandlerFunc(handlers.Health(db)))
		reqReadyz := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		reqReadyz = middleware.WithIdentity(reqReadyz, "admin-1", "admin")
		recReadyz := httptest.NewRecorder()
		handlerReadyz.ServeHTTP(recReadyz, reqReadyz)

		if recReadyz.Code != http.StatusServiceUnavailable {
			t.Fatalf("GET /readyz status = %d, want %d", recReadyz.Code, http.StatusServiceUnavailable)
		}
		var bodyReadyz map[string]string
		_ = json.Unmarshal(recReadyz.Body.Bytes(), &bodyReadyz)
		if bodyReadyz["status"] != "degraded" {
			t.Errorf("GET /readyz status = %q, want degraded", bodyReadyz["status"])
		}
	})
}

// TestPhase1Requirement6_NoUnauthenticatedEndpointCanPingDatabase verifies that:
// 6. No unauthenticated HTTP endpoint can trigger database health-check pings,
// and unauthorized users cannot access sensitive diagnostic information.
func TestPhase1Requirement6_NoUnauthenticatedEndpointCanPingDatabase(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	// Zero expectations: unauthenticated callers must be rejected or answered without any DB ping!

	router := newRouter(db)

	t.Run("unauthenticated_requests_to_diagnostic_endpoints_rejected", func(t *testing.T) {
		for _, endpoint := range []string{"/readyz", "/api/admin/health"} {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, endpoint, nil))

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("unauthenticated GET %s status = %d, want %d", endpoint, rec.Code, http.StatusUnauthorized)
			}
		}
		// Confirm zero pings or queries were triggered
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unauthenticated request triggered database operation: %v", err)
		}
	})

	t.Run("unauthorized_roles_rejected_from_diagnostic_endpoints", func(t *testing.T) {
		handlersToTest := []struct {
			name    string
			handler http.Handler
			path    string
		}{
			{"readyz", middleware.RequireRole("admin")(http.HandlerFunc(handlers.Health(db))), "/readyz"},
			{"admin_health", middleware.RequireRole("admin")(http.HandlerFunc(handlers.AdminHealth(db))), "/api/admin/health"},
		}

		for _, h := range handlersToTest {
			for _, role := range []string{"student", "parent", "teacher", "staff"} {
				req := httptest.NewRequest(http.MethodGet, h.path, nil)
				req = middleware.WithIdentity(req, "user-99", role)
				rec := httptest.NewRecorder()
				h.handler.ServeHTTP(rec, req)

				if rec.Code != http.StatusForbidden {
					t.Errorf("role %q GET %s status = %d, want %d", role, h.path, rec.Code, http.StatusForbidden)
				}
			}
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unauthorized role triggered database operation: %v", err)
		}
	})

	t.Run("driver_errors_redacted_when_db_down", func(t *testing.T) {
		dbDown, mockDown, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		defer dbDown.Close()
		mockDown.ExpectPing().WillReturnError(errTestDBOutage)

		handler := middleware.RequireRole("admin")(http.HandlerFunc(handlers.Health(dbDown)))
		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		req = middleware.WithIdentity(req, "admin-1", "admin")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		body := rec.Body.String()
		for _, secret := range []string{
			"super_secret",
			"password",
			"10.0.0.1",
			"neon-pg-pooler",
			"app_user",
			"connection refused",
		} {
			if strings.Contains(strings.ToLower(body), strings.ToLower(secret)) {
				t.Errorf("GET /readyz leaked sensitive information %q: %s", secret, body)
			}
		}
	})
}

// TestPhase1Requirement7_ExistingAPIRoutesRemainUnaffected verifies that:
// 7. Existing API routes remain unaffected.
func TestPhase1Requirement7_ExistingAPIRoutesRemainUnaffected(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	router := newRouter(db)

	cases := []struct {
		method string
		path   string
		// disallowedStatus indicates status codes that would signify route collision/removal
		disallowedStatus []int
	}{
		{"GET", "/healthz", []int{http.StatusNotFound, http.StatusMethodNotAllowed}},
		{"HEAD", "/healthz", []int{http.StatusNotFound, http.StatusMethodNotAllowed}},
		{"GET", "/health", []int{http.StatusNotFound, http.StatusMethodNotAllowed}},
		{"HEAD", "/health", []int{http.StatusNotFound, http.StatusMethodNotAllowed}},
		{"GET", "/register", []int{http.StatusNotFound, http.StatusMethodNotAllowed}},
		{"GET", "/feedback", []int{http.StatusNotFound, http.StatusMethodNotAllowed}},
		{"POST", "/login", []int{http.StatusNotFound}},
		{"GET", "/static/css/styles.css", []int{http.StatusNotFound, http.StatusMethodNotAllowed}},
	}

	for _, c := range cases {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		for _, badCode := range c.disallowedStatus {
			if rec.Code == badCode {
				t.Errorf("%s %s answered with unexpected status %d", c.method, c.path, rec.Code)
			}
		}
	}
}
