package handlers

import (
	"database/sql/driver"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
)

// The audit columns on a result row are TEXT, and the value written into them is
// a NUMBER. That pairing is the whole subject of this file.
//
// `results.entered_by` and `results.updated_by` are VARCHAR(100) (migrations 019
// and 004). They hold the numeric teachers.id -- deliberately, and documented in
// the audit-column inventory in helpers/regnumber.go -- so the id has to be
// rendered as text before it reaches the driver.
//
// It was not, on either save path. Both passed the raw `int` from
// authorizeScoreWrite. pgx describes the statement, learns that $12 is varchar
// (OID 1043), finds no encode plan for an int, and fails:
//
//	failed to encode args[11]: unable to encode 1 into text format for
//	varchar (OID 1043): cannot find encode plan
//
// The INSERT never ran, the transaction rolled back, and the teacher was told
// "Failed to save the score for student N". Every score save failed this way.
//
// WHY THE EXISTING TESTS DID NOT CATCH IT. They asserted the argument's VALUE
// (`batchTeacherID`, an int) rather than its TYPE, and sqlmock does not enforce
// PostgreSQL's parameter types -- so the mock was satisfied by exactly the
// argument that made the real driver fail. The tests encoded the bug. And the
// per-row path had no test at all.
//
// These tests assert the TYPE. A matcher that only compared values would be
// satisfied again by a future regression to the int, because sqlmock's converter
// happily carries an int through; requiring a Go `string` at the driver boundary
// is what makes this fail.

// auditArg records the type and value of the argument bound for a result row's
// audit columns.
//
// It always matches, so the handler runs to completion and the test reports the
// type it actually saw rather than an opaque "argument mismatch". The verdict is
// asserted afterwards, where the message can name the pgx error this guards
// against.
type auditArg struct {
	seen    bool
	goType  string
	display string
}

func (a *auditArg) Match(v driver.Value) bool {
	a.seen = true
	switch typed := v.(type) {
	case string:
		a.goType, a.display = "string", strconv.Quote(typed)
	case int64:
		a.goType, a.display = "int64", strconv.FormatInt(typed, 10)+" (an integer)"
	default:
		a.goType, a.display = fmt.Sprintf("%T", v), fmt.Sprint(v)
	}
	return true
}

// requireText is the assertion. It fails with the production error spelled out,
// so a regression is recognisable without re-deriving it from pgx internals.
func (a *auditArg) requireText(t *testing.T) {
	t.Helper()

	if !a.seen {
		t.Fatal("the results INSERT was never reached, so the audit argument could not be " +
			"checked -- the handler must have failed before the write")
	}
	if a.goType == "string" {
		return
	}

	t.Errorf("THE AUDIT ARGUMENT IS %s, NOT A STRING.\n"+
		"  results.entered_by / results.updated_by are VARCHAR(100) and hold the numeric\n"+
		"  teachers.id, so the id must be rendered as text before it reaches the driver.\n"+
		"  The argument supplied was %s.\n\n"+
		"In production this fails at the driver, not here:\n"+
		"  failed to encode args[11]: unable to encode 1 into text format for\n"+
		"  varchar (OID 1043): cannot find encode plan\n"+
		"(pgx numbers args from zero, so args[11] is $12 -- the parameter both audit\n"+
		"columns share.) The INSERT never runs, the transaction rolls back, and the\n"+
		"teacher is told the save failed. Use scoreAuthorLabel(teacherID).",
		a.goType, a.display)
}

// expectResultRowWrite queues the results upsert and captures its audit argument.
func expectResultRowWrite(mock sqlmock.Sqlmock, audit *auditArg,
	studentID int, regNumber, subjectName string, ca, exam, total float64, grade, remark string) {

	mock.ExpectExec("INSERT INTO results").
		WithArgs(studentID, regNumber, subjectName, ca, exam, total, grade, remark,
			batchTermName, batchSessionName, batchClassName, audit).
		WillReturnResult(sqlmock.NewResult(1, 1))
}

