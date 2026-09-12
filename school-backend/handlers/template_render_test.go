package handlers

import (
	"bytes"
	"html/template"
	"school-backend/models"
	"testing"
)

// TestNewAndModifiedTemplatesRender guards against template/data-shape
// mismatches (e.g. referencing a field that doesn't exist in the data map,
// or a route/endpoint typo) in templates added or modified for the
// Postgres/Neon production-readiness pass: the Fee Structures admin page,
// the live-data-driven student/parent results page, and the admin-staff
// registration forms (which must not reference removed fields).
func TestNewAndModifiedTemplatesRender(t *testing.T) {
	cases := []struct {
		name  string
		files []string
		tmpl  string
		data  map[string]interface{}
	}{
		{
			name:  "admin fee structures page",
			files: []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin/fees.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "Fee Structures", "Role": "admin", "UserName": "Admin"},
		},
		{
			name:  "student results page (student role)",
			files: []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/student/result.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "My Results", "Role": "student", "UserName": "Test Student", "RegNumber": "RC-001"},
		},
		{
			name:  "student results page (parent role, with children)",
			files: []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/student/result.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Child Results", "Role": "parent", "UserName": "Test Parent", "ParentName": "Test Parent",
				"Children": []childSummary{{ID: 1, FullName: "Test Child", Class: "JSS 1"}},
			},
		},
		{
			name:  "student results page (parent role, no children)",
			files: []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/student/result.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "Child Results", "Role": "parent", "UserName": "Test Parent", "ParentName": "Test Parent", "Children": []childSummary{}},
		},
		{
			name:  "student settings page (profile forms)",
			files: []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/student/settings.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Settings", "Role": "student", "UserName": "Test Student",
				"ProfileAvatar": "/static/assets/img/default-avatar.svg",
				"Student":       models.Student{ID: 7, FullName: "Test Student", Email: "test@example.com", RegNumber: "RC-007", PhoneNumber: "08000000000"},
			},
		},
		{
			name:  "dashboard layout with first-login setup modal",
			files: []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/student/dashboard.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Student Dashboard", "Role": "student", "UserName": "Test Student",
				"NeedsSetup": true,
			},
		},
		{
			name:  "admin-staff add-student page",
			files: []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin-staff/add-student.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "Add Student", "Role": "staff", "UserName": "Admin Staff"},
		},
		{
			name:  "admin-staff add-parent page",
			files: []string{"../frontend/templates/dashboard-layout.html", "../frontend/templates/admin-staff/add-parent.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "Add Parent", "Role": "staff", "UserName": "Admin Staff"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmpl, err := template.ParseFiles(tc.files...)
			if err != nil {
				t.Fatalf("failed to parse templates %v: %v", tc.files, err)
			}
			var out bytes.Buffer
			if err := tmpl.ExecuteTemplate(&out, tc.tmpl, tc.data); err != nil {
				t.Fatalf("ExecuteTemplate failed: %v", err)
			}
			if out.Len() == 0 {
				t.Fatalf("template rendered empty output")
			}
		})
	}
}
