package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// errPingFailed stands in for a driver error. Its text deliberately contains
// the kind of detail a real driver error carries (a host, a word like
// "password"), so TestHealthLeaksNoDetail is testing something.
var errPingFailed = errors.New(`dial tcp 10.0.0.5:5432: connect: connection refused (host=db.internal user=richsteve password=...)`)

// decodeHealthBody reads the health response into a map, failing the test if it
// is not a flat JSON object.
func decodeHealthBody(t *testing.T, body []byte) map[string]string {
	t.Helper()
	var decoded map[string]string
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("health response is not a JSON object: %v (body %q)", err, string(body))
	}
	return decoded
}

// TestHealthReportsOKWhenTheDatabaseAnswers is the happy path a deploy
// platform's readiness probe depends on.
func TestHealthReportsOKWhenTheDatabaseAnswers(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	mock.ExpectPing()

	rec := httptest.NewRecorder()
	Health(db)(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := decodeHealthBody(t, rec.Body.Bytes())["status"]; got != "ok" {
		t.Errorf("status field = %q, want %q", got, "ok")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the health check did not ping the database: %v", err)
	}
}

// TestHealthReportsDegradedWhenTheDatabaseIsDown checks the probe actually
// fails when the database does. A probe that only proved the HTTP listener was
// up would report a healthy service while every real request returned a 500 --
// exactly the state a restart is meant to fix.
func TestHealthReportsDegradedWhenTheDatabaseIsDown(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	mock.ExpectPing().WillReturnError(errPingFailed)

	rec := httptest.NewRecorder()
	Health(db)(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if got := decodeHealthBody(t, rec.Body.Bytes())["status"]; got != "degraded" {
		t.Errorf("status field = %q, want %q", got, "degraded")
	}
}

// TestHealthLeaksNoDetail is the reason this endpoint is written the way it is:
// /health is reachable with no credentials, so whatever it says is public. The
// driver's error text describes the connection, the host and sometimes the
// schema, and must never appear in the body.
func TestHealthLeaksNoDetail(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	mock.ExpectPing().WillReturnError(errPingFailed)

	rec := httptest.NewRecorder()
	Health(db)(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	body := rec.Body.String()
	for _, secret := range []string{
		errPingFailed.Error(), // the driver's own message
		"postgres",
		"password",
		"host=",
	} {
		if strings.Contains(strings.ToLower(body), strings.ToLower(secret)) {
			t.Errorf("health body leaks %q to an unauthenticated caller: %s", secret, body)
		}
	}

	// The body must also not grow a field per failure mode -- only the fixed
	// status word is allowed out.
	if decoded := decodeHealthBody(t, rec.Body.Bytes()); len(decoded) != 1 {
		t.Errorf("health body carries %d fields, want exactly 1 (status): %v", len(decoded), decoded)
	}
}

// TestHealthIsNeverCached guards against a proxy or browser serving a cached
// "ok" past the outage it was supposed to reveal.
func TestHealthIsNeverCached(t *testing.T) {
	rec := httptest.NewRecorder()
	Health(nil)(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want %q", got, "no-store")
	}
}

// TestHealthReportsDegradedWithNoDatabase covers the wiring-error case: a nil
// handle is not an outage, and answering 503 with the same fixed body keeps the
// endpoint from panicking a probe.
func TestHealthReportsDegradedWithNoDatabase(t *testing.T) {
	rec := httptest.NewRecorder()
	Health(nil)(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if got := decodeHealthBody(t, rec.Body.Bytes())["status"]; got != "degraded" {
		t.Errorf("status field = %q, want %q", got, "degraded")
	}
}

// TestHealthzReturnsOKAndNeverPingsDB proves that /healthz answers HTTP 200
// immediately with {"status":"ok"} and performs zero database operations.
func TestHealthzReturnsOKAndNeverPingsDB(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	// Do NOT expect any Ping or Query. If Healthz calls the database, ExpectationsWereMet fails.

	rec := httptest.NewRecorder()
	Healthz()(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want %q", got, "application/json")
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want %q", got, "no-store")
	}
	body := decodeHealthBody(t, rec.Body.Bytes())
	if got := body["status"]; got != "ok" {
		t.Errorf("status field = %q, want %q", got, "ok")
	}
	if len(body) != 1 {
		t.Errorf("body has %d fields, want exactly 1: %v", len(body), body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database operation occurred: %v", err)
	}
}

// TestHealthzAvailableDuringDatabaseOutage proves that /healthz remains available
// and answers HTTP 200 even when PostgreSQL is completely down.
func TestHealthzAvailableDuringDatabaseOutage(t *testing.T) {
	// 1. With nil db handle (wiring failure or DB down before start)
	recNil := httptest.NewRecorder()
	Healthz()(recNil, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recNil.Code != http.StatusOK {
		t.Fatalf("status with nil DB = %d, want %d", recNil.Code, http.StatusOK)
	}
	if got := decodeHealthBody(t, recNil.Body.Bytes())["status"]; got != "ok" {
		t.Errorf("status with nil DB = %q, want %q", got, "ok")
	}

	// 2. With database rejecting pings (network partition or DB crash)
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	mock.ExpectPing().WillReturnError(errPingFailed)
	db.Close() // closed connection

	recDown := httptest.NewRecorder()
	Healthz()(recDown, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recDown.Code != http.StatusOK {
		t.Fatalf("status with down DB = %d, want %d", recDown.Code, http.StatusOK)
	}
	if got := decodeHealthBody(t, recDown.Body.Bytes())["status"]; got != "ok" {
		t.Errorf("status with down DB = %q, want %q", got, "ok")
	}
}

// TestAdminHealthReportsOKWhenDatabaseAnswers tests the authorized diagnostic handler
// when the database is healthy.
func TestAdminHealthReportsOKWhenDatabaseAnswers(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	mock.ExpectPing()

	rec := httptest.NewRecorder()
	AdminHealth(db)(rec, httptest.NewRequest(http.MethodGet, "/api/admin/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if resp["status"] != "ok" {
		t.Errorf("status = %v, want ok", resp["status"])
	}
	if resp["database"] != "connected" {
		t.Errorf("database = %v, want connected", resp["database"])
	}
	if _, hasPool := resp["pool"]; !hasPool {
		t.Errorf("expected pool statistics in admin health check")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("admin health did not ping database: %v", err)
	}
}

// TestAdminHealthReportsDegradedWhenDatabaseIsDown tests the authorized diagnostic
// handler reporting degraded status when ping fails.
func TestAdminHealthReportsDegradedWhenDatabaseIsDown(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	mock.ExpectPing().WillReturnError(errPingFailed)

	rec := httptest.NewRecorder()
	AdminHealth(db)(rec, httptest.NewRequest(http.MethodGet, "/api/admin/health", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if resp["status"] != "degraded" {
		t.Errorf("status = %v, want degraded", resp["status"])
	}
	if resp["database"] != "unreachable" {
		t.Errorf("database = %v, want unreachable", resp["database"])
	}
}

// TestAdminHealthLeaksNoDriverErrors verifies that driver errors containing connection
// details are never leaked to client bodies in AdminHealth.
func TestAdminHealthLeaksNoDriverErrors(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	mock.ExpectPing().WillReturnError(errPingFailed)

	rec := httptest.NewRecorder()
	AdminHealth(db)(rec, httptest.NewRequest(http.MethodGet, "/api/admin/health", nil))

	body := rec.Body.String()
	for _, secret := range []string{
		errPingFailed.Error(),
		"postgres",
		"password",
		"host=",
	} {
		if strings.Contains(strings.ToLower(body), strings.ToLower(secret)) {
			t.Errorf("admin health body leaks %q: %s", secret, body)
		}
	}
}
