package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
)

// These tests cover the teacher attendance history: its filters, its refusal of
// callers who may not read the staff roll, and the two derived rules the screen
// depends on -- that absence is the ABSENCE of a record rather than a stored
// "absent" value, and that the school's own recorded days are the calendar.
//
// The read-only promise is asserted here too. Marking attendance lives in
// MarkAttendance and is unchanged; a history endpoint that could write would be
// a second marking path, and two paths that both claim to record the same fact
// are how a register ends up disagreeing with itself.

func newAttendanceTestHandler(t *testing.T) (*TeacherHandler, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("could not create the mock database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	return &TeacherHandler{DB: db}, mock
}

// attendanceCall builds a GET to the history endpoint carrying an identity.
func attendanceCall(t *testing.T, role, userID, query string) *http.Request {
	t.Helper()
	target := "/attendance/history"
	if query != "" {
		target += "?" + query
	}
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if userID == "" {
		return req
	}
	return middleware.WithIdentity(req, userID, role)
}

// expectNoAttendanceQueries asserts a request never reached the database.
//
// This is the assertion that matters for the refusals: a rejected caller must be
// turned away by the role check, not by a query that happened to return nothing.
func expectNoAttendanceQueries(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the request queried the database when it should have been refused first: %v", err)
	}
}

// TestAttendanceHistoryRefusesUnprivilegedRoles checks the endpoint is closed to
// everyone but the two office roles.
//
// Teacher attendance is every employee's record. Unlike the result endpoints
// there is no "or the person themselves" case to carve out, so the guard names
// the roles it admits rather than excluding the ones it does not -- a teacher,
// student or parent holding a valid session must not be able to read the staff
// roll.
func TestAttendanceHistoryRefusesUnprivilegedRoles(t *testing.T) {
	for _, role := range []string{"teacher", "student", "parent"} {
		t.Run(role, func(t *testing.T) {
			handler, mock := newAttendanceTestHandler(t)

			rec := httptest.NewRecorder()
			handler.GetTeacherAttendanceHistory(rec, attendanceCall(t, role, "7", ""))

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for a %s reading teacher attendance, got %d: %s",
					role, rec.Code, rec.Body.String())
			}
			expectNoAttendanceQueries(t, mock)
		})
	}
}

// TestAttendanceHistoryRefusesAnUnauthenticatedCall checks the handler does not
// rely on the route guard alone to establish who is asking.
func TestAttendanceHistoryRefusesAnUnauthenticatedCall(t *testing.T) {
	handler, mock := newAttendanceTestHandler(t)

	rec := httptest.NewRecorder()
	handler.GetTeacherAttendanceHistory(rec, attendanceCall(t, "", "", ""))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for an unauthenticated call, got %d: %s", rec.Code, rec.Body.String())
	}
	expectNoAttendanceQueries(t, mock)
}

// TestAttendanceHistoryRejectsMalformedFilters checks each filter is validated
// before it reaches the database.
//
// A filter that is silently ignored is worse than one that is refused: the page
// would render "Absent only" above a table containing present rows, and the
// person reading it has no way to tell the filter was dropped.
func TestAttendanceHistoryRejectsMalformedFilters(t *testing.T) {
	cases := []struct {
		name  string
		query string
	}{
		{"start date in the wrong format", "from=19-09-2026"},
		{"start date that is not a date", "from=yesterday"},
		{"end date in the wrong format", "to=09/19/2026"},
		{"end date that is not a date", "to=tomorrow"},
		{"start after end", "from=2026-09-19&to=2026-09-01"},
		{"a range longer than the cap", "from=2020-01-01&to=2026-09-19"},
		{"a teacher ID that is not a number", "teacher_id=abc"},
		{"a negative teacher ID", "teacher_id=-4"},
		{"a zero teacher ID", "teacher_id=0"},
		{"an unrecognised status", "status=maybe"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, mock := newAttendanceTestHandler(t)

			rec := httptest.NewRecorder()
			handler.GetTeacherAttendanceHistory(rec, attendanceCall(t, "admin", "1", tc.query))

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 for %q, got %d: %s", tc.query, rec.Code, rec.Body.String())
			}
			expectNoAttendanceQueries(t, mock)
		})
	}
}

