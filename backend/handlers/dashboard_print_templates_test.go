package handlers

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"school-backend/middleware"
)

// Synthetic shells for the print regression, including the retained student
// template. This does not enable student authentication or change any routes.
func TestDashboardPrintTemplates(t *testing.T) {
	for _, tc := range []struct{ name, role, path string }{
		{"parent", "parent", "/parent/dashboard?view=payments"},
		{"admin", "admin", "/admin/dashboard?view=payments"},
		{"staff", "staff", "/admin-staff/dashboard?view=payments"},
		{"teacher", "teacher", "/teacher/dashboard"},
		{"student", "student", "/student/dashboard"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := middleware.WithIdentity(httptest.NewRequest("GET", tc.path, nil), "7", tc.role)
			if !renderPortalPage(rec, req, map[string]interface{}{"Title": "Print regression", "ProfileName": "Synthetic Account", "ProfileRoleLabel": tc.role}) || rec.Code != 200 {
				t.Fatalf("render: %d", rec.Code)
			}
			if !strings.Contains(rec.Body.String(), `class="workspace"`) {
				t.Fatal("missing dashboard shell")
			}
			if out := os.Getenv("DASHBOARD_PRINT_SNAPSHOT_DIR"); out != "" {
				if err := os.MkdirAll(out, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(out, tc.name+".html"), rec.Body.Bytes(), 0600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
