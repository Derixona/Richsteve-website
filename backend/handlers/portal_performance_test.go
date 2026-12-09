package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"school-backend/middleware"
)

func TestLeanWorkspaceNeverReplacesOverviewOrCrossRoleRoute(t *testing.T) {
	cases := []struct {
		path, view, role string
		want             bool
	}{
		{"/admin/dashboard", "academics", "admin", true}, {"/admin/dashboard", "schedule", "admin", true},
		{"/admin-staff/dashboard", "people", "staff", true}, {"/teacher/dashboard", "classroom", "teacher", true},
		{"/teacher/dashboard", "subjects", "teacher", true}, {"/teacher/dashboard", "own-attendance", "teacher", true},
		{"/teacher/my-class", "", "teacher", true}, {"/teacher/attendance", "", "teacher", true},
		{"/parent/dashboard", "schedule", "parent", true},
		{"/admin/dashboard", "", "admin", false}, {"/admin/dashboard", "unknown", "admin", false},
		{"/admin/dashboard", "academics", "staff", false}, {"/parent/dashboard", "learning", "parent", false},
		{"/parent/dashboard", "payments", "parent", false}, {"/parent/dashboard", "", "parent", false},
		{"/teacher/dashboard", "", "teacher", false}, {"/student/dashboard", "schedule", "student", false},
	}
	for _, tc := range cases {
		if got := lightweightPortalWorkspace(tc.path, tc.view, tc.role); got != tc.want {
			t.Errorf("%s %s %s: %v", tc.path, tc.view, tc.role, got)
		}
	}
}
func TestAdminAndStaffWorkspacesSkipAllHomeMetrics(t *testing.T) {
	for _, role := range []string{"admin", "staff"} {
		t.Run(role, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			account, prefix := "admin", "admin"
			if role == "staff" {
				account, prefix = "admin_staff", "admin-staff"
			}
			mock.ExpectQuery(`SELECT COALESCE\(avatar_path, ''\) FROM admin_credentials`).WithArgs(account).WillReturnRows(sqlmock.NewRows([]string{"avatar_path"}).AddRow(""))
			if role == "admin" {
				mock.ExpectQuery(`SELECT COUNT\(\*\) FROM feedback WHERE status = 'new'`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
			}
			r := middleware.WithIdentity(httptest.NewRequest("GET", "/"+prefix+"/dashboard?view=schedule", nil), "7", role)
			w := httptest.NewRecorder()
			h := &PageHandler{DB: db}
			if role == "admin" {
				h.AdminDashboard(w, r)
			} else {
				h.AdminStaffDashboard(w, r)
			}
			if w.Code != 200 || !strings.Contains(w.Body.String(), `data-module="timetable"`) {
				t.Fatal(w.Code, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), `rel="modulepreload" href="/static/js/portal/timetable.js"`) {
				t.Fatal("current-page module not preloaded")
			}
			if err = mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestTeacherWorkspaceKeepsResponsibilityChecksButSkipsHomeAttendance(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(`SELECT full_name, COALESCE\(avatar_path, ''\), is_first_login FROM teachers`).WithArgs("7").WillReturnRows(sqlmock.NewRows([]string{"name", "avatar", "first"}).AddRow("Subject Teacher", "", false))
	mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers WHERE id = \$1 AND role = 'teacher'\)`).WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM class_teacher_assignments WHERE teacher_id=\$1`).WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	r := middleware.WithIdentity(httptest.NewRequest("GET", "/teacher/dashboard?view=schedule", nil), "7", "teacher")
	w := httptest.NewRecorder()
	(&PageHandler{DB: db}).TeacherDashboard(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `data-module="timetable"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	data := pageIsland(t, w.Body.String())
	if data["IsClassTeacher"] != false {
		t.Fatal("subject teacher gained class role")
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestPreloadPathsAreConstantAndUnknownModulesAreNotPrefetched(t *testing.T) {
	for _, bad := range []string{"../../private", "https://evil.invalid", "", "unknown"} {
		if portalModuleAsset(bad) != "" {
			t.Fatal("untrusted module asset")
		}
	}
	for _, module := range []string{"timetable", "class-result-workflow", "dashboard", "settings"} {
		if asset := portalModuleAsset(module); asset == "" || strings.Contains(asset, "/") {
			t.Fatal("invalid asset", asset)
		}
	}
}

func TestDirectoriesRenderWithoutUnusedLegacyRowHydration(t *testing.T) {
	for _, tc := range []struct {
		path, module string
		handler      func(*PageHandler) func(http.ResponseWriter, *http.Request)
	}{
		{"/admin-staff/students", "directory-student", func(h *PageHandler) func(http.ResponseWriter, *http.Request) { return h.Students }},
		{"/admin-staff/parents", "directory-parent", func(h *PageHandler) func(http.ResponseWriter, *http.Request) { return h.AdminParents }},
	} {
		t.Run(tc.path, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectQuery(`SELECT COALESCE\(avatar_path, ''\) FROM admin_credentials`).WithArgs("admin_staff").WillReturnRows(sqlmock.NewRows([]string{"avatar_path"}).AddRow(""))
			r := middleware.WithIdentity(httptest.NewRequest("GET", tc.path, nil), "7", "staff")
			w := httptest.NewRecorder()
			tc.handler(&PageHandler{DB: db})(w, r)
			if w.Code != 200 || !strings.Contains(w.Body.String(), `data-module="`+tc.module+`"`) {
				t.Fatal(w.Code, w.Body.String())
			}
			if err = mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
