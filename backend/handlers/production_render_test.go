package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestProductionRenderRoutes verifies that public React routes render cleanly
// and never produce "no template files provided: render(...) called with an empty file list".
func TestProductionRenderRoutes(t *testing.T) {
	t.Chdir("..")

	routes := []struct {
		path          string
		expectedTitle string
	}{
		{"/", "Home"},
		{"/gallery", "Gallery"},
		{"/gallery/", "Gallery"},
		{"/login", "Login"},
		{"/login/", "Login"},
		{"/admissions", "Admissions"},
		{"/admissions/", "Admissions"},
		{"/contact", "Contact"},
		{"/contact/", "Contact"},
	}

	for _, tc := range routes {
		t.Run(tc.path, func(t *testing.T) {
			ph, mock := newMockedPageHandler(t)

			// Home and Admissions query stats/classes/window
			if tc.expectedTitle == "Home" {
				expectHomeStats(mock, 100, 10, 50)
				expectClasses(mock, "Primary 1", "JS 1")
				expectWindow(mock, 1, "2026/2027", true)
			} else if tc.expectedTitle == "Admissions" {
				expectClasses(mock, "Primary 1", "JS 1")
				expectWindow(mock, 1, "2026/2027", true)
			}

			req := httptest.NewRequest("GET", tc.path, nil)
			rec := httptest.NewRecorder()

			switch tc.expectedTitle {
			case "Home":
				ph.Home(rec, req)
			case "Gallery":
				ph.Gallery(rec, req)
			case "Login":
				ph.LoginPage(rec, req)
			case "Admissions":
				ph.Admissions(rec, req)
			case "Contact":
				ph.Contact(rec, req)
			}

			if rec.Code != http.StatusOK {
				t.Fatalf("expected HTTP 200 for %s, got %d: %s", tc.path, rec.Code, rec.Body.String())
			}

			body := rec.Body.String()

			// 1. Must NOT contain the old template error
			if strings.Contains(body, "no template files provided") {
				t.Fatalf("CRITICAL ERROR: 'no template files provided' returned for %s", tc.path)
			}
			if strings.Contains(body, "Something went wrong loading this page") {
				t.Fatalf("CRITICAL ERROR: Generic error page returned for %s", tc.path)
			}

			// 2. Must contain the React mount root
			if !strings.Contains(body, `<div id="root">`) {
				t.Fatalf("React root element missing in response for %s", tc.path)
			}

			// 3. Must contain the Vite bundle reference
			if !strings.Contains(body, "/static/react/assets/index-") {
				t.Fatalf("Vite script tag missing in response for %s", tc.path)
			}

			// 4. Must contain the bootstrap page data JSON
			if !strings.Contains(body, `<script id="rccu-page" type="application/json">`) {
				t.Fatalf("rccu-page bootstrap script missing for %s", tc.path)
			}

			// 5. Verify bootstrap JSON parses and contains expected fields
			start := strings.Index(body, `<script id="rccu-page" type="application/json">`) + len(`<script id="rccu-page" type="application/json">`)
			end := strings.Index(body[start:], `</script>`)
			if end < 0 {
				t.Fatalf("malformed bootstrap script in %s", tc.path)
			}
			jsonBytes := []byte(body[start : start+end])
			var parsed map[string]interface{}
			if err := json.Unmarshal(jsonBytes, &parsed); err != nil {
				t.Fatalf("failed to parse bootstrap JSON for %s: %v", tc.path, err)
			}
			if parsed["Path"] != tc.path {
				t.Errorf("bootstrap Path mismatch for %s: got %v, want %s", tc.path, parsed["Path"], tc.path)
			}
			t.Logf("PASS: %s rendered React shell with Path=%v, Title=%v", tc.path, parsed["Path"], parsed["Title"])
		})
	}
}

// TestStaticReactAssetMIMETypes verifies that static assets (JS and CSS) serve
// with proper Content-Type headers and never serve index.html for 404s under /static/.
func TestStaticReactAssetMIMETypes(t *testing.T) {
	candidates := []string{
		"../../frontend/static",
		"../frontend/static",
		"frontend/static",
	}
	var staticDir string
	for _, c := range candidates {
		if info, err := os.Stat(filepath.Join(c, "react", "assets")); err == nil && info.IsDir() {
			staticDir = c
			break
		}
	}
	if staticDir == "" {
		t.Fatal("cannot find frontend/static/react/assets from current working directory")
	}

	handler := http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir)))

	// 1. Find the compiled JS and CSS file
	assetsDir := filepath.Join(staticDir, "react", "assets")
	entries, err := os.ReadDir(assetsDir)
	if err != nil {
		t.Fatalf("cannot read react assets dir: %v", err)
	}

	var jsFile, cssFile string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".js") {
			jsFile = e.Name()
		} else if strings.HasSuffix(e.Name(), ".css") {
			cssFile = e.Name()
		}
	}

	if jsFile == "" {
		t.Fatal("no compiled JS asset found in frontend/static/react/assets")
	}
	if cssFile == "" {
		t.Fatal("no compiled CSS asset found in frontend/static/react/assets")
	}

	// 2. Test JS file serving
	reqJS := httptest.NewRequest("GET", "/static/react/assets/"+jsFile, nil)
	recJS := httptest.NewRecorder()
	handler.ServeHTTP(recJS, reqJS)
	if recJS.Code != http.StatusOK {
		t.Fatalf("expected 200 for JS asset, got %d", recJS.Code)
	}
	ctJS := recJS.Header().Get("Content-Type")
	if !strings.Contains(ctJS, "javascript") {
		t.Errorf("expected javascript content-type for %s, got %s", jsFile, ctJS)
	}
	t.Logf("PASS: %s served with Content-Type: %s", jsFile, ctJS)

	// 3. Test CSS file serving
	reqCSS := httptest.NewRequest("GET", "/static/react/assets/"+cssFile, nil)
	recCSS := httptest.NewRecorder()
	handler.ServeHTTP(recCSS, reqCSS)
	if recCSS.Code != http.StatusOK {
		t.Fatalf("expected 200 for CSS asset, got %d", recCSS.Code)
	}
	ctCSS := recCSS.Header().Get("Content-Type")
	if !strings.Contains(ctCSS, "text/css") {
		t.Errorf("expected text/css content-type for %s, got %s", cssFile, ctCSS)
	}
	t.Logf("PASS: %s served with Content-Type: %s", cssFile, ctCSS)

	// 4. Test missing file under /static/ does NOT return index.html
	reqMissing := httptest.NewRequest("GET", "/static/react/assets/nonexistent_file_12345.js", nil)
	recMissing := httptest.NewRecorder()
	handler.ServeHTTP(recMissing, reqMissing)
	if recMissing.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing static file, got %d", recMissing.Code)
	}
	missingBody, _ := io.ReadAll(recMissing.Body)
	if strings.Contains(string(missingBody), `<div id="root">`) || strings.Contains(string(missingBody), `__RCCU_PAGE_DATA__`) {
		t.Fatalf("CRITICAL SECURITY / LOGIC ERROR: missing JS file was served index.html fallback instead of 404")
	}
	t.Log("PASS: Missing static JS correctly returned 404 and did not fall back to index.html")
}
