package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"school-backend/middleware"
	"school-backend/models"
	"strings"
	"testing"
)

func TestReactPublicBootstrap(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "backend"), 0755); err != nil {
		t.Fatal(err)
	}
	build := filepath.Join(dir, "frontend/static/react")
	if err := os.MkdirAll(build, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(build, "index.html"), []byte(`<script id="rccu-page" type="application/json">__RCCU_PAGE_DATA__</script>`), 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(dir, "backend"))
	for _, path := range []string{"/", "/login", "/register", "/gallery", "/feedback"} {
		for _, reqPath := range []string{path, path + "?ui=react"} {
			w := httptest.NewRecorder()
			r := httptest.NewRequest("GET", reqPath, nil)
			title := `</script><script>alert("unsafe")</script>`
			if !renderReactPublic(w, r, map[string]interface{}{"Title": title, "PasswordHash": "never-expose", "Role": "admin"}) {
				t.Fatal("not rendered", reqPath)
			}
			body := w.Body.String()
			if strings.Contains(body, "never-expose") || strings.Contains(body, "alert(\"unsafe\")</script>") || strings.Contains(body, `"Role"`) {
				t.Fatal("unsafe bootstrap", body)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("missing no-store")
			}
			start := strings.Index(body, ">") + 1
			end := strings.LastIndex(body, "</script>")
			var data map[string]interface{}
			if err := json.Unmarshal([]byte(body[start:end]), &data); err != nil {
				t.Fatal(err)
			}
			if data["Title"] != title || data["Path"] != path {
				t.Fatal("data did not round trip")
			}
		}
	}
	for _, path := range []string{"/admin/dashboard", "/unknown", "/unknown?ui=react"} {
		w := httptest.NewRecorder()
		if renderReactPublic(w, httptest.NewRequest("GET", path, nil), nil) || w.Body.Len() != 0 {
			t.Fatal("must not render public for portal or unknown route", path)
		}
	}
	if err := os.Remove(filepath.Join(build, "index.html")); err != nil {
		t.Fatal(err)
	}
	missingRec := httptest.NewRecorder()
	// Must handle the error directly and return true (preventing silent fallback to obsolete template renderer)
	if !renderReactPublic(missingRec, httptest.NewRequest("GET", "/login?ui=react", nil), nil) {
		t.Fatal("missing build must handle error and not fall back to obsolete template renderer")
	}
	if missingRec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 when index.html is missing, got %d", missingRec.Code)
	}
}

func TestReactPortalBootstrapRequiresMatchingIdentity(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "backend"), 0755); err != nil {
		t.Fatal(err)
	}
	build := filepath.Join(dir, "frontend/static/react")
	if err := os.MkdirAll(build, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(build, "index.html"), []byte(`<script type="application/json">__RCCU_PAGE_DATA__</script>`), 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(dir, "backend"))
	data := map[string]interface{}{"Role": "admin", "ProfileName": `</script><img onerror=alert(1)>`, "Student": models.Student{ID: 7, FullName: "Fixture", Email: "fixture@example.invalid", PasswordHashed: "secret-hash", TempPassword: "one-time-secret", UserName: "unneeded-login"}}
	for _, tc := range []struct {
		path, role string
		want       bool
	}{
		{"/student/settings", "student", true},
		{"/student/settings?ui=react", "student", true},
		{"/student/settings", "admin", false},
		{"/student/settings", "", false},
		{"/admin/feedback", "staff", false},
		{"/admin/feedback", "admin", true},
		{"/admin/feedback?ui=react", "admin", true},
		{"/unknown", "admin", false},
		{"/unknown?ui=react", "admin", false},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		if tc.role != "" {
			r = middleware.WithIdentity(r, "7", tc.role)
		}
		w := httptest.NewRecorder()
		if got := renderReactPortal(w, r, data); got != tc.want {
			t.Fatalf("%s as %s: rendered=%v", tc.path, tc.role, got)
		}
		for _, secret := range []string{"secret-hash", "one-time-secret", "unneeded-login", "</script><img"} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatalf("bootstrap leaked %q", secret)
			}
		}
		if tc.want && w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("private bootstrap must not be cached")
		}
	}
	for _, tc := range []struct{ id, role, path, value string }{
		{"admin_staff", "staff", "/admin-staff/settings", "true"},
		{"7", "staff", "/admin-staff/settings", "false"},
		{"admin", "admin", "/admin/settings", "true"},
	} {
		r := middleware.WithIdentity(httptest.NewRequest("GET", tc.path, nil), tc.id, tc.role)
		w := httptest.NewRecorder()
		if !renderReactPortal(w, r, nil) || !strings.Contains(w.Body.String(), `"OfficeSettingsAvailable":`+tc.value) {
			t.Fatalf("incorrect settings capability for %s/%s", tc.role, tc.id)
		}
	}

}
