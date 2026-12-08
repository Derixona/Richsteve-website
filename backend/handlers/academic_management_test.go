package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPhase29_ClassTeacherAssignmentAndAccess(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	resultHandler := NewResultHandler(db)

	t.Run("Admin can assign a class teacher", func(t *testing.T) {
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers WHERE id = \$1 AND role = 'teacher' AND employee_role = 'Class Teacher'\)`).
			WithArgs(5).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

		mock.ExpectQuery(`SELECT id FROM classes WHERE id = \$1 FOR UPDATE`).
			WithArgs(2).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))

		mock.ExpectExec(`INSERT INTO class_teacher_assignments`).
			WithArgs(5, 2, "1").
			WillReturnResult(sqlmock.NewResult(1, 1))

		mock.ExpectCommit()

		body, _ := json.Marshal(map[string]interface{}{"class_id": 2, "teacher_id": 5})
		req := httptest.NewRequest(http.MethodPost, "/admin/class-teacher-assignment", bytes.NewReader(body))
		req = middleware.WithIdentity(req, "1", "admin")
		rec := httptest.NewRecorder()

		resultHandler.AssignClassTeacher(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Non-admin cannot assign a class teacher", func(t *testing.T) {
		body, _ := json.Marshal(map[string]interface{}{"class_id": 2, "teacher_id": 5})
		req := httptest.NewRequest(http.MethodPost, "/admin/class-teacher-assignment", bytes.NewReader(body))
		req = middleware.WithIdentity(req, "2", "staff")
		rec := httptest.NewRecorder()

		resultHandler.AssignClassTeacher(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for staff, got %d", rec.Code)
		}
	})

	t.Run("Class teacher sees only assigned class via My Class", func(t *testing.T) {
		mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers WHERE id = \$1 AND role = 'teacher'\)`).
			WithArgs(5).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

		mock.ExpectQuery(`SELECT c\.id, c\.name FROM class_teacher_assignments cta JOIN classes c ON c\.id = cta\.class_id WHERE cta\.teacher_id = \$1`).
			WithArgs(5).
			WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(2, "JSS 1"))

		mock.ExpectQuery(`SELECT s\.id, s\.full_name, s\.reg_number, COALESCE\(s\.gender, ''\), s\.class, s\.status,.*FROM students s WHERE s\.class = \$1 AND s\.status = 'active'`).
			WithArgs("JSS 1").
			WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "reg_number", "gender", "class", "status", "has_published"}).
				AddRow(101, "Daniel James", "RCCU/001", "Male", "JSS 1", "active", false))

		req := httptest.NewRequest(http.MethodGet, "/teacher/my-class", nil)
		req = middleware.WithIdentity(req, "5", "teacher")
		rec := httptest.NewRecorder()

		resultHandler.GetMyClass(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
		}

		var res map[string]interface{}
		json.Unmarshal(rec.Body.Bytes(), &res)
		if res["class_name"] != "JSS 1" {
			t.Errorf("expected class_name 'JSS 1', got %v", res["class_name"])
		}
	})

	t.Run("Teacher without class teacher assignment cannot access My Class", func(t *testing.T) {
		mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers WHERE id = \$1 AND role = 'teacher'\)`).
			WithArgs(9).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

		mock.ExpectQuery(`SELECT c\.id, c\.name FROM class_teacher_assignments cta JOIN classes c ON c\.id = cta\.class_id WHERE cta\.teacher_id = \$1`).
			WithArgs(9).
			WillReturnRows(sqlmock.NewRows([]string{"id", "name"})) // no rows

		req := httptest.NewRequest(http.MethodGet, "/teacher/my-class", nil)
		req = middleware.WithIdentity(req, "9", "teacher")
		rec := httptest.NewRecorder()

		resultHandler.GetMyClass(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for non-class teacher, got %d", rec.Code)
		}
	})
}

func TestPhase29_ResultPublicationRestrictions(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	resultHandler := NewResultHandler(db)

	t.Run("Admin cannot directly publish results", func(t *testing.T) {
		body, _ := json.Marshal(map[string]interface{}{"class_id": 1, "session_id": 1, "term_id": 1})
		req := httptest.NewRequest(http.MethodPost, "/result/publish", bytes.NewReader(body))
		req = middleware.WithIdentity(req, "1", "admin")
		rec := httptest.NewRecorder()

		resultHandler.PublishResults(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for admin publishing, got %d", rec.Code)
		}
	})

	t.Run("Admin staff cannot directly publish results", func(t *testing.T) {
		body, _ := json.Marshal(map[string]interface{}{"class_id": 1, "session_id": 1, "term_id": 1})
		req := httptest.NewRequest(http.MethodPost, "/result/publish", bytes.NewReader(body))
		req = middleware.WithIdentity(req, "2", "staff")
		rec := httptest.NewRecorder()

		resultHandler.PublishResults(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for admin staff publishing, got %d", rec.Code)
		}
	})

	t.Run("Subject-only teacher cannot publish results", func(t *testing.T) {
		mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers WHERE id = \$1 AND role = 'teacher'\)`).
			WithArgs(5).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

		// Check class teacher assignment -> returns false
		mock.ExpectQuery(`(?s)SELECT EXISTS.*FROM class_teacher_assignments WHERE teacher_id = \$1 AND class_id = \$2`).
			WithArgs(5, 1).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

		body, _ := json.Marshal(map[string]interface{}{"class_id": 1, "session_id": 1, "term_id": 1})
		req := httptest.NewRequest(http.MethodPost, "/result/publish", bytes.NewReader(body))
		req = middleware.WithIdentity(req, "5", "teacher")
		rec := httptest.NewRecorder()

		resultHandler.PublishResults(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for non-class teacher publishing, got %d", rec.Code)
		}
	})
}

