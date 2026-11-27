package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestProductionRenderRoutes verifies that public routes render cleanly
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

			// 2. Must contain the page root
			if !strings.Contains(body, `<div id="root">`) {
				t.Fatalf("root element missing in response for %s", tc.path)
			}

			// 3. Must load the page script and stylesheet
			if !strings.Contains(body, `src="/static/js/public.js"`) || !strings.Contains(body, `href="/static/css/styles.css"`) {
				t.Fatalf("script or stylesheet missing in response for %s", tc.path)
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
			t.Logf("PASS: %s rendered with Path=%v, Title=%v", tc.path, parsed["Path"], parsed["Title"])
		})
	}
}

// TestStaticReactAssetMIMETypes verifies that static assets (JS and CSS) serve
// with proper Content-Type headers and never serve index.html for 404s under /static/.
func TestStaticAssetMIMETypesAndNoHTMLFallback(t *testing.T) {
	const staticDir = "../../frontend/static"
	handler := http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir)))
	for path, want := range map[string]string{
		"/static/js/public.js":            "javascript",
		"/static/js/portal.js":            "javascript",
		"/static/js/core/dom.js":          "javascript",
		"/static/css/styles.css":          "text/css",
		"/static/assets/img/Rcculogo.png": "image/png",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), want) {
			t.Errorf("%s: status %d, type %q, want %q", path, rec.Code, rec.Header().Get("Content-Type"), want)
		}
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/static/js/does-not-exist.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for a missing script, got %d", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	if strings.Contains(string(body), `<div id="root">`) {
		t.Fatal("a missing script must not be answered with a page")
	}
}

func TestNotFoundHandlerRendersBrandedHTML404(t *testing.T) {
	t.Chdir("..")
	ph, _ := newMockedPageHandler(t)

	for _, path := range []string{"/admin/gallery", "/uat-does-not-exist"} {
		rec := httptest.NewRecorder()
		ph.NotFound(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: expected status 404, got %d", path, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "<h1>Page not found</h1>") || !strings.Contains(body, "text/html") && !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s: expected branded HTML 404 with <h1>Page not found</h1>, got type=%q body=%q", path, rec.Header().Get("Content-Type"), body)
		}
	}

	// JSON callers receive 404 JSON
	jsonReq := httptest.NewRequest("GET", "/api/does-not-exist", nil)
	jsonReq.Header.Set("Accept", "application/json")
	jsonRec := httptest.NewRecorder()
	ph.NotFound(jsonRec, jsonReq)
	if jsonRec.Code != http.StatusNotFound || !strings.Contains(jsonRec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("JSON 404 failed: code=%d type=%q", jsonRec.Code, jsonRec.Header().Get("Content-Type"))
	}

	// Static 404 stays plain text and never renders HTML page
	staticRec := httptest.NewRecorder()
	ph.NotFound(staticRec, httptest.NewRequest("GET", "/static/js/missing.js", nil))
	if staticRec.Code != http.StatusNotFound || strings.Contains(staticRec.Body.String(), "<html") {
		t.Fatalf("static 404 should remain plain 404, got code=%d body=%q", staticRec.Code, staticRec.Body.String())
	}
}
