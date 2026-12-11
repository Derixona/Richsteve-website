package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
)

func classAccessDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return db, mock
}

func TestClassLeadershipInputIsClassTeacherOnly(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"class teacher needs a class", `{"full_name":"Ada","email":"ada@example.com","employee_role":"Class Teacher"}`},
		{"subject teacher cannot receive leadership", `{"full_name":"Ada","email":"ada@example.com","employee_role":"Subject Teacher","class_id":2}`},
		{"admin staff cannot receive leadership", `{"full_name":"Ada","email":"ada@example.com","employee_role":"Admin Staff","class_id":2}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, _ := classAccessDB(t)
			rec := httptest.NewRecorder()
			(&TeacherHandler{DB: db}).RegisterTeachers(rec, httptest.NewRequest(http.MethodPost, "/teacher/register", strings.NewReader(tc.body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestClassTeacherRegistrationIsAtomic(t *testing.T) {
	for _, outcome := range []string{"success", "occupied", "assignment failure"} {
		t.Run(outcome, func(t *testing.T) {
			noMailTransport(t)
			db, mock := classAccessDB(t)
			mock.ExpectQuery(`SELECT COUNT\(\*\) FROM teachers WHERE email`).WithArgs("ada@example.com").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			mock.ExpectBegin()
			mock.ExpectQuery(`SELECT id FROM classes WHERE id = \$1 FOR UPDATE`).WithArgs(2).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
			mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM class_teacher_assignments WHERE class_id`).WithArgs(2).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(outcome == "occupied"))
			if outcome == "occupied" {
				mock.ExpectRollback()
			} else {
				mock.ExpectQuery(`WITH existing AS`).WillReturnRows(sqlmock.NewRows([]string{"gs"}).AddRow(1))
				mock.ExpectExec(`SAVEPOINT teacher_registration`).WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec(`INSERT INTO teachers`).WithArgs("Ada", "", "ada@example.com", sqlmock.AnyArg(), "", "Class Teacher", "ada@example.com", sqlmock.AnyArg(), true, "teacher", sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(5, 1))
				mock.ExpectQuery(`SELECT id FROM teachers WHERE email`).WithArgs("ada@example.com").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(5))
				assign := mock.ExpectExec(`INSERT INTO class_teacher_assignments`).WithArgs(5, 2, "1")
				if outcome == "assignment failure" {
					assign.WillReturnError(errors.New("assignment unavailable"))
					mock.ExpectRollback()
				} else {
					assign.WillReturnResult(sqlmock.NewResult(1, 1))
					mock.ExpectCommit()
				}
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/teacher/register", strings.NewReader(`{"full_name":"Ada","email":"ada@example.com","employee_role":"Class Teacher","class_id":2}`))
			(&TeacherHandler{DB: db}).RegisterTeachers(rec, middleware.WithIdentity(req, "1", "admin"))
			want := http.StatusConflict
			if outcome == "success" {
				want = http.StatusCreated
			} else if outcome == "assignment failure" {
				want = http.StatusInternalServerError
			}
			if rec.Code != want {
				t.Fatalf("got %d want %d: %s", rec.Code, want, rec.Body.String())
			}
		})
	}
}

func TestExistingClassTeacherCanRepairMissingAssignment(t *testing.T) {
	db, mock := classAccessDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE teachers SET employee_role`).WithArgs("Class Teacher", 5).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT id FROM classes WHERE id = \$1 FOR UPDATE`).WithArgs(2).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
	mock.ExpectExec(`DELETE FROM class_teacher_assignments WHERE teacher_id`).WithArgs(5, 2).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`INSERT INTO class_teacher_assignments`).WithArgs(5, 2, "1").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`DELETE FROM sessions WHERE user_id`).WithArgs("5").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	req := httptest.NewRequest(http.MethodPut, "/teacher/5/role", strings.NewReader(`{"employee_role":"Class Teacher","class_id":2}`))
	req = middleware.WithIdentity(mux.SetURLVars(req, map[string]string{"id": "5"}), "1", "admin")
	rec := httptest.NewRecorder()
	(&TeacherHandler{DB: db}).UpdateTeacherRole(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	// No teacher_assignments DELETE/UPDATE is expected: subjects survive repair.
}