func TestPhase29_StudentResultFeeRestriction(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	resultHandler := NewResultHandler(db)

	t.Run("Indebted student is refused result with contact admin office message", func(t *testing.T) {
		mock.ExpectQuery(`SELECT id FROM students WHERE id = \$1`).
			WithArgs("42").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(42))

		// OutstandingForStudent queries
		mock.ExpectQuery(`SELECT COALESCE\(class, ''\) FROM students WHERE id = \$1`).
			WithArgs(42).
			WillReturnRows(sqlmock.NewRows([]string{"class"}).AddRow("JSS 1"))

		mock.ExpectQuery(`SELECT id, name FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1`).
			WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(1, "2026/2027"))

		mock.ExpectQuery(`SELECT id, name FROM terms WHERE session_id = \$1 AND status = 'active' ORDER BY id DESC LIMIT 1`).
			WithArgs(1).
			WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(1, "First Term"))

		// TotalDue query
		mock.ExpectQuery(`(?s)SELECT SUM\(fs\.amount\).*FROM fee_structures fs.*JOIN classes c.*WHERE c\.name = \$1 AND fs\.session_id = \$2 AND fs\.term_id = \$3`).
			WithArgs("JSS 1", 1, 1).
			WillReturnRows(sqlmock.NewRows([]string{"sum"}).AddRow(50000.0))

		// TotalPaid query
		mock.ExpectQuery(`(?s)SELECT COALESCE\(SUM\(p\.fee_amount\), 0\).*FROM payments p.*WHERE p\.student_id = \$1`).
			WithArgs(42, 1, 1, "JSS 1").
			WillReturnRows(sqlmock.NewRows([]string{"sum"}).AddRow(20000.0)) // 30,000 outstanding!

		req := httptest.NewRequest(http.MethodGet, "/result/my-results", nil)
		req = middleware.WithIdentity(req, "42", "student")
		rec := httptest.NewRecorder()

		resultHandler.GetStudentResults(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for indebted student, got %d: %s", rec.Code, rec.Body.String())
		}

		var res map[string]interface{}
		json.Unmarshal(rec.Body.Bytes(), &res)
		expectedMsg := "You are unable to view your result. Contact the admin office for more details. Please contact the school admin to settle your outstanding school fees."
		if res["error"] != expectedMsg {
			t.Errorf("expected error '%s', got '%v'", expectedMsg, res["error"])
		}
		// The structured refusal the results page keys its blurred,
		// contact-the-admin screen on -- and no result data of any kind.
		if res["code"] != "fee_outstanding" {
			t.Errorf("expected code fee_outstanding, got '%v'", res["code"])
		}
		if res["outstanding"] != 30000.0 {
			t.Errorf("expected outstanding 30000, got '%v'", res["outstanding"])
		}
		if strings.Contains(rec.Body.String(), "Mathematics") {
			t.Errorf("an indebted student's refusal must carry no result data: %s", rec.Body.String())
		}
	})
}

