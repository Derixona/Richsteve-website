package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"school-backend/middleware"
	"school-backend/models"
	"strings"
	"testing"
)

// pageIsland returns the JSON data island a rendered page carries.
func pageIsland(t *testing.T, body string) map[string]interface{} {
	t.Helper()
	const marker = `<script id="rccu-page" type="application/json">`
	start := strings.Index(body, marker)
	if start < 0 {
		t.Fatalf("no data island in page:\n%s", body)
	}
	rest := body[start+len(marker):]
	end := strings.Index(rest, "</script>")
	if end < 0 {
		t.Fatal("unterminated data island")
	}
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(rest[:end]), &data); err != nil {
		t.Fatalf("data island is not JSON: %v\n%s", err, rest[:end])
	}
	return data
}

func TestEveryPublicRouteRendersRealContent(t *testing.T) {
	for path, page := range publicPages {
		t.Run(path, func(t *testing.T) {
			w := httptest.NewRecorder()
			if !renderPublicPage(w, httptest.NewRequest("GET", path, nil), map[string]interface{}{"Title": "Fixture title", "RegistrationOpen": true, "Classes": []string{"Primary 1"}}) {
				t.Fatal("route not recognized")
			}
			if w.Code != http.StatusOK {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			body := w.Body.String()
			if pageIsland(t, body)["Path"] != path {
				t.Errorf("island Path is not %q", path)
			}
			if !strings.Contains(body, `<main id="main">`) || !strings.Contains(body, `class="site-header"`) || !strings.Contains(body, "<footer>") {
				t.Error("page is missing the shared public layout")
			}
			if !strings.Contains(body, `src="/static/js/public.js"`) || !strings.Contains(body, `href="/static/css/styles.css"`) {
				t.Error("page is missing its script or stylesheet")
			}
			for _, leftover := range []string{"__CONTACT_EMAIL__", "__ACTIVE_SESSION__", "__CLASS__", "__CV__", "__FORM_STARTED__", "_R_", "/static/react/", "__RCCU_PAGE_DATA__"} {
				if strings.Contains(body, leftover) {
					t.Errorf("page contains leftover %q", leftover)
				}
			}
			if page.Description != "" && !strings.Contains(body, `<link rel="canonical"`) {
				t.Error("page with a description has no canonical link")
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Error("page must not be cached")
			}
		})
	}
}

// A public page's text must be in the HTML itself, not waiting on JavaScript.
func TestPublicPagesAreServerRendered(t *testing.T) {
	for path, want := range map[string]string{
		"/":          "Small beginnings.",
		"/about":     "Our Educational Philosophy",
		"/academics": "Comprehensive College",
		"/contact":   "School Office Details",
		"/login":     "Log in to your account to continue",
	} {
		w := httptest.NewRecorder()
		renderPublicPage(w, httptest.NewRequest("GET", path, nil), map[string]interface{}{"Title": "x"})
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s does not contain %q in its HTML", path, want)
		}
	}
}

func TestPublicPageShowsOnlyAllowlistedFieldsAndEscapesThem(t *testing.T) {
	title := `</script><script>alert("unsafe")</script>`
	w := httptest.NewRecorder()
	renderPublicPage(w, httptest.NewRequest("GET", "/login", nil), map[string]interface{}{"Title": title, "PasswordHash": "never-expose", "Role": "admin"})
	body := w.Body.String()
	if strings.Contains(body, "never-expose") || strings.Contains(body, `"Role"`) {
		t.Fatalf("a field outside the allowlist reached the page:\n%s", body)
	}
	if strings.Contains(body, `<script>alert("unsafe")</script>`) {
		t.Fatalf("title was not escaped:\n%s", body)
	}
	if got := pageIsland(t, body)["Title"]; got != title {
		t.Fatalf("title did not round trip through the island: %v", got)
	}
}

