package handlers

import (
	"bytes"
	"html/template"
	"os"
	"strings"
	"testing"
)

// TestDashboardSidebarVisibleByDefault guards against a regression where the
// <aside id="sidebar"> element was rendered with a hardcoded "collapsed"
// class. Combined with the unconditional (non-media-query-scoped)
// `.sidebar.collapsed { transform: translateX(-100%); }` CSS rule, that
// caused the sidebar/navigation to be invisible on every dashboard, on every
// screen size, until a user manually toggled the (non-existent on desktop)
// hamburger button. See frontend/templates/dashboard-layout.html and
// frontend/static/assets/css/dashboard.css.
func TestDashboardSidebarVisibleByDefault(t *testing.T) {
	if _, err := os.Stat("../../frontend/templates/dashboard-layout.html"); os.IsNotExist(err) {
		t.Skip("legacy template removed")
	}
	tmpl, err := template.ParseFiles(
		"../../frontend/templates/dashboard-layout.html",
		"../../frontend/templates/admin/dashboard.html",
	)
	if err != nil {
		t.Fatalf("failed to parse dashboard-layout templates: %v", err)
	}

	cases := []struct {
		role      string
		data      map[string]interface{}
		wantLinks []string
	}{
		{"admin", map[string]interface{}{"Title": "Admin Dashboard", "Role": "admin", "UserName": "Admin"}, []string{"/admin/dashboard", "/admin/students", "/admin/teachers", "/admin/parents", "/admin/payments", "/admin/results", "/admin/settings"}},
		// The staff sidebar points at the approval queue, not at the retired
		// manual add-student page: the office's intake action is reviewing
		// applications, and a link to a second, direct way of creating a
		// student account would be the duplication that removal ended.
		{"staff", map[string]interface{}{"Title": "Admin Staff Dashboard", "Role": "staff", "UserName": "Staff"}, []string{"/admin-staff/dashboard", "/admin-staff/pending-students", "/admin-staff/add-parent"}},
		{"student", map[string]interface{}{"Title": "Student Dashboard", "Role": "student", "RegNumber": "RC-001"}, []string{"/student/dashboard", "/student/result", "/student/payment", "/student/timetable", "/student/settings"}},
		{"teacher", map[string]interface{}{"Title": "Teacher Dashboard", "Role": "teacher", "Teacher": struct{ FullName, AvatarPath string }{"Mr Test", ""}}, []string{"/teacher/dashboard", "/teacher/settings"}},
		{"parent", map[string]interface{}{"Title": "Parent Dashboard", "Role": "parent", "ParentName": "Parent Test"}, []string{"/parent/dashboard", "/parent/children", "/parent/result", "/parent/news"}},
	}

	for _, tc := range cases {
		t.Run(tc.role, func(t *testing.T) {
			var out bytes.Buffer
			if err := tmpl.ExecuteTemplate(&out, "dashboard-layout", tc.data); err != nil {
				t.Fatalf("ExecuteTemplate failed for role %q: %v", tc.role, err)
			}
			html := out.String()

			if !strings.Contains(html, `<aside class="sidebar" id="sidebar">`) {
				t.Errorf("role %q: sidebar <aside> must not carry a hardcoded \"collapsed\" (or other hiding) class; got aside tag: %q",
					tc.role, html[strings.Index(html, "<aside"):strings.Index(html, "<aside")+60])
			}
			if strings.Contains(html, `class="sidebar collapsed"`) {
				t.Errorf("role %q: sidebar must not render with the \"collapsed\" class by default", tc.role)
			}

			for _, link := range tc.wantLinks {
				if !strings.Contains(html, `href="`+link+`"`) {
					t.Errorf("role %q: expected sidebar to contain a link to %q", tc.role, link)
				}
			}
		})
	}
}