// expectFeeClearanceQueued queues OutstandingForStudent's lookups for student
// 42 in JSS 1, 2026/2027 First Term, with the given due/paid figures.
func expectFeeClearanceQueued(mock sqlmock.Sqlmock, due, paid float64) {
	mock.ExpectQuery(`SELECT COALESCE\(class, ''\) FROM students WHERE id = \$1`).
		WithArgs(42).
		WillReturnRows(sqlmock.NewRows([]string{"class"}).AddRow("JSS 1"))
	mock.ExpectQuery(`SELECT id, name FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(1, "2026/2027"))
	mock.ExpectQuery(`SELECT id, name FROM terms WHERE session_id = \$1 AND status = 'active' ORDER BY id DESC LIMIT 1`).
		WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(1, "First Term"))
	mock.ExpectQuery(`(?s)SELECT SUM\(fs\.amount\).*FROM fee_structures fs.*JOIN classes c.*WHERE c\.name = \$1 AND fs\.session_id = \$2 AND fs\.term_id = \$3`).
		WithArgs("JSS 1", 1, 1).
		WillReturnRows(sqlmock.NewRows([]string{"sum"}).AddRow(due))
	mock.ExpectQuery(`(?s)SELECT COALESCE\(SUM\(p\.fee_amount\), 0\).*FROM payments p.*WHERE p\.student_id = \$1`).
		WithArgs(42, 1, 1, "JSS 1").
		WillReturnRows(sqlmock.NewRows([]string{"sum"}).AddRow(paid))
}

// TestStudentWhoHasClearedFeesSeesTheirPublishedResult is the other half of
// the gate: due == paid (approved), so the published marks are released.
func TestStudentWhoHasClearedFeesSeesTheirPublishedResult(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()
	resultHandler := NewResultHandler(db)

	mock.ExpectQuery(`SELECT id FROM students WHERE id = \$1`).
		WithArgs("42").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(42))
	expectFeeClearanceQueued(mock, 50000, 50000)

	mock.ExpectQuery(`FROM results r`).
		WithArgs(42).
		WillReturnRows(sqlmock.NewRows([]string{
			"subject", "ca_score", "exam_score", "total_score", "grade", "remark",
			"term", "session", "class", "position", "published_at", "subject_position", "subject_entries",
		}).AddRow("Mathematics", 25.0, 55.0, 80.0, "A", "Excellent", "First Term", "2026/2027", "JSS 1", nil, nil, 2, 24))
	// Remarks degrade gracefully; an error there must not lose the scores.
	mock.ExpectQuery(`FROM result_remarks rr`).
		WithArgs(42).
		WillReturnError(errors.New("remarks unavailable"))

	req := httptest.NewRequest(http.MethodGet, "/result/my-results", nil)
	req = middleware.WithIdentity(req, "42", "student")
	rec := httptest.NewRecorder()
	resultHandler.GetStudentResults(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for a fee-cleared student, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Mathematics") {
		t.Errorf("fee-cleared student did not receive their result: %s", rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled mock expectations: %v", err)
	}
}

// TestResultGateFailsClosedWhenFeeClearanceCannotBeVerified: if the balance
// lookup itself fails, no marks are released. Releasing them on an assumption
// of payment would make the whole restriction optional whenever the database
// hiccups.
func TestResultGateFailsClosedWhenFeeClearanceCannotBeVerified(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()
	resultHandler := NewResultHandler(db)

	mock.ExpectQuery(`SELECT id FROM students WHERE id = \$1`).
		WithArgs("42").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(42))
	mock.ExpectQuery(`SELECT COALESCE\(class, ''\) FROM students WHERE id = \$1`).
		WithArgs(42).
		WillReturnError(errors.New("connection reset"))
	// No results query queued: nothing may be fetched, let alone returned.

	req := httptest.NewRequest(http.MethodGet, "/result/my-results", nil)
	req = middleware.WithIdentity(req, "42", "student")
	rec := httptest.NewRecorder()
	resultHandler.GetStudentResults(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 when fee clearance cannot be verified, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "Mathematics") {
		t.Errorf("results were released without a verified fee clearance: %s", rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled mock expectations: %v", err)
	}
}

func TestPhase29_NoticeBoardSevenDayExpiration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	noticeHandler := NewNoticeHandler(db)

	t.Run("Create notice sets 7-day expiration", func(t *testing.T) {
		mock.ExpectQuery(`SELECT full_name, employee_role FROM teachers WHERE id = \$1`).
			WithArgs(5).
			WillReturnRows(sqlmock.NewRows([]string{"full_name", "employee_role"}).AddRow("Mr. David", "Teacher"))

		mock.ExpectQuery(`INSERT INTO notices.*RETURNING id`).
			WithArgs("Inter-House Sports", "Registration open for relay race.", "Sports", "all", "published", 5, "Mr. David", "Teacher", false, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(10))

		body, _ := json.Marshal(map[string]interface{}{
			"subject":  "Inter-House Sports",
			"content":  "Registration open for relay race.",
			"category": "Sports",
			"audience": "all",
		})
		req := httptest.NewRequest(http.MethodPost, "/api/notices", bytes.NewReader(body))
		req = middleware.WithIdentity(req, "5", "teacher")
		rec := httptest.NewRecorder()

		noticeHandler.CreateNotice(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201 Created, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Get notices excludes expired notices", func(t *testing.T) {
		mock.ExpectQuery(`SELECT id, subject, content, category, audience, status,.*FROM notices WHERE status = 'published' AND expires_at > NOW\(\).*LIMIT \$1 OFFSET \$2`).
			WithArgs(10, 0).
			WillReturnRows(sqlmock.NewRows([]string{"id", "subject", "content", "category", "audience", "status", "author_id", "author_name", "author_role", "pinned", "expires_at", "created_at", "updated_at"}).
				AddRow(1, "Active Notice", "Body text", "General", "all", "published", 1, "Admin", "Admin", false, time.Now().Add(24*time.Hour), time.Now(), time.Now()))

		mock.ExpectQuery(`SELECT COUNT\(\*\) FROM notices WHERE status = 'published' AND expires_at > NOW\(\)`).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

		req := httptest.NewRequest(http.MethodGet, "/api/notices", nil)
		req = middleware.WithIdentity(req, "1", "admin")
		rec := httptest.NewRecorder()

		noticeHandler.GetNotices(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}