func TestApplicationFormFollowsTheServerAdmissionWindow(t *testing.T) {
	render := func(data map[string]interface{}) string {
		w := httptest.NewRecorder()
		renderPublicPage(w, httptest.NewRequest("GET", "/apply", nil), data)
		return w.Body.String()
	}
	open := render(map[string]interface{}{"RegistrationOpen": true, "ActiveSession": "2026/2027", "Classes": []string{"Primary 1", `<img src=x>`}})
	if !strings.Contains(open, `id="registration-form"`) || !strings.Contains(open, "<option>Primary 1</option>") {
		t.Error("an open window must show the form and the server's classes")
	}
	if strings.Contains(open, "<img src=x>") {
		t.Error("a class name was not escaped")
	}
	closed := render(map[string]interface{}{"RegistrationOpen": false, "ClosedMessage": "Applications open in June."})
	if strings.Contains(closed, `id="registration-form"`) {
		t.Error("a closed window must not send the form at all")
	}
	if !strings.Contains(closed, "Applications open in June.") || !strings.Contains(closed, "Registration closed") {
		t.Error("a closed window must show the server's message")
	}
}

func TestPortalPageRequiresTheRouteRoleAndExposesNoSecrets(t *testing.T) {
	data := map[string]interface{}{"Role": "admin", "ProfileName": `</script><img onerror=alert(1)>`, "Student": models.Student{ID: 7, FullName: "Fixture", Email: "fixture@example.invalid", PasswordHashed: "secret-hash", TempPassword: "one-time-secret", UserName: "unneeded-login"}}
	for _, tc := range []struct {
		path, role string
		want       bool
	}{
		{"/student/settings", "student", true},
		{"/student/settings", "admin", false},
		{"/student/settings", "", false},
		{"/admin/feedback", "staff", false},
		{"/admin/feedback", "admin", true},
		{"/unknown", "admin", false},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		if tc.role != "" {
			r = middleware.WithIdentity(r, "7", tc.role)
		}
		w := httptest.NewRecorder()
		pageData := map[string]interface{}{}
		for k, v := range data {
			pageData[k] = v
		}
		if tc.role == "" {
			delete(pageData, "Role")
		} else {
			pageData["Role"] = tc.role
		}
		if got := renderPortalPage(w, r, pageData); got != tc.want {
			t.Fatalf("%s as %q: rendered=%v, want %v", tc.path, tc.role, got, tc.want)
		}
		for _, secret := range []string{"secret-hash", "one-time-secret", "unneeded-login", "</script><img", "<img onerror"} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatalf("%s leaked %q", tc.path, secret)
			}
		}
		if tc.want && w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("a private page must not be cached")
		}
	}
	for _, tc := range []struct{ id, role, path, value string }{
		{"admin_staff", "staff", "/admin-staff/settings", "true"},
		{"7", "staff", "/admin-staff/settings", "false"},
		{"admin", "admin", "/admin/settings", "true"},
	} {
		r := middleware.WithIdentity(httptest.NewRequest("GET", tc.path, nil), tc.id, tc.role)
		w := httptest.NewRecorder()
		if !renderPortalPage(w, r, nil) || !strings.Contains(w.Body.String(), `"OfficeSettingsAvailable":`+tc.value) {
			t.Fatalf("incorrect settings capability for %s/%s", tc.role, tc.id)
		}
	}
}

// A role in the browser's own request must never change what is rendered.
func TestPortalRoleComesFromTheServerIdentity(t *testing.T) {
	r := middleware.WithIdentity(httptest.NewRequest("GET", "/admin/settings?role=admin&Role=admin", nil), "9", "student")
	r.Header.Set("X-Role", "admin")
	w := httptest.NewRecorder()
	if renderPortalPage(w, r, map[string]interface{}{"Role": "admin"}) {
		t.Fatal("a student identity rendered an admin page")
	}
}

func TestEveryPortalRouteRendersForItsRole(t *testing.T) {
	for path, role := range portalRoutes {
		t.Run(path, func(t *testing.T) {
			r := middleware.WithIdentity(httptest.NewRequest("GET", path, nil), "7", role)
			w := httptest.NewRecorder()
			if !renderPortalPage(w, r, map[string]interface{}{"Title": "Fixture", "ProfileName": "Fixture", "ProfileRoleLabel": "Label"}) {
				t.Fatal("route not rendered")
			}
			if w.Code != http.StatusOK {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			body := w.Body.String()
			for _, want := range []string{`id="portal-sidebar"`, `id="workspace"`, `src="/static/js/portal.js"`, `id="logoutBtn"`} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %s", want)
				}
			}
			if strings.Contains(body, "<no value>") {
				t.Error(`page printed Go's "<no value>"`)
			}
		})
	}
}