// saveSubjectBody is the payload the per-row "Save" posts to /result/save.
func saveSubjectBody(t *testing.T, sessionID, studentID int, ca, exam float64) string {
	t.Helper()

	body := fmt.Sprintf(
		`{"class_id":%d,"session_id":%d,"term_id":%d,"subject_id":10,`+
			`"results":[{"student_id":%d,"ca_score":%g,"exam_score":%g}]}`,
		batchClassID, sessionID, batchTermID, studentID, ca, exam)

	// Guard the payload itself: a hand-built JSON string that silently lost a
	// field would make the handler reject the request, and the test would be
	// checking the rejection rather than the write.
	if strings.Count(body, "{") != 2 {
		t.Fatalf("the save payload is malformed: %s", body)
	}
	return body
}

// TestSaveResultsBatchWritesTheAuditColumnAsText covers the batch path -- the
// "Save All" button.
func TestSaveResultsBatchWritesTheAuditColumnAsText(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	expectTeacherAuthorized(mock, 10)
	expectResultContext(mock)
	expectNotPublished(mock)
	expectRoster(mock, rosterStudent{101, "RCC/0001"})
	expectClassSubjects(mock, classSubject{10, "Mathematics"})

	audit := &auditArg{}
	mock.ExpectBegin()
	expectResultRowWrite(mock, audit, 101, "RCC/0001", "Mathematics", 25, 55, 80, "A", "Excellent")
	mock.ExpectCommit()

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 25, ExamScore: 55})))

	if rec.Code != http.StatusOK {
		t.Fatalf("the batch was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}
	audit.requireText(t)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet database expectations: %v", err)
	}
}

// TestSaveSubjectResultsWritesTheAuditColumnAsText covers the per-row path --
// the "Save" button on a single student's line.
//
// It is a separate test because these are two independent handlers with two
// copies of the same INSERT, and the per-row one had no coverage at all: the
// batch was tested, the single save was not, and both were broken.
func TestSaveSubjectResultsWritesTheAuditColumnAsText(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	expectTeacherAuthorized(mock, 10)
	expectResultContext(mock)
	expectNotPublished(mock)
	expectClassSubjects(mock, classSubject{10, "Mathematics"})

	// The student must be in the selected class, checked inside the transaction.
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT reg_number FROM students WHERE id").
		WithArgs(101, batchClassName).
		WillReturnRows(sqlmock.NewRows([]string{"reg_number"}).AddRow("RCC/0001"))

	audit := &auditArg{}
	expectResultRowWrite(mock, audit, 101, "RCC/0001", "Mathematics", 25, 55, 80, "A", "Excellent")
	mock.ExpectCommit()

	req := httptest.NewRequest(http.MethodPost, "/result/save",
		strings.NewReader(saveSubjectBody(t, batchSessionID, 101, 25, 55)))
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	handler.SaveSubjectResults(rec, middleware.WithIdentity(req, batchUserID, "teacher"))

	if rec.Code != http.StatusOK {
		t.Fatalf("the save was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}
	audit.requireText(t)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet database expectations: %v", err)
	}
}

// TestScoreAuthorLabelRendersTheNumericID pins the conversion itself.
//
// The columns hold the numeric teachers.id as text (helpers/regnumber.go), so
// the label is the decimal rendering of the id -- not a name, and not the
// employee number.
func TestScoreAuthorLabelRendersTheNumericID(t *testing.T) {
	cases := []struct {
		id   int
		want string
	}{
		{1, "1"},
		{9, "9"},
		{142, "142"},
	}
	for _, tc := range cases {
		if got := scoreAuthorLabel(tc.id); got != tc.want {
			t.Errorf("scoreAuthorLabel(%d) = %q, want %q", tc.id, got, tc.want)
		}
	}
}
