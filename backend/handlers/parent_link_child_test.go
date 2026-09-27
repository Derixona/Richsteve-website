package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
)

// Adding a child to a parent, from the admin side.
//
// The capability was never missing from the backend: POST /parent/link-child has
// existed, guarded to admin and staff, writing a row into parent_children. What
// was missing was any caller. Nothing in the frontend referenced the route, so
// the office had no way to attach a second child to a parent already on file --
// the same gap RegisterParent had for a second registration.
//
// These tests cover the endpoint the new "Add Child" action calls. Two things
// about it are worth stating, because they are what the tests below are for:
//
//   - It adds a row. It does not create a parent, duplicate a parent, change a
//     password, or touch the student's own record.
//   - A child who is already linked is TOLD so. The insert is idempotent
//     (ON CONFLICT DO NOTHING), so before this the second attempt answered
//     "Child linked successfully" having written nothing, and the admin's only
//     clue was that the count had not moved.

// newLinkChildHandler wires a parent handler to a mocked database.
func newLinkChildHandler(t *testing.T) (*ParentHandler, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("could not create the mock database: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		db.Close()
	})

	return &ParentHandler{DB: db}, mock
}

// linkChildRequest is the POST the Add Child action makes, as the given role.
func linkChildRequest(t *testing.T, role string, parentID, studentID int) *http.Request {
	t.Helper()
	body := `{"parent_id":` + itoa(parentID) + `,"student_id":` + itoa(studentID) + `}`
	req := httptest.NewRequest(http.MethodPost, "/parent/link-child", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return middleware.WithIdentity(req, "1", role)
}

// expectParentExists queues the existence check the handler makes before it will
// touch the relationship.
func expectParentExists(mock sqlmock.Sqlmock, parentID int) {
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM parents WHERE id = \$1`).
		WithArgs(parentID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
}

// expectActiveStudentExists queues the student lookup. The handler reads the
// same predicate GetParentChildren lists with, so a link it accepts is one the
// children list will then show.
func expectActiveStudentExists(mock sqlmock.Sqlmock, studentID int) {
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM students WHERE id = \$1 AND is_active = TRUE`).
		WithArgs(studentID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
}

// expectNotYetLinked queues the duplicate check.
func expectNotYetLinked(mock sqlmock.Sqlmock, parentID, studentID int, linked bool) {
	count := 0
	if linked {
		count = 1
	}
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM parent_children WHERE parent_id = \$1 AND student_id = \$2`).
		WithArgs(parentID, studentID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
}

// expectLinkInsert is the one write. It goes through ParentService, which
// re-checks that both rows exist before inserting -- so the two lookups below
// are expected here rather than being redundant with the ones above.
func expectLinkInsert(mock sqlmock.Sqlmock, parentID, studentID int) {
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM parents WHERE id = \$1`).
		WithArgs(parentID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM students WHERE id = \$1`).
		WithArgs(studentID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectExec(`INSERT INTO parent_children \(parent_id, student_id\) VALUES \(\$1, \$2\) ON CONFLICT \(parent_id, student_id\) DO NOTHING`).
		WithArgs(parentID, studentID).
		WillReturnResult(sqlmock.NewResult(1, 1))
}

// TestAdminCanAddAChildToAParent is the capability the page was missing.
func TestAdminCanAddAChildToAParent(t *testing.T) {
	handler, mock := newLinkChildHandler(t)

	expectParentExists(mock, 7)
	expectActiveStudentExists(mock, 12)
	expectNotYetLinked(mock, 7, 12, false)
	expectLinkInsert(mock, 7, 12)

	rec := httptest.NewRecorder()
	handler.LinkParentToChild(rec, linkChildRequest(t, "admin", 7, 12))

	if rec.Code != http.StatusOK {
		t.Fatalf("an admin adding a child was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}
	if body := rec.Body.String(); !strings.Contains(body, "Child linked successfully") {
		t.Errorf("the response does not confirm the link: %s", body)
	}
}

// TestAdminStaffCanAddAChildToAParent. Admin staff run the office; the route
// admits both, and the handler re-checks the same pair.
func TestAdminStaffCanAddAChildToAParent(t *testing.T) {
	handler, mock := newLinkChildHandler(t)

	expectParentExists(mock, 7)
	expectActiveStudentExists(mock, 12)
	expectNotYetLinked(mock, 7, 12, false)
	expectLinkInsert(mock, 7, 12)

	rec := httptest.NewRecorder()
	handler.LinkParentToChild(rec, linkChildRequest(t, "staff", 7, 12))

	if rec.Code != http.StatusOK {
		t.Fatalf("admin staff adding a child was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}
}

// TestOnlyAdminAndStaffMayAddAChild.
//
// A parent reaching this endpoint would be attaching a child to somebody -- and
// since a link is what grants a parent visibility of that child's results and
// payments, attaching a stranger's child is reading a stranger's records. The
// route already refuses these roles; this asserts the handler does not depend on
// that being true.
//
// No database expectation is queued at all, so a request that got as far as
// touching the database fails the test by running an unexpected statement.
func TestOnlyAdminAndStaffMayAddAChild(t *testing.T) {
	for _, role := range []string{"parent", "student", "teacher", ""} {
		t.Run("role="+role, func(t *testing.T) {
			handler, _ := newLinkChildHandler(t)

			rec := httptest.NewRecorder()
			handler.LinkParentToChild(rec, linkChildRequest(t, role, 7, 12))

			if rec.Code != http.StatusForbidden {
				t.Fatalf("%q adding a child was answered %d, want %d: %s",
					role, rec.Code, http.StatusForbidden, strings.TrimSpace(rec.Body.String()))
			}
		})
	}
}

// TestAnAlreadyLinkedChildIsReportedAsAConflict.
//
// This is the validation message the brief asks for in place of a silent
// duplicate. The insert would be a no-op either way, so the ONLY difference
// between this and a successful add is what the admin is told -- which is
// exactly why it is worth a test: the previous code answered success here.
//
// No INSERT is expected. If the handler attempts one, sqlmock fails the test.
func TestAnAlreadyLinkedChildIsReportedAsAConflict(t *testing.T) {
	handler, mock := newLinkChildHandler(t)

	expectParentExists(mock, 7)
	expectActiveStudentExists(mock, 12)
	expectNotYetLinked(mock, 7, 12, true)

	rec := httptest.NewRecorder()
	handler.LinkParentToChild(rec, linkChildRequest(t, "admin", 7, 12))

	if rec.Code != http.StatusConflict {
		t.Fatalf("linking an already-linked child was answered %d, want %d: %s",
			rec.Code, http.StatusConflict, strings.TrimSpace(rec.Body.String()))
	}
	body := rec.Body.String()
	if !strings.Contains(body, "already linked") {
		t.Errorf("the response does not say the child is already linked, so the admin "+
			"cannot tell a duplicate from a failure: %s", body)
	}
	if strings.Contains(body, "success") || strings.Contains(body, "successfully") {
		t.Errorf("the duplicate response reads as a success: %s", body)
	}
}

// TestAddingAChildLeavesTheExistingChildrenAlone.
//
// The whole point of a relation table: a second child is a second row, not a
// replacement. Drives three adds in a row and asserts that every one of them is
// a plain INSERT of its own pair -- no DELETE, no UPDATE, nothing that could
// disturb the rows already there.
//
// sqlmock fails the test on any statement that was not expected, so "the handler
// never issued a DELETE" is a real assertion here rather than an assumption.
// What this does NOT do is prove the rows survive in a live database; the unique
// (parent_id, student_id) key and the cascade behaviour that make that true are
// pinned against the migrations in TestParentChildrenSchemaAllowsManyChildrenPerParent.
func TestAddingAChildLeavesTheExistingChildrenAlone(t *testing.T) {
	handler, mock := newLinkChildHandler(t)

	for _, studentID := range []int{12, 13, 14} {
		expectParentExists(mock, 7)
		expectActiveStudentExists(mock, studentID)
		expectNotYetLinked(mock, 7, studentID, false)
		expectLinkInsert(mock, 7, studentID)

		rec := httptest.NewRecorder()
		handler.LinkParentToChild(rec, linkChildRequest(t, "admin", 7, studentID))
		if rec.Code != http.StatusOK {
			t.Fatalf("adding child %d was answered %d, want %d: %s",
				studentID, rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
		}
	}
}

// TestAddingAChildRejectsAnUnknownParent.
func TestAddingAChildRejectsAnUnknownParent(t *testing.T) {
	handler, mock := newLinkChildHandler(t)

	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM parents WHERE id = \$1`).
		WithArgs(999).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	rec := httptest.NewRecorder()
	handler.LinkParentToChild(rec, linkChildRequest(t, "admin", 999, 12))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("an unknown parent was answered %d, want %d: %s",
			rec.Code, http.StatusNotFound, strings.TrimSpace(rec.Body.String()))
	}
	if body := rec.Body.String(); !strings.Contains(body, "Parent not found") {
		t.Errorf("the response does not name the problem: %s", body)
	}
}

