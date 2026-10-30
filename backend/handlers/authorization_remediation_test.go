package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"school-backend/middleware"
)

func withAuth(req *http.Request, role, userID string) *http.Request {
	return middleware.WithIdentity(req, userID, role)
}

// TestStage31_AuthorizationAndAccountIsolation verifies cross-account isolation,
// IDOR/BOLA protections, and role boundaries mandated by Stage 31.1.
func TestStage31_AuthorizationAndAccountIsolation(t *testing.T) {
	t.Run("Student_cannot_access_other_student_record", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/students/999", nil)
		req = withAuth(req, "student", "123")

		if canAccessStudent(nil, req, "999") {
			t.Fatal("expected student 123 to be forbidden from accessing student 999")
		}
		if !canAccessStudent(nil, req, "123") {
			t.Fatal("expected student 123 to be allowed to access their own record")
		}
	})

	t.Run("Teacher_cannot_access_other_teacher_record", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/teachers/888", nil)
		req = withAuth(req, "teacher", "777")

		if canAccessTeacher(req, "888") {
			t.Fatal("expected teacher 777 to be forbidden from accessing teacher 888")
		}
		if !canAccessTeacher(req, "777") {
			t.Fatal("expected teacher 777 to access their own record")
		}
	})

	t.Run("Parent_cannot_access_unlinked_child_record", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("failed to open sqlmock: %v", err)
		}
		defer db.Close()

		mock.ExpectQuery(`SELECT COUNT\(\*\) FROM parent_children WHERE parent_id = \$1 AND student_id = \$2`).
			WithArgs("parent-1", "student-2").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

		req := httptest.NewRequest(http.MethodGet, "/api/students/student-2", nil)
		req = withAuth(req, "parent", "parent-1")

		if canAccessStudent(db, req, "student-2") {
			t.Fatal("expected parent-1 to be forbidden from accessing unlinked child student-2")
		}
	})

	t.Run("Parent_can_access_verified_linked_child", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("failed to open sqlmock: %v", err)
		}
		defer db.Close()

		mock.ExpectQuery(`SELECT COUNT\(\*\) FROM parent_children WHERE parent_id = \$1 AND student_id = \$2`).
			WithArgs("parent-1", "student-1").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

		req := httptest.NewRequest(http.MethodGet, "/api/students/student-1", nil)
		req = withAuth(req, "parent", "parent-1")

		if !canAccessStudent(db, req, "student-1") {
			t.Fatal("expected parent-1 to be permitted to access linked child student-1")
		}
	})

	t.Run("Admin_and_Staff_can_access_any_student_record", func(t *testing.T) {
		reqAdmin := httptest.NewRequest(http.MethodGet, "/api/students/500", nil)
		reqAdmin = withAuth(reqAdmin, "admin", "admin-id")

		if !canAccessStudent(nil, reqAdmin, "500") {
			t.Fatal("expected admin to have access to student 500")
		}

		reqStaff := httptest.NewRequest(http.MethodGet, "/api/students/500", nil)
		reqStaff = withAuth(reqStaff, "staff", "staff-id")

		if !canAccessStudent(nil, reqStaff, "500") {
			t.Fatal("expected staff to have access to student 500")
		}
	})
}

func TestStage31_CAScoreLimitsAndPermissions(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	caHandler := NewContinuousAssessmentHandler(db)

	t.Run("CA_score_greater_than_30_rejected", func(t *testing.T) {
		mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers WHERE id = \$1 AND role = 'teacher'\)`).
			WithArgs(10).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

		body := []byte(`{"student_id": 1, "class_id": 2, "subject_id": 3, "ca_score": 35.0}`)
		req := httptest.NewRequest(http.MethodPost, "/teacher/ca/save", bytes.NewReader(body))
		req = withAuth(req, "teacher", "10")
		rec := httptest.NewRecorder()

		caHandler.SaveStudentCAScore(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request for CA score > 30, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Negative_CA_score_rejected", func(t *testing.T) {
		mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers WHERE id = \$1 AND role = 'teacher'\)`).
			WithArgs(10).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

		body := []byte(`{"student_id": 1, "class_id": 2, "subject_id": 3, "ca_score": -5.0}`)
		req := httptest.NewRequest(http.MethodPost, "/teacher/ca/save", bytes.NewReader(body))
		req = withAuth(req, "teacher", "10")
		rec := httptest.NewRecorder()

		caHandler.SaveStudentCAScore(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 Bad Request for negative CA score, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Teacher_not_assigned_to_subject_rejected_with_403", func(t *testing.T) {
		mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers WHERE id = \$1 AND role = 'teacher'\)`).
			WithArgs(10).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

		// teacherTeachesSubject checks class_teacher_assignments or subject assignment
		mock.ExpectQuery(`SELECT EXISTS\(\s*SELECT 1 FROM teacher_assignments WHERE teacher_id = \$1 AND class_id = \$2 AND subject_id = \$3\s*\)`).
			WithArgs(10, 2, 3).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

		body := []byte(`{"student_id": 1, "class_id": 2, "subject_id": 3, "ca_score": 25.0}`)
		req := httptest.NewRequest(http.MethodPost, "/teacher/ca/save", bytes.NewReader(body))
		req = withAuth(req, "teacher", "10")
		rec := httptest.NewRecorder()

		caHandler.SaveStudentCAScore(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for unassigned subject teacher, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestStage31_11_OnboardRouteAndRoleGuard(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	pageHandler := &PageHandler{DB: db}

	adminOnlyMw := middleware.RequireRole("admin")
	handler := adminOnlyMw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pageHandler.Onboard(w, r)
	}))

	t.Run("Admin_can_access_Onboard", func(t *testing.T) {
		mock.ExpectQuery(`SELECT COALESCE\(avatar_path, ''\) FROM admin_credentials WHERE account_id = \$1`).
			WithArgs("admin").
			WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(""))

		req := httptest.NewRequest(http.MethodGet, "/admin/onboard", nil)
		req = withAuth(req, "admin", "1")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for admin accessing Onboard, got %d", rec.Code)
		}
	})

	disallowedRoles := []string{"staff", "teacher", "student", "parent"}
	for _, role := range disallowedRoles {
		t.Run("Disallowed_role_"+role+"_rejected_from_Onboard", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/admin/onboard", nil)
			req = withAuth(req, role, "99")
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 Forbidden for role %s accessing Onboard, got %d", role, rec.Code)
			}
		})
	}
}