func TestSidebarMatchesTheRoleAndMarksTheCurrentPage(t *testing.T) {
	render := func(path, role string) string {
		w := httptest.NewRecorder()
		renderPortalPage(w, middleware.WithIdentity(httptest.NewRequest("GET", path, nil), "7", role), map[string]interface{}{"Title": "x"})
		return w.Body.String()
	}
	staff := render("/admin-staff/dashboard", "staff")
	if strings.Contains(staff, "/admin-staff/feedback") || strings.Contains(staff, "/admin/feedback") {
		t.Error("admin staff must not be offered visitor feedback")
	}
	if !strings.Contains(staff, `<a href="/admin-staff/dashboard" aria-current="page">Dashboard`) {
		t.Error("current page is not marked")
	}
	// (The CA and Result Preparation sidebar entries were removed when those
	// flows were consolidated into Score Entry; ?view=ca still resolves for
	// old links -- see TestPortalViewsChooseTheirModules -- it is just no
	// longer offered in the menu.)
	teacher := render("/teacher/dashboard?view=attendance", "teacher")
	if !strings.Contains(teacher, `aria-current="page">Attendance`) {
		t.Error("?view= must mark its sidebar entry")
	}
}

func TestPortalViewsChooseTheirModules(t *testing.T) {
	for _, tc := range []struct{ path, view, role, file, module string }{
		{"/student/dashboard", "", "student", "dashboard-student", "dashboard"},
		{"/student/dashboard", "attendance", "student", "workspace", "student-attendance"},
		{"/student/attendance", "", "student", "workspace", "student-attendance"},
		// Regression: React's first branch sent a teacher here to the student page, which 403s.
		{"/teacher/dashboard", "attendance", "teacher", "workspace", "teacher-attendance"},
		{"/teacher/attendance", "", "teacher", "workspace", "teacher-attendance"},
		{"/teacher/dashboard", "my-class", "teacher", "workspace", "teacher-my-class"},
		{"/teacher/dashboard", "ca", "teacher", "workspace", "teacher-ca"},
		{"/parent/news", "", "parent", "workspace", "noticeboard"},
		{"/parent/children", "", "parent", "dashboard-parent", "dashboard"},
		{"/admin/payments", "", "admin", "workspace", "payment-history"},
		{"/admin/attendance", "", "admin", "workspace", "directory-teacher"},
		{"/admin/settings", "noticeboard", "admin", "workspace", "noticeboard"},
		{"/student/timetable", "", "student", "timetable", ""},
		{"/admin-staff/add-parent", "", "staff", "workspace", "news"},
	} {
		file, module := portalPageFor(tc.path, tc.view, tc.role)
		if file != tc.file || module != tc.module {
			t.Errorf("%s?view=%s as %s: got (%s, %s), want (%s, %s)", tc.path, tc.view, tc.role, file, module, tc.file, tc.module)
		}
	}
}

// Every module a page can name must exist, and be registered in the portal entry point.
func TestEveryPortalModuleIsRegistered(t *testing.T) {
	entry, err := os.ReadFile("../../frontend/static/js/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for path, role := range portalRoutes {
		for _, view := range []string{"", "attendance", "my-class", "ca", "ca-review", "result-prep", "publish-results", "noticeboard"} {
			if _, module := portalPageFor(path, view, role); module != "" && !seen[module] {
				seen[module] = true
				if !strings.Contains(string(entry), module+":") && !strings.Contains(string(entry), "'"+module+"':") {
					t.Errorf("module %q is not registered in portal.js", module)
				}
			}
		}
	}
	for _, match := range regexp.MustCompile(`import\('\./([^']+)'\)`).FindAllSubmatch(entry, -1) {
		if _, err := os.Stat(filepath.Join("../../frontend/static/js", string(match[1]))); err != nil {
			t.Errorf("portal.js imports a missing file: %s", match[1])
		}
	}
}

