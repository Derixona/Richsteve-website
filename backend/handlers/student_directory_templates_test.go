package handlers

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"school-backend/middleware"
	"strings"
	"testing"
)

// Synthetic, credential-free exact-template snapshots for the two school offices.
func TestStudentRegisterTemplates(t *testing.T) {
	for _, tc := range []struct{ name, role, path string }{
		{"admin-students", "admin", "/admin/students"},
		{"staff-students", "staff", "/admin-staff/students"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := middleware.WithIdentity(httptest.NewRequest("GET", tc.path, nil), "7", tc.role)
			w := httptest.NewRecorder()
			if !renderPortalPage(w, r, map[string]interface{}{"Title": "Students", "ProfileName": "Sample Office", "ProfileRoleLabel": "School office"}) || w.Code != 200 {
				t.Fatalf("render failed: %d", w.Code)
			}
			if !strings.Contains(w.Body.String(), `data-module="directory-student"`) {
				t.Fatal("office route no longer mounts the shared student register")
			}
			if out := os.Getenv("STUDENT_REGISTER_SNAPSHOT_DIR"); out != "" {
				if err := os.MkdirAll(out, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(out, tc.name+".html"), w.Body.Bytes(), 0600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
