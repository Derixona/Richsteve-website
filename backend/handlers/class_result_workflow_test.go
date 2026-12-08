package handlers

import (
	"fmt"
	"github.com/DATA-DOG/go-sqlmock"
	"math"
	"net/http"
	"net/http/httptest"
	"school-backend/middleware"
	"strings"
	"testing"
)

func TestPupilMarksRequireBothBoundedNumbers(t *testing.T) {
	ptr := func(v float64) *float64 { return &v }
	for _, tc := range []struct {
		ca, exam *float64
		want     bool
	}{
		{ptr(0), ptr(0), true}, {ptr(30), ptr(70), true}, {ptr(29.5), ptr(65.25), true},
		{nil, ptr(0), false}, {ptr(0), nil, false}, {ptr(-1), ptr(50), false}, {ptr(31), ptr(50), false},
		{ptr(20), ptr(71), false}, {ptr(math.NaN()), ptr(50), false}, {ptr(20), ptr(math.Inf(1)), false},
	} {
		if got := validPupilMark(pupilMark{CA: tc.ca, Exam: tc.exam}); got != tc.want {
			t.Errorf("validPupilMark = %v, want %v", got, tc.want)
		}
	}
}
func TestWorkflowOfficeCannotWriteTeacherMarks(t *testing.T) {
	for _, role := range []string{"admin", "staff", "parent", "student"} {
		w := httptest.NewRecorder()
		r := middleware.WithIdentity(httptest.NewRequest("POST", "/result/workflow/student", strings.NewReader(`{}`)), "7", role)
		(&ResultHandler{}).SaveWorkflowStudent(w, r)
		if w.Code != 403 {
			t.Fatalf("%s wrote marks: %d", role, w.Code)
		}
	}
}
func expectWorkflowTeacherScope(mock sqlmock.Sqlmock, assigned bool) {
	mock.ExpectQuery("SELECT EXISTS.*FROM terms").WithArgs(3, 2).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
	mock.ExpectQuery("SELECT EXISTS.*FROM teachers").WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
	mock.ExpectQuery("SELECT EXISTS.*class_teacher_assignments").WithArgs(7, 1).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(assigned))
}
func TestWorkflowSubjectTeachersCannotReadClassResults(t *testing.T) {
	db, mock := mockDB(t)
	expectWorkflowTeacherScope(mock, false)
	w := httptest.NewRecorder()
	r := middleware.WithIdentity(httptest.NewRequest("GET", "/result/workflow/roster?class_id=1&session_id=2&term_id=3", nil), "7", "teacher")
	(&ResultHandler{DB: db}).WorkflowRoster(w, r)
	if w.Code != 403 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestWorkflowTeacherCannotPublishEvenOwnClass(t *testing.T) {
	db, mock := mockDB(t)
	expectWorkflowTeacherScope(mock, true)
	mock.ExpectQuery("SELECT a.status='active'").WithArgs(2, 1, 3).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
	w := httptest.NewRecorder()
	r := middleware.WithIdentity(httptest.NewRequest("POST", "/result/workflow/transition", strings.NewReader(`{"class_id":1,"session_id":2,"term_id":3,"action":"publish"}`)), "7", "teacher")
	(&ResultHandler{DB: db}).TransitionWorkflow(w, r)
	if w.Code != 403 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestWorkflowRejectsMismatchedTermBeforeReadingMarks(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT EXISTS.*FROM terms").WithArgs(3, 2).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(false))
	w := httptest.NewRecorder()
	r := middleware.WithIdentity(httptest.NewRequest("GET", "/result/workflow/roster?class_id=1&session_id=2&term_id=3", nil), "7", "admin")
	(&ResultHandler{DB: db}).WorkflowRoster(w, r)
	if w.Code != 400 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestWorkflowStaleOfficeReviewRollsBack(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT EXISTS.*FROM terms").WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO class_result_reviews").WillReturnResult(sqlmock.NewResult(1, 0))
	mock.ExpectQuery("SELECT status,version,review_note.*FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"status", "version", "review_note"}).AddRow("submitted", 8, ""))
	mock.ExpectRollback()
	w := httptest.NewRecorder()
	r := middleware.WithIdentity(httptest.NewRequest("POST", "/result/workflow/transition", strings.NewReader(`{"class_id":1,"session_id":2,"term_id":3,"action":"publish","version":7}`)), "admin", "admin")
	(&ResultHandler{DB: db}).TransitionWorkflow(w, r)
	if w.Code != 409 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestLegacyResultAndAdmissionsEndpointsAreRetired(t *testing.T) {
	for _, handler := range []http.HandlerFunc{RetiredAcademicWrite, RetiredAdmissions} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("POST", "/", strings.NewReader(`{}`)))
		if w.Code != 410 {
			t.Fatalf("legacy endpoint available: %d", w.Code)
		}
	}
}
func TestSubjectTeacherMenuHasNoClassOrResultActions(t *testing.T) {
	menu := teacherWorkflowMenu(false, "/teacher/dashboard", "subjects")
	if len(menu) > 5 {
		t.Fatal("too many main links")
	}
	for _, i := range menu {
		if strings.Contains(i.Href, "score-entry") || i.Label == "Classroom" || i.Label == "Results" {
			t.Fatalf("subject teacher sees class tools: %+v", i)
		}
	}
	if !menu[1].Current {
		t.Fatal("assigned subjects must be active")
	}
}

func TestTeacherOnboardingRejectsOfficeEmployeeRoles(t *testing.T) {
	w := httptest.NewRecorder()
	r := middleware.WithIdentity(httptest.NewRequest("POST", "/teacher/register", strings.NewReader(`{"full_name":"Sample Office","email":"office@example.invalid","employee_role":"Admin Staff"}`)), "admin", "admin")
	(&TeacherHandler{}).RegisterTeachers(w, r)
	if w.Code != 400 {
		t.Fatalf("teacher-only onboarding accepted office role: %d", w.Code)
	}
}

func TestPrincipalRemarkRefusesTeacherAndParent(t *testing.T) {
	for _, role := range []string{"teacher", "parent", "student"} {
		w := httptest.NewRecorder()
		r := middleware.WithIdentity(httptest.NewRequest("POST", "/result/workflow/principal-remark", strings.NewReader(`{}`)), "7", role)
		(&ResultHandler{}).SavePrincipalRemark(w, r)
		if w.Code != 403 {
			t.Fatalf("%s wrote Principal remark: %d", role, w.Code)
		}
	}
}
func TestPrincipalRemarkRequiresNonemptyBoundedText(t *testing.T) {
	for _, text := range []string{"", "   ", strings.Repeat("x", 2001)} {
		w := httptest.NewRecorder()
		r := middleware.WithIdentity(httptest.NewRequest("POST", "/result/workflow/principal-remark", strings.NewReader(`{"student_id":1,"remark":"`+text+`"}`)), "admin", "admin")
		(&ResultHandler{}).SavePrincipalRemark(w, r)
		if w.Code != 400 {
			t.Fatalf("invalid remark accepted: %d", w.Code)
		}
	}
}
func TestPrincipalRemarkCannotEditPublishedClass(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT EXISTS.*FROM terms").WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO class_result_reviews").WillReturnResult(sqlmock.NewResult(1, 0))
	mock.ExpectQuery("SELECT status,version,review_note.*FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"status", "version", "review_note"}).AddRow("published", 8, ""))
	mock.ExpectRollback()
	w := httptest.NewRecorder()
	r := middleware.WithIdentity(httptest.NewRequest("POST", "/result/workflow/principal-remark", strings.NewReader(`{"class_id":1,"session_id":2,"term_id":3,"student_id":11,"version":8,"remark":"Good progress."}`)), "admin", "admin")
	(&ResultHandler{DB: db}).SavePrincipalRemark(w, r)
	if w.Code != 409 {
		t.Fatalf("published remark edited: %d", w.Code)
	}
}
func TestWorkflowTeacherCannotUnpublishOwnClass(t *testing.T) {
	db, mock := mockDB(t)
	expectWorkflowTeacherScope(mock, true)
	mock.ExpectQuery("SELECT a.status='active'").WithArgs(2, 1, 3).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
	w := httptest.NewRecorder()
	r := middleware.WithIdentity(httptest.NewRequest("POST", "/result/workflow/transition", strings.NewReader(`{"class_id":1,"session_id":2,"term_id":3,"action":"unpublish"}`)), "7", "teacher")
	(&ResultHandler{DB: db}).TransitionWorkflow(w, r)
	if w.Code != 403 {
		t.Fatalf("teacher unpublished class: %d", w.Code)
	}
}
func TestUnpublishFailureRollsBackBothVisibilityAndState(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("SELECT EXISTS.*FROM terms").WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(true))
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO class_result_reviews").WillReturnResult(sqlmock.NewResult(1, 0))
	mock.ExpectQuery("SELECT status,version,review_note.*FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"status", "version", "review_note"}).AddRow("published", 8, ""))
	mock.ExpectExec("UPDATE result_publications SET status='compiled'").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE results r SET is_published=FALSE").WillReturnError(fmt.Errorf("synthetic write failure"))
	mock.ExpectRollback()
	w := httptest.NewRecorder()
	r := middleware.WithIdentity(httptest.NewRequest("POST", "/result/workflow/transition", strings.NewReader(`{"class_id":1,"session_id":2,"term_id":3,"version":8,"action":"unpublish"}`)), "admin_staff", "staff")
	(&ResultHandler{DB: db}).TransitionWorkflow(w, r)
	if w.Code != 409 {
		t.Fatalf("failed unpublish reported success: %d", w.Code)
	}
}
