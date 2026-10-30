package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// Teacher registration must NOT require a subject.
//
// teachers.subject is a single free-text label kept for display. What decides
// which subjects a teacher may enter marks for is teacher_assignments, a
// many-to-many table of (teacher, class, subject) rows, so one teacher holds any
// number of subjects and no teacher holds exactly one by construction. Requiring
// a subject on the registration form asserted a one-teacher-one-subject
// relationship the data model does not have, and it blocked the office from
// registering a teacher before the timetable that gives them their subjects has
// been drawn up.
//
// These tests drive the real handler, because the form and the handler have to
// agree: the field being gone from admin/registration.html is only half of it
// (frontend_conventions_test.go checks that half).

// noMailTransport blanks every mail setting so a send fails on missing
// configuration instead of reaching the network. The handler treats a failed
// send as a warning and still reports the account as created, which is what the
// assertions below rely on.
func noMailTransport(t *testing.T) {
	t.Helper()
	t.Setenv("MAIL_PROVIDER", "")
	t.Setenv("BREVO_API_KEY", "")
	t.Setenv("SMTP_HOST", "")
}

// teacherRegistrationBody is the payload admin/registration.html posts.
func teacherRegistrationBody(t *testing.T, subject string) string {
	t.Helper()
	payload := map[string]string{
		"full_name":     "Ada Okoro",
		"phone_number":  "08030000000",
		"email":         "ada.okoro@example.com",
		"employee_role": "Subject Teacher",
	}
	if subject != "" {
		payload["subject"] = subject
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("could not encode the registration payload: %v", err)
	}
	return string(encoded)
}

// TestTeacherRegistrationSucceedsWithoutASubject is the regression.
//
// The assertion that matters is not just the status: it is that registration
// reached the database at all. If the subject were required again, the handler
// would refuse with a 400 before touching the database, and the queued
// expectations below would go unmet.
func TestTeacherRegistrationSucceedsWithoutASubject(t *testing.T) {
	noMailTransport(t)

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("registration without a subject did not reach the database: %v", err)
		}
		db.Close()
	})

	handler := &TeacherHandler{DB: db}

	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM teachers WHERE email = \$1`).
		WithArgs("ada.okoro@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`WITH existing AS`).
		WillReturnRows(sqlmock.NewRows([]string{"gs"}).AddRow(1))
	// The subject is the fifth argument. An empty string here is the point: the
	// column accepts it, and nothing downstream treats a blank subject as
	// "unassigned teacher".
	mock.ExpectExec(`INSERT INTO teachers`).
		WithArgs("Ada Okoro", "08030000000", "ada.okoro@example.com", sqlmock.AnyArg(),
			"", "Subject Teacher", "ada.okoro@example.com", sqlmock.AnyArg(),
			true, "teacher", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))

	req := httptest.NewRequest(http.MethodPost, "/teacher/register",
		strings.NewReader(teacherRegistrationBody(t, "")))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.RegisterTeachers(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("registering a teacher without a subject was answered %d, want %d: %s",
			rec.Code, http.StatusCreated, strings.TrimSpace(rec.Body.String()))
	}
	if body := strings.ToLower(rec.Body.String()); strings.Contains(body, "subject") {
		t.Errorf("the response still talks about a subject: %s", rec.Body.String())
	}
}

// TestTeacherRegistrationStillAcceptsASubject keeps the change from becoming a
// removal: the field is optional, not gone. An office that knows a teacher's
// subject can still record it at registration.
func TestTeacherRegistrationStillAcceptsASubject(t *testing.T) {
	noMailTransport(t)

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		db.Close()
	})

	handler := &TeacherHandler{DB: db}

	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM teachers WHERE email = \$1`).
		WithArgs("ada.okoro@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`WITH existing AS`).
		WillReturnRows(sqlmock.NewRows([]string{"gs"}).AddRow(1))
	mock.ExpectExec(`INSERT INTO teachers`).
		WithArgs("Ada Okoro", "08030000000", "ada.okoro@example.com", sqlmock.AnyArg(),
			"Mathematics", "Subject Teacher", "ada.okoro@example.com", sqlmock.AnyArg(),
			true, "teacher", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))

	req := httptest.NewRequest(http.MethodPost, "/teacher/register",
		strings.NewReader(teacherRegistrationBody(t, "  Mathematics  ")))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.RegisterTeachers(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("registering a teacher with a subject was answered %d, want %d: %s",
			rec.Code, http.StatusCreated, strings.TrimSpace(rec.Body.String()))
	}
}

