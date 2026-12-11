package handlers

import (
	"database/sql"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"school-backend/middleware"
)

func TestTopStudentsRejectsWrongRolesAndInvalidScopesBeforeDB(t *testing.T) {
	for _, role := range []string{"", "student", "parent", "staff", "admin"} {
		rec := httptest.NewRecorder()
		req := middleware.WithIdentity(httptest.NewRequest("GET", "/result/class-top-students?class_id=1&session_id=2&term_id=3", nil), "7", role)
		(&ResultHandler{}).TeacherTopStudents(rec, req)
		if rec.Code != 403 {
			t.Fatal(role, rec.Code)
		}
	}
	for _, query := range []string{"", "?class_id=-1&session_id=2&term_id=3", "?class_id=1&session_id=bad&term_id=3"} {
		rec := httptest.NewRecorder()
		req := middleware.WithIdentity(httptest.NewRequest("GET", "/result/class-top-students"+query, nil), "7", "teacher")
		(&ResultHandler{}).TeacherTopStudents(rec, req)
		if rec.Code != 400 {
			t.Fatal(query, rec.Code)
		}
	}
}

func TestTopStudentsAssignmentAndPublicationGates(t *testing.T) {
	for _, tc := range []struct {
		name, state string
		scopeErr    error
		want        int
	}{
		{"subject only or wrong class", "", sql.ErrNoRows, 403},
		{"draft", "draft", nil, 200}, {"submitted", "submitted", nil, 200}, {"returned", "returned", nil, 200},
		{"private failure", "", errors.New("private DB connection detail"), 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectBegin()
			q := mock.ExpectQuery(regexp.QuoteMeta(teacherTopScopeQuery)).WithArgs(1, 2, 3, 7)
			if tc.scopeErr != nil {
				q.WillReturnError(tc.scopeErr)
				mock.ExpectRollback()
			} else {
				q.WillReturnRows(sqlmock.NewRows([]string{"class", "session", "term", "state"}).AddRow("JSS 1", "2026/2027", "First Term", tc.state))
				mock.ExpectCommit()
			}
			rec := httptest.NewRecorder()
			req := middleware.WithIdentity(httptest.NewRequest("GET", "/result/class-top-students?class_id=1&session_id=2&term_id=3&teacher_id=999", nil), "7", "teacher")
			(&ResultHandler{DB: db}).TeacherTopStudents(rec, req)
			if rec.Code != tc.want || strings.Contains(rec.Body.String(), "private DB") {
				t.Fatal(rec.Code, rec.Body.String())
			}
			if tc.want == 200 && !strings.Contains(rec.Body.String(), `"items":[]`) {
				t.Fatal("unpublished student data escaped")
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("rankings cacheable")
			}
			if err = mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTopStudentsHookOnlyOnClassTeacherOverview(t *testing.T) {
	for _, tc := range []struct {
		role, path  string
		class, want bool
	}{
		{"teacher", "/teacher/dashboard", true, true}, {"teacher", "/teacher/dashboard", false, false},
		{"teacher", "/teacher/dashboard?view=subjects", true, false}, {"parent", "/parent/dashboard", false, false}, {"admin", "/admin/dashboard", false, false},
	} {
		rec := httptest.NewRecorder()
		req := middleware.WithIdentity(httptest.NewRequest("GET", tc.path, nil), "7", tc.role)
		renderPortalPage(rec, req, map[string]interface{}{"Title": "Overview", "IsClassTeacher": tc.class, "ProfileRoleLabel": tc.role, "ProfileName": "Sample Class Teacher"})
		if out := os.Getenv("TOP_STUDENTS_SNAPSHOT_DIR"); out != "" && tc.role == "teacher" && tc.path == "/teacher/dashboard" {
			name := "subject-teacher.html"
			if tc.class {
				name = "class-teacher.html"
			}
			if err := os.MkdirAll(out, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(out, name), rec.Body.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if rec.Code != 200 || strings.Contains(rec.Body.String(), "data-top-students") != tc.want {
			t.Fatal(tc, rec.Code)
		}
	}
}