// TestAddingAChildRejectsAnUnknownStudent, and a student the children list would
// not show.
//
// is_active is the predicate GetParentChildren lists with. Linking an inactive,
// graduated or transferred student would answer "linked successfully" and then
// display nothing -- the same silent success as the duplicate above, arriving
// from the other direction.
func TestAddingAChildRejectsAnUnknownStudent(t *testing.T) {
	for _, name := range []string{"no such student", "an inactive student"} {
		t.Run(name, func(t *testing.T) {
			handler, mock := newLinkChildHandler(t)

			expectParentExists(mock, 7)
			mock.ExpectQuery(`SELECT COUNT\(\*\) FROM students WHERE id = \$1 AND is_active = TRUE`).
				WithArgs(999).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

			rec := httptest.NewRecorder()
			handler.LinkParentToChild(rec, linkChildRequest(t, "admin", 7, 999))

			if rec.Code != http.StatusNotFound {
				t.Fatalf("(%s) was answered %d, want %d: %s",
					name, rec.Code, http.StatusNotFound, strings.TrimSpace(rec.Body.String()))
			}
			if body := rec.Body.String(); !strings.Contains(body, "Student not found") {
				t.Errorf("the response does not name the problem: %s", body)
			}
		})
	}
}

// TestAddingAChildRequiresBothIdentifiers. A zero id is refused before any
// lookup, so a malformed body cannot reach a statement that would interpret the
// zero as a real row.
func TestAddingAChildRequiresBothIdentifiers(t *testing.T) {
	for _, body := range []string{
		`{"parent_id":0,"student_id":12}`,
		`{"parent_id":7,"student_id":0}`,
		`{"parent_id":7}`,
	} {
		t.Run(body, func(t *testing.T) {
			handler, _ := newLinkChildHandler(t)

			req := httptest.NewRequest(http.MethodPost, "/parent/link-child", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req = middleware.WithIdentity(req, "1", "admin")

			rec := httptest.NewRecorder()
			handler.LinkParentToChild(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s was answered %d, want %d: %s",
					body, rec.Code, http.StatusBadRequest, strings.TrimSpace(rec.Body.String()))
			}
		})
	}
}

// TestAddingAChildDoesNotLeakTheOtherParentsChildren.
//
// The response is what the admin already knows -- the two ids they sent -- plus
// a confirmation. It carries no child name, no registration number, no class:
// nothing about the parent or the student beyond the identifiers in the request.
func TestAddingAChildDoesNotLeakTheOtherParentsChildren(t *testing.T) {
	handler, mock := newLinkChildHandler(t)

	expectParentExists(mock, 7)
	expectActiveStudentExists(mock, 12)
	expectNotYetLinked(mock, 7, 12, false)
	expectLinkInsert(mock, 7, 12)

	rec := httptest.NewRecorder()
	handler.LinkParentToChild(rec, linkChildRequest(t, "admin", 7, 12))

	body := rec.Body.String()
	for _, leaked := range []string{"full_name", "reg_number", "email", "password", "class"} {
		if strings.Contains(body, leaked) {
			t.Errorf("the response carries %q, which the Add Child action has no use "+
				"for:\n%s", leaked, body)
		}
	}
}