func TestAssignClassTeacherRejectsNonClassTeacher(t *testing.T) {
	db, mock := classAccessDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT EXISTS.*employee_role = 'Class Teacher'`).WithArgs(5).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectRollback()
	req := httptest.NewRequest(http.MethodPost, "/admin/class-teacher-assignment", strings.NewReader(`{"teacher_id":5,"class_id":2}`))
	rec := httptest.NewRecorder()
	NewResultHandler(db).AssignClassTeacher(rec, middleware.WithIdentity(req, "1", "admin"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestClassAttendanceAssignmentResolution(t *testing.T) {
	for _, outcome := range []string{"assigned", "missing", "database failure", "wrong class"} {
		t.Run(outcome, func(t *testing.T) {
			db, mock := classAccessDB(t)
			mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers`).WithArgs(5).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
			path := "/teacher/attendance/records?date=2026-12-07&period=morning"
			if outcome == "wrong class" {
				path += "&class_id=99"
			} else {
				q := mock.ExpectQuery(`SELECT class_id FROM class_teacher_assignments WHERE teacher_id`).WithArgs(5)
				switch outcome {
				case "missing":
					q.WillReturnRows(sqlmock.NewRows([]string{"class_id"}))
				case "database failure":
					q.WillReturnError(errors.New("database unavailable"))
				default:
					q.WillReturnRows(sqlmock.NewRows([]string{"class_id"}).AddRow(2))
				}
			}
			if outcome == "assigned" || outcome == "wrong class" {
				classID := 2
				if outcome == "wrong class" {
					classID = 99
				}
				mock.ExpectQuery(`(?s)SELECT EXISTS.*FROM class_teacher_assignments`).WithArgs(5, classID).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(outcome == "assigned"))
			}
			if outcome == "assigned" {
				mock.ExpectQuery(`SELECT name FROM classes`).WithArgs(2).WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("JSS 1"))
				mock.ExpectQuery(`(?s)SELECT s.id, s.full_name, s.reg_number.*FROM students`).WithArgs("2026-12-07", "morning", "JSS 1").WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "reg_number", "status"}).AddRow(101, "Student One", "RC-001", "present"))
			}
			rec := httptest.NewRecorder()
			req := middleware.WithIdentity(httptest.NewRequest(http.MethodGet, path, nil), "5", "teacher")
			NewStudentAttendanceHandler(db).GetClassAttendanceRecords(rec, req)
			want := http.StatusForbidden
			if outcome == "assigned" {
				want = http.StatusOK
			}
			if outcome == "database failure" {
				want = http.StatusInternalServerError
			}
			if rec.Code != want {
				t.Fatalf("got %d want %d: %s", rec.Code, want, rec.Body.String())
			}
			if outcome == "missing" && !strings.Contains(rec.Body.String(), "Ask the admin") {
				t.Fatalf("missing actionable repair message: %s", rec.Body.String())
			}
		})
	}
}

// Result audit values remain teacher IDs for stable attribution. The review
// response must resolve those IDs to names, including already-saved results.
func TestClassCAReviewResolvesEnteredByName(t *testing.T) {
	db, mock := classAccessDB(t)
	mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers`).WithArgs(5).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`(?s)SELECT EXISTS.*FROM class_teacher_assignments`).WithArgs(5, 2).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`SELECT name FROM classes`).WithArgs(2).WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("JSS 1"))
	mock.ExpectQuery(`SELECT id, name FROM academic_sessions`).WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(1, "2026/2027"))
	mock.ExpectQuery(`SELECT id, name FROM terms`).WithArgs(1).WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(1, "First Term"))
	mock.ExpectQuery(`(?s)SELECT s.id, s.name.*JOIN class_subjects`).WithArgs(2).WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(10, "Mathematics"))
	mock.ExpectQuery(`(?s)SELECT s.id, s.full_name, s.reg_number,.*COALESCE\(NULLIF\(BTRIM\(author.full_name\).*LEFT JOIN teachers author ON author.id::text = BTRIM\(r.entered_by\)`).WithArgs("Mathematics", "2026/2027", "First Term", "JSS 1").WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "reg_number", "ca_score", "exam_score", "total_score", "grade", "entered_by", "status"}).AddRow(101, "Student One", "RC-001", 25, 50, 75, "A", "Mrs Ada Okoro", "prepared"))
	rec := httptest.NewRecorder()
	req := middleware.WithIdentity(httptest.NewRequest(http.MethodGet, "/teacher/ca/class-review?class_id=2", nil), "5", "teacher")
	NewContinuousAssessmentHandler(db).GetClassCAReview(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"entered_by":"Mrs Ada Okoro"`) {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
}
