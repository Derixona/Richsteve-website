package handlers

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"school-backend/middleware"
	"strings"
	"testing"
)

// Optional snapshots contain synthetic accounts only, never credentials.
func TestClassWorkflowTemplates(t *testing.T) {
	for _, tc := range []struct {
		name, role, path string
		class            bool
	}{
		{"class-teacher", "teacher", "/teacher/score-entry", true},
		{"subject-teacher", "teacher", "/teacher/dashboard?view=subjects", false},
		{"subject-bookmark", "teacher", "/teacher/score-entry", false},
		{"own-attendance", "teacher", "/teacher/dashboard?view=own-attendance", false},
		{"office-review", "staff", "/admin-staff/result-entry", false},
		{"admin-review", "admin", "/admin/results", false},
		{"teacher-onboarding", "admin", "/admin/onboard", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := middleware.WithIdentity(httptest.NewRequest("GET", tc.path, nil), "7", tc.role)
			if !renderPortalPage(w, r, map[string]interface{}{"Title": "School workspace", "IsClassTeacher": tc.class, "ProfileName": "Sample Teacher", "ProfileRoleLabel": tc.role}) || w.Code != 200 {
				t.Fatalf("render failed: %d", w.Code)
			}
			body := w.Body.String()
			if strings.Contains(body, "pending-students") || strings.Contains(body, "Register accounts") {
				t.Fatal("obsolete registration UI remains")
			}
			if tc.name == "subject-bookmark" && strings.Contains(body, `data-module="class-result-workflow"`) {
				t.Fatal("subject teacher bookmark mounted result tools")
			}
			if out := os.Getenv("CLASS_WORKFLOW_SNAPSHOT_DIR"); out != "" {
				if err := os.MkdirAll(out, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(out, tc.name+".html"), []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