func TestDashboardsRenderTheServerData(t *testing.T) {
	render := func(path, role string, data map[string]interface{}) string {
		w := httptest.NewRecorder()
		renderPortalPage(w, middleware.WithIdentity(httptest.NewRequest("GET", path, nil), "7", role), data)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	admin := render("/admin/dashboard", "admin", map[string]interface{}{"Title": "x", "CurrentSession": "2026/2027", "CurrentTerm": "First Term", "TotalStudents": 42, "PendingApplications": 3})
	for _, want := range []string{"2026/2027 · First Term", "<strong>42</strong>", "Review 3 applications", "<strong>Unavailable</strong>"} {
		if !strings.Contains(admin, want) {
			t.Errorf("admin dashboard is missing %q", want)
		}
	}
	student := render("/student/dashboard", "student", map[string]interface{}{"Title": "x", "FeesAvailable": true, "FeeTotalDue": 50000.0, "FeeTotalPaid": 20000.5, "FeeOutstanding": 29999.5})
	for _, want := range []string{"₦50,000.00", "₦20,000.50", "₦29,999.50"} {
		if !strings.Contains(student, want) {
			t.Errorf("student dashboard is missing %q", want)
		}
	}
	type child struct {
		ID                         int
		FullName, RegNumber, Class string
	}
	parent := render("/parent/dashboard", "parent", map[string]interface{}{"Title": "x", "Children": []child{{1, "First Child", "R1", "Primary 1"}, {2, "Second Child", "R2", "Primary 2"}}, "SelectedChildID": 2, "ChildName": "Second Child"})
	if !strings.Contains(parent, `/parent/dashboard?child_id=1">Switch to student`) || strings.Contains(parent, `/parent/dashboard?child_id=2">Switch to student`) {
		t.Error("only the children not being shown should offer a switch link")
	}
	if !strings.Contains(parent, "/parent/result?child_id=2") {
		t.Error("the quick action must follow the selected child")
	}
}

func TestFormatNairaMatchesTheBrowserFormat(t *testing.T) {
	for _, tc := range []struct {
		in   interface{}
		want string
	}{{nil, "Unavailable"}, {0, "₦0.00"}, {999.5, "₦999.50"}, {1000, "₦1,000.00"}, {1234567.891, "₦1,234,567.89"}, {-50.0, "-₦50.00"}, {"oops", "Unavailable"}} {
		if got := formatNaira(tc.in); got != tc.want {
			t.Errorf("formatNaira(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestValidateFrontendPassesAndFailsCleanly(t *testing.T) {
	if err := ValidateFrontend(); err != nil {
		t.Fatalf("the repository's own templates must validate: %v", err)
	}
	t.Chdir(t.TempDir())
	t.Setenv("TEMPLATE_DIR", "")
	t.Setenv("STATIC_DIR", "")
	if exe, err := os.Executable(); err == nil {
		if _, statErr := os.Stat(filepath.Join(filepath.Dir(exe), "..", "frontend", "templates")); statErr == nil {
			t.Skip("templates are reachable from the test binary")
		}
	}
	if err := ValidateFrontend(); err == nil {
		t.Fatal("missing templates must stop startup")
	}
	w := httptest.NewRecorder()
	if !renderPublicPage(w, httptest.NewRequest("GET", "/login", nil), nil) {
		t.Fatal("a missing frontend must be handled, not fall through")
	}
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 without templates, got %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "templates") {
		t.Fatalf("the visitor's error must not describe the server: %s", w.Body.String())
	}
}

func TestFrontendContainsNoReact(t *testing.T) {
	roots := []string{"../../frontend/templates", "../../frontend/static/js"}
	banned := regexp.MustCompile(`from 'react'|from "react"|react-dom|createRoot\(|useState\(|useEffect\(|/static/react/|innerHTML\s*=\s*[^E;]*\$\{`)
	for _, root := range roots {
		err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return err
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if match := banned.Find(body); match != nil {
				t.Errorf("%s contains %q", path, match)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
