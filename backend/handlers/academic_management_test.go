package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
		mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM teachers WHERE id = \$1 AND role = 'teacher'\)`).
			WithArgs(5).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

		mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM classes WHERE id = \$1\)`).
			WithArgs(2).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

		mock.ExpectExec(`INSERT INTO class_teacher_assignments`).
			WithArgs(5, 2, "1").
			WillReturnResult(sqlmock.NewResult(1, 1))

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
		mock.ExpectQuery(`(?s)SELECT COALESCE\(SUM\(p\.amount_paid\), 0\).*FROM payments p.*WHERE p\.student_id = \$1`).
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
		expectedMsg := "You are unable to view your result. Contact the admin office for more details."
		if res["error"] != expectedMsg {
			t.Errorf("expected error '%s', got '%v'", expectedMsg, res["error"])
		}
	})
}

func TestPhase29_NoticeBoardSevenDayExpiration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	fixedNow := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	noticeHandler := &NoticeHandler{DB: db, Now: func() time.Time { return fixedNow }}

	t.Run("Create notice sets 7-day expiration", func(t *testing.T) {
		mock.ExpectQuery(`SELECT full_name, employee_role FROM teachers WHERE id = \$1`).
			WithArgs(5).
			WillReturnRows(sqlmock.NewRows([]string{"full_name", "employee_role"}).AddRow("Mr. David", "Teacher"))

		expectedExpiry := fixedNow.Add(7 * 24 * time.Hour)
		mock.ExpectQuery(`INSERT INTO notices.*RETURNING id`).
			WithArgs("Inter-House Sports", "Registration open for relay race.", "Sports", "all", 5, "Mr. David", "Teacher", false, expectedExpiry).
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
		mock.ExpectQuery(`SELECT COUNT\(\*\) FROM notices WHERE status = 'published' AND expires_at > \$1`).
			WithArgs(fixedNow).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

		mock.ExpectQuery(`SELECT id, subject, content, category, audience, status,.*FROM notices WHERE status = 'published' AND expires_at > \$1.*LIMIT \$2 OFFSET \$3`).
			WithArgs(fixedNow, 10, 0).
			WillReturnRows(sqlmock.NewRows([]string{"id", "subject", "content", "category", "audience", "status", "author_id", "author_name", "author_role", "pinned", "expires_at", "created_at", "updated_at"}).
				AddRow(1, "Active Notice", "Body text", "General", "all", "published", 1, "Admin", "Admin", false, time.Now().Add(24*time.Hour), time.Now(), time.Now()))

		req := httptest.NewRequest(http.MethodGet, "/api/notices", nil)
		req = middleware.WithIdentity(req, "1", "admin")
		rec := httptest.NewRecorder()

		noticeHandler.GetNotices(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}