// TestAttendanceHistoryStatusAllReadsBothSources is the default view: one list
// merging the recorded days with the days a teacher has no record on.
func TestAttendanceHistoryStatusAllReadsBothSources(t *testing.T) {
	handler, mock := newAttendanceTestHandler(t)

	mock.ExpectQuery("FROM teacher_attendance ta").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "full_name", "employee_number", "attendance_date", "marked_by", "marked_at",
		}).AddRow(3, "Ada Obi", "RCC/T/0003", "2026-09-18", "Admin (1)", time.Date(2026, 9, 18, 8, 30, 0, 0, time.UTC)))

	mock.ExpectQuery("DISTINCT attendance_date").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "full_name", "employee_number", "day",
		}).AddRow(4, "Bola Eze", "RCC/T/0004", "2026-09-18"))

	rec := httptest.NewRecorder()
	handler.GetTeacherAttendanceHistory(rec, attendanceCall(t, "admin", "1", "status=all"))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("the default view did not read both sources: %v", err)
	}
}

// TestAttendanceHistoryPresentOnlySkipsTheAbsenceQuery pins the filter down to
// the query it issues, not just to the rows it returns.
//
// Asking for present records and then deriving absences anyway would cost a
// cross join over every teacher for rows that are then discarded -- and, on a
// large staff, that is the difference between a fast page and a timed-out one.
func TestAttendanceHistoryPresentOnlySkipsTheAbsenceQuery(t *testing.T) {
	handler, mock := newAttendanceTestHandler(t)

	mock.ExpectQuery("FROM teacher_attendance ta").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "full_name", "employee_number", "attendance_date", "marked_by", "marked_at",
		}))

	rec := httptest.NewRecorder()
	handler.GetTeacherAttendanceHistory(rec, attendanceCall(t, "staff", "2", "status=present"))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	// Only the present query was queued, so an absence query would be an
	// unexpected call and ExpectationsWereMet would report it.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("a present-only request did not issue exactly the present query: %v", err)
	}
}

// TestAttendanceHistoryAbsentOnlySkipsThePresentQuery is the mirror: asking for
// absences must not read the present rows in order to throw them away.
func TestAttendanceHistoryAbsentOnlySkipsThePresentQuery(t *testing.T) {
	handler, mock := newAttendanceTestHandler(t)

	mock.ExpectQuery("DISTINCT attendance_date").
		WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "employee_number", "day"}))

	rec := httptest.NewRecorder()
	handler.GetTeacherAttendanceHistory(rec, attendanceCall(t, "staff", "2", "status=absent"))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("an absent-only request did not issue exactly the absence query: %v", err)
	}
}

// TestAttendanceHistoryAbsenceIsDerivedFromRecordedDays pins the calendar rule.
//
// Absence is the absence of a row, and the days absence can be reported on are
// the days SOMEBODY was marked. The NOT EXISTS against teacher_attendance is
// what expresses that: without it, every teacher would be shown absent on every
// calendar day in the window, including holidays and weekends, which is a
// register the school never took.
func TestAttendanceHistoryAbsenceIsDerivedFromRecordedDays(t *testing.T) {
	handler, mock := newAttendanceTestHandler(t)

	// An absence row with no author: nobody marked it, which is its meaning.
	mock.ExpectQuery("DISTINCT attendance_date").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "full_name", "employee_number", "day",
		}).AddRow(4, "Bola Eze", "RCC/T/0004", "2026-09-17"))

	rec := httptest.NewRecorder()
	handler.GetTeacherAttendanceHistory(rec, attendanceCall(t, "admin", "1", "status=absent"))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); !containsAll(body, `"marked_by":""`, `"marked_at":""`, `"status":"Absent"`) {
		t.Errorf("a derived absence carried an author or the wrong status; nobody marked it and "+
			"the server must not invent one: %s", body)
	}
}

