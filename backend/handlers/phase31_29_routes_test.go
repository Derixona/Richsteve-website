package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPhase31_29_AllPublicRoutesServeReactShell(t *testing.T) {
	// Point to actual built production React shell
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("Failed to get repo root: %v", err)
	}
	shellPath := filepath.Join(repoRoot, "frontend", "static", "react", "index.html")
	if _, err := os.Stat(shellPath); err != nil {
		t.Fatalf("React production shell not found at %s: %v", shellPath, err)
	}
	os.Setenv("REACT_SHELL_PATH", shellPath)
	defer os.Unsetenv("REACT_SHELL_PATH")

	routes := []struct {
		path string
	}{
		{"/"},
		{"/about"},
		{"/quality-education"},
		{"/experienced-teachers"},
		{"/safe-environment"},
		{"/holistic-development"},
		{"/academics"},
		{"/academics/early-years"},
		{"/academics/primary"},
		{"/academics/junior-secondary"},
		{"/academics/senior-secondary"},
		{"/admissions"},
		{"/apply"},
		{"/gallery"},
		{"/contact"},
		{"/login"},
	}

	for _, tc := range routes {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest("GET", tc.path, nil)
			w := httptest.NewRecorder()

			rendered := renderReactPublic(w, req, map[string]interface{}{"Title": "Test"})
			if !rendered {
				t.Fatalf("Route %s was not recognized as a public React route", tc.path)
			}

			resp := w.Result()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("Expected 200 OK for route %s, got %d", tc.path, resp.StatusCode)
			}

			body := w.Body.String()
			if !strings.Contains(body, `<div id="root"></div>`) && !strings.Contains(body, `id="root"`) {
				t.Errorf("Expected React root element in response for %s", tc.path)
			}

			if !strings.Contains(body, `"Path":"`+tc.path+`"`) {
				t.Errorf("Expected injected bootstrap data to contain Path %q, got: %s", tc.path, body)
			}
		})
	}
}
