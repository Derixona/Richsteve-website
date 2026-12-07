package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
)

// These tests cover the rule the whole responsibility model rests on: a teacher
// may write marks ONLY for the (class, subject) pairs an administrator has
// granted them, and once a class's results are published nobody may write to
// them at all.
//
// WHY THIS IS TESTED THROUGH THE HANDLER RATHER THAN THE HELPER. teacherTeaches
// Subject is four lines and obviously correct on its own. What is not obvious --
// and what actually went wrong in this codebase -- is whether a handler REMEMBERS
// to call it, and whether it calls it before it writes rather than after. The
// assertions below are therefore about what did NOT happen: a refused batch must
// never open a transaction, because a transaction that opened is a batch that
// could have written.
//
// The admin and staff cases are here rather than in the batch tests because they
// are the deliberate inversion of the old model. Admin staff USED to hold
// /result/save-batch; these cases are what stops that permission creeping back.

// TestSaveResultsBatchRefusesAnUnassignedSubject is the case the assignment
// table exists for: a real teacher, a real class, a real subject -- and no
// assignment connecting them.
//
// The refusal must happen before any write. A batch that authorized per entry
// and wrote as it went would save the subjects the teacher does hold and then
// fail, leaving a half-saved sheet that looks to the teacher like a partial
// success and to the office like a complete one.
func TestSaveResultsBatchRefusesAnUnassignedSubject(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	// Authorized for subject 10 only; the batch also carries 11.
	mock.ExpectQuery("FROM teachers WHERE id").
		WithArgs(batchTeacherID).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM teacher_assignments").
		WithArgs(batchTeacherID, batchClassID, 10).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM teacher_assignments").
		WithArgs(batchTeacherID, batchClassID, 11).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 40},
		scoreEntry{StudentID: 101, SubjectID: 11, CAScore: 15, ExamScore: 35},
	)))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for an unassigned subject, got %d: %s",
			rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a batch for an unassigned subject went further than the authorization "+
			"check: %v", err)
	}
}

// TestSaveResultsBatchRefusesAdminAndStaff is the deliberate inversion of the
// old model, written as a test so it cannot be quietly reverted.
//
// Admin and admin staff used to hold /result/save-batch outright. They now
// review, remark and publish. The refusal happens before the handler touches the
// database at all, which is why no expectations are queued here: any query at
// all would fail the ExpectationsWereMet check below.
func TestSaveResultsBatchRefusesAdminAndStaff(t *testing.T) {
	for _, role := range []string{"admin", "staff"} {
		t.Run(role, func(t *testing.T) {
			handler, mock := newBatchTestHandler(t)

			rec := httptest.NewRecorder()
			handler.SaveResultsBatch(rec, batchCall(t, role, batchUserID, batchBody(t,
				scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 40},
			)))

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for %s entering subject scores, got %d: %s",
					role, rec.Code, strings.TrimSpace(rec.Body.String()))
			}
			if !strings.Contains(rec.Body.String(), "teachers") {
				t.Errorf("the refusal does not say who does enter scores, so an %s reading it "+
					"cannot tell what to do instead: %s", role, strings.TrimSpace(rec.Body.String()))
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("a %s score write reached the database: %v", role, err)
			}
		})
	}
}

// TestSaveResultsBatchRefusesStudentsAndParents checks the refusal is not
// specific to the office roles. A student or parent holding a valid session must
// not be able to submit marks either -- the guard names the role it wants rather
// than the roles it does not.
func TestSaveResultsBatchRefusesStudentsAndParents(t *testing.T) {
	for _, role := range []string{"student", "parent"} {
		t.Run(role, func(t *testing.T) {
			handler, mock := newBatchTestHandler(t)

			rec := httptest.NewRecorder()
			handler.SaveResultsBatch(rec, batchCall(t, role, batchUserID, batchBody(t,
				scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 40},
			)))

			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for a %s writing marks, got %d: %s",
					role, rec.Code, strings.TrimSpace(rec.Body.String()))
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("a %s score write reached the database: %v", role, err)
			}
		})
	}
}