// TestTeacherRegistrationStillRequiresNameAndEmail is the guard on the other
// side of the change: dropping the subject check must not have dropped the
// checks that matter. No database expectations are queued, so a validation that
// let this through would fail on the first query it attempted.
func TestTeacherRegistrationStillRequiresNameAndEmail(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("a registration with no email reached the database: %v", err)
		}
		db.Close()
	})

	handler := &TeacherHandler{DB: db}

	req := httptest.NewRequest(http.MethodPost, "/teacher/register",
		strings.NewReader(`{"full_name":"Ada Okoro","phone_number":"08030000000"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.RegisterTeachers(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a registration with no email was answered %d, want %d: %s",
			rec.Code, http.StatusBadRequest, strings.TrimSpace(rec.Body.String()))
	}
}

// ---------------------------------------------------------------------------
// "Subjects Teaching" must be a real count
// ---------------------------------------------------------------------------

// TestTeacherDashboardCountsSubjectsFromAssignments pins the number the teacher's
// dashboard shows. It used to print teachers.subject -- one free-text label -- so
// a teacher who taught four subjects saw one. The figure has to come from
// teacher_assignments, which is the record of what they actually teach.
//
// This checks the wiring statically, in the style parent_page_test.go
// established for page builders: the dashboard handler runs a dozen queries
// against students, payments and feedback before it gets here, and mocking all
// of them would test the mock far more than the count.
func TestTeacherDashboardCountsSubjectsFromAssignments(t *testing.T) {
	body := functionSource(t, "func (h *PageHandler) TeacherDashboard(",
		"the teacher dashboard is expected to show how many subjects the teacher teaches")

	if !strings.Contains(body, "teacher_assignments") {
		t.Error("the teacher dashboard does not read teacher_assignments, so its " +
			"subject count cannot be the teacher's real subjects")
	}
	if !strings.Contains(body, "COUNT(DISTINCT subject_id)") {
		t.Error("the teacher dashboard does not count DISTINCT subject_id, so a teacher " +
			"assigned to two classes for one subject would be shown two subjects")
	}
	if !strings.Contains(body, `"SubjectsTeaching"`) {
		t.Error(`the teacher dashboard does not pass "SubjectsTeaching" to its template`)
	}
	// The count itself must come from the assignments table and not from the
	// free-text label. teachers.subject is still selected in this handler -- it is
	// the teacher's own profile label, shown as such -- so the assertion is on the
	// count's query rather than on every mention of the column.
	if !strings.Contains(body, "COUNT(DISTINCT subject_id) FROM teacher_assignments") {
		t.Error("the teacher's subject count is not a DISTINCT count over " +
			"teacher_assignments.subject_id, so it is not counting what the teacher teaches")
	}

	template, err := os.ReadFile("../../frontend/templates/teacher/dashboard.html")
	if err != nil {
		if os.IsNotExist(err) {
			return // legacy template removed
		}
		t.Fatalf("read the teacher dashboard template: %v", err)
	}
	if !strings.Contains(string(template), "{{ .SubjectsTeaching }}") {
		t.Error("the teacher dashboard template does not render .SubjectsTeaching")
	}
	if strings.Contains(string(template), "{{ .Teacher.Subject }}") {
		t.Error("the teacher dashboard template still renders the single teachers.subject label")
	}
}