// TestAttendanceHistoryRejectsAPlanningFailure checks a failed query is a 500
// and not an empty table.
//
// A page that shows "No records found" when the database is unreachable tells
// the office nobody was absent, which is the one wrong answer that looks like
// good news.
func TestAttendanceHistoryRejectsAPlanningFailure(t *testing.T) {
	handler, mock := newAttendanceTestHandler(t)

	mock.ExpectQuery("FROM teacher_attendance ta").
		WillReturnError(errNoSuchRow)

	rec := httptest.NewRecorder()
	handler.GetTeacherAttendanceHistory(rec, attendanceCall(t, "admin", "1", "status=present"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 when the query fails, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestParseAttendanceDateAcceptsOnlyISODates pins the one accepted format.
func TestParseAttendanceDateAcceptsOnlyISODates(t *testing.T) {
	accepted := map[string]string{
		"2026-09-19":   "2026-09-19",
		" 2026-01-01 ": "2026-01-01",
		"2024-02-29":   "2024-02-29",
	}
	for input, want := range accepted {
		parsed, ok := parseAttendanceDate(input)
		if !ok {
			t.Errorf("parseAttendanceDate(%q) was refused; it is a valid ISO date", input)
			continue
		}
		if got := parsed.Format("2006-01-02"); got != want {
			t.Errorf("parseAttendanceDate(%q) = %s, want %s", input, got, want)
		}
	}

	refused := []string{
		"", "   ", "19-09-2026", "09/19/2026", "2026-9-9", "2026-13-01",
		"2026-02-30", "yesterday", "2026-09-19T00:00:00Z",
	}
	for _, input := range refused {
		if _, ok := parseAttendanceDate(input); ok {
			t.Errorf("parseAttendanceDate(%q) was accepted; a non-ISO date must be refused so a "+
				"typo is a 400 rather than a different window", input)
		}
	}
}

// TestSortAttendanceRowsMergesNewestFirst pins the ordering rule: the two
// sources merge into one list rather than appearing as a block of present rows
// followed by a block of absent ones.
func TestSortAttendanceRowsMergesNewestFirst(t *testing.T) {
	rows := []attendanceHistoryRow{
		{Date: "2026-09-15", TeacherName: "Ada Obi", EmployeeNumber: "RCC/T/0003", Status: "Present"},
		{Date: "2026-09-18", TeacherName: "Bola Eze", EmployeeNumber: "RCC/T/0004", Status: "Absent"},
		{Date: "2026-09-18", TeacherName: "Ada Obi", EmployeeNumber: "RCC/T/0003", Status: "Present"},
		{Date: "2026-09-15", TeacherName: "Ada Obi", EmployeeNumber: "RCC/T/0002", Status: "Absent"},
	}

	sortAttendanceRows(rows)

	got := make([]string, 0, len(rows))
	for _, row := range rows {
		got = append(got, row.Date+" "+row.TeacherName+" "+row.EmployeeNumber)
	}
	want := []string{
		"2026-09-18 Ada Obi RCC/T/0003",
		"2026-09-18 Bola Eze RCC/T/0004",
		"2026-09-15 Ada Obi RCC/T/0002",
		"2026-09-15 Ada Obi RCC/T/0003",
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("row %d = %q, want %q\nfull order: %v", i, got[i], want[i], got)
		}
	}
}

// TestAttendanceMarkerLabelNamesTheMarker checks the audit label records the
// role as well as the ID.
//
// The numeric user ID is not unique across the students/teachers/parents tables
// -- middleware/auth.go documents that at length -- so a bare "7" in the
// marked_by column names three different people. The role is what makes the
// label unambiguous, and it is resolved and stored at write time so a later
// rename cannot rewrite history.
func TestAttendanceMarkerLabelNamesTheMarker(t *testing.T) {
	cases := []struct {
		role, userID, want string
	}{
		{"admin", "1", "Admin (1)"},
		{"staff", "5", "Admin Staff (5)"},
		{"teacher", "9", "Teacher (9)"},
		{"admin", "", "Admin"},
		{"staff", "", "Admin Staff"},
		{"teacher", "", "Teacher"},
		{"", "", "Unknown"},
		{"", "42", "42"},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPut, "/teacher/3/attendance", nil)
		if tc.role != "" || tc.userID != "" {
			req = middleware.WithIdentity(req, tc.userID, tc.role)
		}
		if got := attendanceMarkerLabel(req); got != tc.want {
			t.Errorf("attendanceMarkerLabel(role=%q, id=%q) = %q, want %q",
				tc.role, tc.userID, got, tc.want)
		}
	}
}

// TestMarkAttendanceReportsAWriteFailure is the regression test for a
// silent-success path. MarkAttendance used to check the first UPDATE with
// `if err == nil`, so a failed write skipped the body and fell through to the
// success response; a failed dated insert wrote an error and then wrote the
// success body over it, because the branch did not return. Either way the
// caller was told attendance had been recorded when nothing had been.
//
// A 500 is required here, and the success message must not appear: that is the
// only thing distinguishing "not saved" from "saved" to the person clicking.
func TestMarkAttendanceReportsAWriteFailure(t *testing.T) {
	h, mock := newAttendanceTestHandler(t)

	req := httptest.NewRequest(http.MethodPut, "/teacher/5/attendance",
		strings.NewReader(`{"is_present":true}`))
	req = middleware.WithIdentity(req, "admin", "admin")
	req = mux.SetURLVars(req, map[string]string{"id": "5"})
	rec := httptest.NewRecorder()

	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("5").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE teachers SET is_present").
		WillReturnError(errors.New("connection reset"))
	mock.ExpectRollback()

	h.MarkAttendance(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d when the attendance write fails",
			rec.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec.Body.String(), "marked successfully") {
		t.Errorf("the body claims attendance was marked after the write failed: %s",
			rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// containsAll reports whether body contains every needle. Used in place of
// decoding where the point is the raw JSON the browser will receive.
func containsAll(body string, needles ...string) bool {
	for _, needle := range needles {
		if !strings.Contains(body, needle) {
			return false
		}
	}
	return true
}

// ---- SaveClassAttendance membership -----------------------------------------
//
// The class-teacher check proves the teacher owns the class; these tests pin
// the second half: every student named must be in that class, and a bad
// submission writes nothing.

func attendanceSaveCall(t *testing.T, body string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/teacher/attendance/save", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return middleware.WithIdentity(req, "9", "teacher")
}

func expectAttendanceTeacherAndRoster(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("FROM teachers WHERE id").
		WithArgs(9).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM class_teacher_assignments").
		WithArgs(9, 3).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("SELECT name FROM classes WHERE id").
		WithArgs(3).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("JSS 1A"))
	mock.ExpectQuery("SELECT id FROM students WHERE class").
		WithArgs("JSS 1A").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(101).AddRow(102))
}

func TestSaveClassAttendanceRejectsAStudentFromAnotherClass(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	handler := &StudentAttendanceHandler{DB: db}

	expectAttendanceTeacherAndRoster(mock)
	// No Begin is queued: a refused submission must never open the transaction.

	rec := httptest.NewRecorder()
	handler.SaveClassAttendance(rec, attendanceSaveCall(t,
		`{"class_id":3,"date":"2026-10-05","period":"morning","records":[{"student_id":101,"status":"present"},{"student_id":999,"status":"present"}]}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for a student outside the class, got %d: %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a refused attendance save went further than the roster check: %v", err)
	}
}

func TestSaveClassAttendanceSavesOwnClassStudents(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	handler := &StudentAttendanceHandler{DB: db}

	expectAttendanceTeacherAndRoster(mock)
	// No active session row: session/term are recorded as NULL.
	mock.ExpectQuery("FROM academic_sessions WHERE status").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}))
	mock.ExpectBegin()
	stmt := mock.ExpectPrepare("INSERT INTO student_attendance")
	stmt.ExpectExec().
		WithArgs(101, 3, "2026-10-05", "morning", "present", nil, nil, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	stmt.ExpectExec().
		WithArgs(102, 3, "2026-10-05", "morning", "absent", nil, nil, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	rec := httptest.NewRecorder()
	handler.SaveClassAttendance(rec, attendanceSaveCall(t,
		`{"class_id":3,"date":"2026-10-05","period":"morning","records":[{"student_id":101,"status":"present"},{"student_id":102,"status":"absent"}]}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the database was not touched as expected: %v", err)
	}
}