// TestSaveResultsBatchRefusesAPublishedClass checks published results are
// read-only through the batch path.
//
// Publication is class-wide -- PublishResults marks every row for the
// class/session/term at once -- so the presence of a single published row means
// families can already see these marks. Editing one of them afterwards would
// change a result a parent has already read, with nothing to say it changed.
func TestSaveResultsBatchRefusesAPublishedClass(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	expectTeacherAuthorized(mock, 10)
	expectResultContext(mock)
	// The class is published.
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM results`).
		WithArgs(batchClassName, batchSessionName, batchTermName).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4))

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 40},
	)))

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for a published class, got %d: %s",
			rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a batch for a published class went past the publication check: %v", err)
	}
}

// TestTeacherTeachesSubjectFailsClosedOnIncompleteInputs pins the degenerate
// arguments.
//
// The caller refuses the write when this returns false, so the safe direction is
// to answer false and let a support ticket be raised. The alternative -- treating
// a zero class ID as "no restriction" -- would be an authorization check that
// disappears exactly when the data it needs is missing.
func TestTeacherTeachesSubjectFailsClosedOnIncompleteInputs(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	cases := []struct {
		name                 string
		teacher, class, subj int
	}{
		{"no teacher", 0, batchClassID, 10},
		{"negative teacher", -1, batchClassID, 10},
		{"no class", batchTeacherID, 0, 10},
		{"no subject", batchTeacherID, batchClassID, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			allowed, err := teacherTeachesSubject(handler.DB, tc.teacher, tc.class, tc.subj)
			if err != nil {
				t.Fatalf("an incomplete check returned an error rather than a plain refusal: %v", err)
			}
			if allowed {
				t.Error("an incomplete (teacher, class, subject) was treated as authorized; a " +
					"missing ID must refuse the write, not lift the restriction")
			}
		})
	}

	// A nil database is the "not configured" case and must refuse for the same
	// reason: it cannot answer the question, so it must not answer yes.
	allowed, err := teacherTeachesSubject(nil, batchTeacherID, batchClassID, 10)
	if err != nil || allowed {
		t.Errorf("a nil database returned (%v, %v); it must refuse without erroring", allowed, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("an incomplete authorization check queried the database: %v", err)
	}
}

// TestTeacherIDFromRequestRefusesNonTeachers pins the identity half of the rule.
//
// The score-write routes are teacher-only, and this is the helper that turns a
// session into a teachers.id to write into the audit column. A helper that
// resolved an admin -- or a student whose numeric session ID happens to name a
// real teachers row -- would make the route guard look like the only thing
// standing between the office and a class's marks.
func TestTeacherIDFromRequestRefusesNonTeachers(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	for _, role := range []string{"admin", "staff", "student", "parent"} {
		t.Run(role, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/result/save-batch", nil)
			req = middleware.WithIdentity(req, batchUserID, role)

			id, ok := teacherIDFromRequest(handler.DB, req)
			if ok || id != 0 {
				t.Errorf("a %s resolved to teachers.id %d; only a teacher may hold a teaching "+
					"assignment", role, id)
			}
		})
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("resolving a non-teacher identity queried the database: %v", err)
	}
}

// TestTeacherIDFromRequestRefusesANonNumericIdentity checks a session whose user
// ID is not a number is refused rather than defaulting to zero and matching
// whatever row that happens to be.
func TestTeacherIDFromRequestRefusesANonNumericIdentity(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	req := httptest.NewRequest(http.MethodPost, "/result/save-batch", nil)
	req = middleware.WithIdentity(req, "not-a-number", "teacher")

	id, ok := teacherIDFromRequest(handler.DB, req)
	if ok || id != 0 {
		t.Errorf("a non-numeric session identity resolved to teachers.id %d", id)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a malformed identity queried the database: %v", err)
	}
}

// ---- Score entry follows subject assignment ---------------------------------
//
// The responsibility model: a teacher enters CA and exam marks for exactly
// the (class, subject) pairs they are assigned to -- possibly several
// subjects, possibly several classes. A class teacher assigned a subject
// enters that subject's marks through this same gate; class-teacher status
// alone (attendance, CA review, publishing) confers no score-entry rights.

// TestAssignedTeacherEntersCAAndExamForSeveralSubjects is the multi-assignment
// case: one teacher holds Mathematics and English in the batch class, and a
// single batch spanning both subjects is authorized per subject and writes
// CA + exam for each.
func TestAssignedTeacherEntersCAAndExamForSeveralSubjects(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	expectTeacherAuthorized(mock, 10, 11)
	expectResultContext(mock)
	expectNotPublished(mock)
	expectRoster(mock, rosterStudent{101, "RCC/0001"})
	expectClassSubjects(mock, classSubject{10, "Mathematics"}, classSubject{11, "English Language"})

	mock.ExpectBegin()
	expectSavedRow(mock, 101, "RCC/0001", "Mathematics", 20, 45, 65, "B", "Very Good")
	expectSavedRow(mock, 101, "RCC/0001", "English Language", 18, 40, 58, "C", "Good")
	mock.ExpectCommit()

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 45},
		scoreEntry{StudentID: 101, SubjectID: 11, CAScore: 18, ExamScore: 40},
	)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the database was not touched as expected: %v", err)
	}
}

// TestBatchRefusesTheWholeSheetWhenOneSubjectIsUnassigned pins the atomic
// refusal across assignments: authorized for Mathematics but not English, a
// batch carrying both writes NOTHING -- not even the Mathematics rows --
// because the batch is all-or-nothing and a partly-authorized sheet is not a
// thing this endpoint can honour.
func TestBatchRefusesTheWholeSheetWhenOneSubjectIsUnassigned(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	mock.ExpectQuery("FROM teachers WHERE id").
		WithArgs(batchTeacherID).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM teacher_assignments").
		WithArgs(batchTeacherID, batchClassID, 10).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("FROM teacher_assignments").
		WithArgs(batchTeacherID, batchClassID, 11).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	// No Begin queued: nothing may be written.

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 45},
		scoreEntry{StudentID: 101, SubjectID: 11, CAScore: 18, ExamScore: 40},
	)))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for a partially unassigned batch, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a partially unassigned batch went further than the authorization check: %v", err)
	}
}
