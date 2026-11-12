package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// TestBrowserBUG002RegressionSuite starts a local HTTP test server with the
// application's actual router and runs the Playwright browser regression test suite for BUG-002.
// It verifies that signed-out users opening dashboard pages are redirected to /login with
// a validated local return path, APIs continue returning 401 JSON, and open redirects are blocked.
func TestBrowserBUG002RegressionSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser automation test in short mode")
	}
	// CI runs `go test ./...` without -short and has neither Playwright nor
	// Chrome, so the browser suite only runs when asked for explicitly.
	if os.Getenv("RUN_BROWSER_TESTS") != "1" {
		t.Skip("set RUN_BROWSER_TESTS=1 (and optionally PLAYWRIGHT_NODE_PATH, CHROME_BIN) to run the browser suite")
	}

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	mock.MatchExpectationsInOrder(false)
	// Allow multiple queries for registration panel classes and active window
	for i := 0; i < 50; i++ {
		mock.ExpectQuery(`SELECT name FROM classes ORDER BY id`).
			WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("Primary 1").AddRow("JSS 1"))
		mock.ExpectQuery(`SELECT id, name, registration_open FROM academic_sessions WHERE status = 'active'`).
			WillReturnRows(sqlmock.NewRows([]string{"id", "name", "registration_open"}).AddRow(1, "2026/2027", true))
	}
	mock.ExpectQuery(`INSERT INTO feedback`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectExec(`.*`).
		WillReturnResult(sqlmock.NewResult(1, 1))

	r := newRouter(db)
	server := httptest.NewServer(r)
	defer server.Close()

	testScript := filepath.Join("..", "frontend", "tests", "e2e", "bug002_remediation.cjs")
	cmd := exec.Command("node", testScript)
	cmd.Env = append(os.Environ(), "BASE="+server.URL)
	if nodePath := os.Getenv("PLAYWRIGHT_NODE_PATH"); nodePath != "" {
		cmd.Env = append(cmd.Env, "NODE_PATH="+nodePath)
	}

	out, err := cmd.CombinedOutput()
	t.Logf("Browser test output:\n%s", string(out))

	if err != nil {
		t.Fatalf("BUG-002 browser regression test failed: %v\nOutput: %s", err, string(out))
	}
}
