package services

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

// These tests cover READING the admin remark: the path a student's result page
// and the review screen take.
//
// Writing a remark correctly is only half the feature. The failure that would
// matter most in production is not a remark that fails to save -- it is one that
// saves correctly and then appears against the WRONG TERM, because a family
// would be shown a sentence about a different term's work with nothing on the
// page to suggest it was misplaced. So the assertions here are as much about
// which rows a remark does NOT reach as about the ones it does.

const (
	remarkTestStudentID = 101
	remarkTestClassID   = 3
	remarkTestSessionID = 5
	remarkTestTermID    = 2

	remarkTestClassName   = "JSS 1A"
	remarkTestSessionName = "2026/2027"
	remarkTestTermName    = "First Term"
)

func newMockedResultService(t *testing.T) (*ResultService, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("could not create the mock database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	return NewResultService(db), mock
}

// expectStudentLookup queues the identity lookup StudentTermResult opens with.
func expectStudentLookup(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SELECT full_name, reg_number, avatar_path FROM result_workflow_pupils WHERE student_id").
		WithArgs(remarkTestStudentID, remarkTestClassID, remarkTestSessionID, remarkTestTermID).
		WillReturnRows(sqlmock.NewRows([]string{"full_name", "reg_number", "avatar_path"}).
			AddRow("Ada Obi", "RCC/0001", "avatars/ada.png"))
}

func expectContextNames(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SELECT name FROM classes WHERE id").
		WithArgs(remarkTestClassID).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow(remarkTestClassName))
	mock.ExpectQuery("FROM academic_sessions WHERE id").
		WithArgs(remarkTestSessionID).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow(remarkTestSessionName))
	mock.ExpectQuery("FROM terms WHERE id").
		WithArgs(remarkTestTermID).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow(remarkTestTermName))
}

// expectedSubjectRows is the per-subject grid: every subject the class offers,
// with the score where one exists. It is named to stay clear of the `subjectRows`
// variable inside StudentTermResult, which it mirrors.
func expectedSubjectRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"name", "ca_score", "exam_score", "total_score", "grade", "remark",
		"position", "is_published", "entered", "subject_position", "subject_entries",
	}).
		AddRow("English Language", 18.0, 40.0, 58.0, "C", "Good", 3, true, true, 2, 24).
		AddRow("Mathematics", 25.0, 55.0, 80.0, "A", "Excellent", 3, true, true, 2, 24)
}

func TestStudentTermResultReportsNoRemarkWhenNoneHasBeenWritten(t *testing.T) {
	service, mock := newMockedResultService(t)

	expectStudentLookup(mock)
	expectContextNames(mock)
	mock.ExpectQuery("FROM result_workflow_subjects sub").WillReturnRows(expectedSubjectRows())
	mock.ExpectQuery("COUNT\\(\\*\\) FROM result_workflow_pupils WHERE class_id").WillReturnRows(
		sqlmock.NewRows([]string{"count"}).AddRow(24))
	// The normal state of every result until an admin writes something. A
	// missing row is not an error and must not fail the request: a student
	// whose scores are complete would otherwise see nothing at all because the
	// office had not yet added a sentence.
	mock.ExpectQuery("FROM result_remarks WHERE student_id").
		WillReturnError(sql.ErrNoRows)

	result, err := service.StudentTermResult(remarkTestStudentID, remarkTestClassID, remarkTestSessionID, remarkTestTermID)
	if err != nil {
		t.Fatalf("a result with no remark failed to load: %v", err)
	}

	if result.AdminRemark != "" {
		t.Errorf("admin_remark = %q, want empty", result.AdminRemark)
	}
	if result.RemarkBy != "" || result.RemarkAt != "" {
		t.Errorf("an absent remark reported attribution: by=%q at=%q", result.RemarkBy, result.RemarkAt)
	}
	// The rest of the result is unaffected.
	if len(result.Subjects) != 2 {
		t.Fatalf("the result lost its subjects: got %d, want 2", len(result.Subjects))
	}
	if result.TotalObtained != 138 {
		t.Errorf("total_obtained = %v, want 138", result.TotalObtained)
	}
	if result.ClassSize != 24 {
		t.Errorf("class_size = %d, want 24", result.ClassSize)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the result was not assembled as expected: %v", err)
	}
}

