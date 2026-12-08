package handlers

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"school-backend/middleware"
)

// Optional synthetic snapshots exercise the exact production templates in a
// browser without credentials or pupil data. Nothing is written by default.
func TestDashboardThemeTemplates(t *testing.T) {
	cases := []struct{ name, role, path string }{
		{"admin-overview", "admin", "/admin/dashboard"},
		{"staff-overview", "staff", "/admin-staff/dashboard"},
		{"teacher-overview", "teacher", "/teacher/dashboard"},
		{"student-overview", "student", "/student/dashboard"},
		{"parent-overview", "parent", "/parent/dashboard?child_id=11"},
		{"parent-learning", "parent", "/parent/dashboard?view=learning&child_id=11"},
		{"parent-payments", "parent", "/parent/dashboard?view=payments&child_id=11"},
		{"parent-results", "parent", "/parent/result?child_id=11"},
		{"parent-updates", "parent", "/parent/noticeboard"},
		{"parent-account", "parent", "/parent/settings"},
		{"admin-people", "admin", "/admin/dashboard?view=people"},
		{"admin-finance", "admin", "/admin/dashboard?view=finance"},
		{"teacher-classroom", "teacher", "/teacher/dashboard?view=classroom"},
		{"teacher-assessments", "teacher", "/teacher/dashboard?view=assessments"},
	}
	out := os.Getenv("DASHBOARD_THEME_SNAPSHOT_DIR")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			title := "Overview"
			switch tc.name {
			case "parent-results":
				title = "Child results"
			case "parent-updates":
				title = "Updates"
			case "parent-account":
				title = "Account"
			}
			roleLabel := map[string]string{"admin": "Administrator", "staff": "Admin staff", "teacher": "Teacher", "student": "Student", "parent": "Parent"}[tc.role]
			data := map[string]interface{}{
				"Title": title, "ProfileName": "Sample Account", "ProfileRoleLabel": roleLabel, "UserName": "Sample Parent",
				"Children":        []childSummary{{ID: 11, FullName: "Sample Child", Class: "JSS 1", RegNumber: "DEMO-001"}, {ID: 12, FullName: "Sample Sibling", Class: "Primary 3", RegNumber: "DEMO-002"}},
				"SelectedChildID": 11, "ChildName": "Sample Child", "ChildClass": "JSS 1", "Class": "JSS 1",
				"CurrentSession": "2026/2027", "CurrentTerm": "First Term", "Session": "2026/2027", "Term": "First Term",
				"FeeStatus": "UNPAID", "PaymentStatus": "Partly paid", "FeeTotalDue": 100000, "FeeTotalPaid": 60000, "FeeOutstanding": 40000,
				"FeeCollectionMonths": []map[string]interface{}{{"Amount": "₦80,000", "Percent": 80, "FullLabel": "October"}, {"Amount": "₦100,000", "Percent": 100, "FullLabel": "November"}},
				"ClassPopulation":     []map[string]interface{}{{"Count": 30, "Percent": 75, "ClassName": "JSS 1"}, {"Count": 40, "Percent": 100, "ClassName": "JSS 2"}},
				"SubjectScores":       []map[string]interface{}{{"Subject": "Mathematics", "Total": 75, "CA": 25, "Exam": 50, "Grade": "A"}, {"Subject": "English Language", "Total": 65, "CA": 20, "Exam": 45, "Grade": "B"}},
				"TotalStudents":       120, "TotalTeachers": 14, "TeachersPresent": 12, "TotalParents": 85, "NewRegistrations": 3, "PendingPayments": 2,
				"ReadyResults": 8, "PendingReview": 2, "DaysPresent": 24, "SubjectsTeaching": 3, "TotalAmountPaid": "₦240,000.00",
				"Teachers": []interface{}{}, "ProfileAvatar": "/static/assets/img/default-avatar.svg",
			}
			req := middleware.WithIdentity(httptest.NewRequest("GET", tc.path, nil), "7", tc.role)
			rec := httptest.NewRecorder()
			if !renderPortalPage(rec, req, data) || rec.Code != 200 {
				t.Fatalf("render failed: %d %s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if !strings.Contains(body, `href="/static/css/dashboard-theme.css"`) {
				t.Fatal("shared portal theme layer missing")
			}
			if out != "" {
				if err := os.MkdirAll(out, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(out, tc.name+".html"), rec.Body.Bytes(), 0600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	// The fix must not change the public-page stylesheet bundle.
	rec := httptest.NewRecorder()
	renderPublicPage(rec, httptest.NewRequest("GET", "/", nil), map[string]interface{}{"Title": "Welcome"})
	if strings.Contains(rec.Body.String(), `href="/static/css/dashboard-theme.css"`) {
		t.Fatal("dashboard styles leaked onto public pages")
	}
}