func TestStudentTermResultReturnsTheRemarkAndItsAttribution(t *testing.T) {
	service, mock := newMockedResultService(t)

	expectStudentLookup(mock)
	expectContextNames(mock)
	mock.ExpectQuery("FROM result_workflow_subjects sub").WillReturnRows(expectedSubjectRows())
	mock.ExpectQuery("COUNT\\(\\*\\) FROM result_workflow_pupils WHERE class_id").WillReturnRows(
		sqlmock.NewRows([]string{"count"}).AddRow(24))

	updatedAt := time.Date(2026, time.September, 19, 10, 30, 0, 0, time.UTC)
	mock.ExpectQuery("FROM result_remarks WHERE student_id").
		WillReturnRows(sqlmock.NewRows([]string{"admin_remark", "updated_by", "updated_at"}).
			AddRow("A hard-working term. Keep it up.", "admin_staff", updatedAt))

	result, err := service.StudentTermResult(remarkTestStudentID, remarkTestClassID, remarkTestSessionID, remarkTestTermID)
	if err != nil {
		t.Fatalf("loading the remark failed: %v", err)
	}

	if result.AdminRemark != "A hard-working term. Keep it up." {
		t.Errorf("admin_remark = %q", result.AdminRemark)
	}
	if result.RemarkBy != "admin_staff" {
		t.Errorf("remark_by = %q, want admin_staff", result.RemarkBy)
	}
	if result.RemarkAt != updatedAt.Format(time.RFC3339) {
		t.Errorf("remark_at = %q, want %q", result.RemarkAt, updatedAt.Format(time.RFC3339))
	}
	// The SUBJECT remark is a different field and must not have been disturbed
	// by the admin remark arriving: conflating the two is exactly what putting
	// the admin sentence on `results.remark` would have done.
	for _, subject := range result.Subjects {
		if subject.Subject == "Mathematics" && subject.Remark != "Excellent" {
			t.Errorf("the subject remark became %q; the admin remark must not overwrite it", subject.Remark)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the remark was not loaded as expected: %v", err)
	}
}

// TestStudentTermResultScopesTheRemarkToTheRequestedTerm pins the query's
// binding.
//
// The remark is looked up by ID, not by name, and by all three of student,
// session and term. The args assertion is what makes that concrete: if the
// handler ever looked a remark up by student alone, this test would report the
// extra or differing binding rather than silently passing.
func TestStudentTermResultScopesTheRemarkToTheRequestedTerm(t *testing.T) {
	service, mock := newMockedResultService(t)

	expectStudentLookup(mock)
	expectContextNames(mock)
	mock.ExpectQuery("FROM result_workflow_subjects sub").WillReturnRows(expectedSubjectRows())
	mock.ExpectQuery("COUNT\\(\\*\\) FROM result_workflow_pupils WHERE class_id").WillReturnRows(
		sqlmock.NewRows([]string{"count"}).AddRow(24))
	mock.ExpectQuery("FROM result_remarks WHERE student_id").
		WithArgs(remarkTestStudentID, remarkTestSessionID, remarkTestTermID).
		WillReturnError(sql.ErrNoRows)

	if _, err := service.StudentTermResult(remarkTestStudentID, remarkTestClassID, remarkTestSessionID, remarkTestTermID); err != nil {
		t.Fatalf("loading the result failed: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the remark lookup was not scoped to this student, session and term: %v", err)
	}
}

// TestGetStudentResultsAttachesEachRemarkToItsOwnTerm is the cross-term test on
// the student-facing read.
//
// The student's page groups a term's subject rows together and shows that
// term's remark once, so a remark landing on the wrong rows would print against
// the wrong term's scores. `results` denormalises session and term as text while
// result_remarks keys them by ID, so this test models both sides matching by
// name -- which is the only thing the two tables share.
func TestGetStudentResultsAttachesEachRemarkToItsOwnTerm(t *testing.T) {
	service, mock := newMockedResultService(t)

	results := sqlmock.NewRows([]string{
		"subject", "ca_score", "exam_score", "total_score", "grade", "remark",
		"term", "session", "class", "position", "published_at", "subject_position", "subject_entries",
	}).
		AddRow("Mathematics", 25.0, 55.0, 80.0, "A", "Excellent", "First Term", remarkTestSessionName, remarkTestClassName, 3, time.Now(), 2, 24).
		AddRow("Mathematics", 20.0, 50.0, 70.0, "B", "Very Good", "Second Term", remarkTestSessionName, remarkTestClassName, 5, time.Now(), 4, 24)
	mock.ExpectQuery("FROM results r").
		WithArgs(remarkTestStudentID).
		WillReturnRows(results)

	// A remark written for First Term only.
	mock.ExpectQuery("FROM result_remarks rr").
		WithArgs(remarkTestStudentID).
		WillReturnRows(sqlmock.NewRows([]string{"name", "name", "admin_remark", "teacher_remark"}).
			AddRow(remarkTestSessionName, "First Term", "A hard-working term.", "Keep reading daily."))

	rows, err := service.GetStudentResults(remarkTestStudentID)
	if err != nil {
		t.Fatalf("loading the student's results failed: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d result rows, want 2", len(rows))
	}

	if rows[0]["subject_position"] != 2 || rows[0]["subject_entries"] != 24 || rows[1]["subject_position"] != 4 {
		t.Fatalf("subject standings missing from published response: %+v", rows)
	}
	if rows[0]["teacher_remark"] != "Keep reading daily." || rows[1]["teacher_remark"] != "" {
		t.Fatal("Individual teacher remark did not stay in its term")
	}
	byTerm := map[string]string{}
	for _, row := range rows {
		term, _ := row["term"].(string)
		remark, _ := row["admin_remark"].(string)
		byTerm[term] = remark
	}

	if byTerm["First Term"] != "A hard-working term." {
		t.Errorf("First Term carries %q, want the remark written for it", byTerm["First Term"])
	}
	if byTerm["Second Term"] != "" {
		t.Errorf("Second Term carries %q; a remark written for another term reached it",
			byTerm["Second Term"])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the remarks were not loaded as expected: %v", err)
	}
}

// TestGetStudentResultsStillReturnsScoresWhenTheRemarkLookupFails records the
// decision that a remark is worth less than the scores.
//
// `results` and `result_remarks` are separate tables, so this is a real
// possibility -- the remarks table missing after a partial migration, a
// permission problem, a dropped connection on the second query. The student came
// for their marks, so the page degrades to "no remark" rather than failing with
// no result at all.
func TestGetStudentResultsStillReturnsScoresWhenTheRemarkLookupFails(t *testing.T) {
	service, mock := newMockedResultService(t)

	mock.ExpectQuery("FROM results r").
		WithArgs(remarkTestStudentID).
		WillReturnRows(sqlmock.NewRows([]string{
			"subject", "ca_score", "exam_score", "total_score", "grade", "remark",
			"term", "session", "class", "position", "published_at", "subject_position", "subject_entries",
		}).AddRow("Mathematics", 25.0, 55.0, 80.0, "A", "Excellent", "First Term", remarkTestSessionName, remarkTestClassName, 3, time.Now(), 2, 24))

	mock.ExpectQuery("FROM result_remarks rr").
		WithArgs(remarkTestStudentID).
		WillReturnError(errors.New("relation \"result_remarks\" does not exist"))

	rows, err := service.GetStudentResults(remarkTestStudentID)
	if err != nil {
		t.Fatalf("a failed remark lookup took the whole result down with it: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d result rows, want 1", len(rows))
	}
	if remark, ok := rows[0]["admin_remark"].(string); !ok || remark != "" {
		t.Errorf("admin_remark = %#v, want an empty string rather than a nil or an error", rows[0]["admin_remark"])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the results were not loaded as expected: %v", err)
	}
}
