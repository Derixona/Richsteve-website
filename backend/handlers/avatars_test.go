package handlers

import (
	"bytes"
	"database/sql"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
)

// These tests cover the authorization that used to not exist at all: uploaded
// avatars lived in a directory the public static route served, so any request
// that named a file got it, authenticated or not. What is checked here is the
// replacement route's decisions, one case per rule in the permission model it
// has to preserve -- own picture, parent/child, teacher/assigned class,
// admin and admin staff.
//
// The other half, that the public static route no longer answers these URLs at
// all, cannot be seen from here and is in main_test.go.

// avatarFixture drives the real AvatarHandler over a real directory.
//
// The handler is exercised through middleware.WithIdentity, which is what that
// helper exists for: it puts the same identity on the request that
// AuthMiddleWare puts there once it has validated a token, so a handler can be
// tested directly rather than by minting a JWT and a session row per case.
type avatarFixture struct {
	t       *testing.T
	db      *sql.DB
	mock    sqlmock.Sqlmock
	handler *AvatarHandler
	root    string
}

func newAvatarFixture(t *testing.T) *avatarFixture {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	root := t.TempDir()
	t.Cleanup(func() {
		// A case that is supposed to be refused before any lookup runs leaves no
		// expectation behind, so an empty expectation set here is not a gap --
		// it is the assertion that nothing was queried. Conversely, an
		// expectation that is never met means a check was skipped.
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		db.Close()
	})

	return &avatarFixture{
		t:       t,
		db:      db,
		mock:    mock,
		root:    root,
		handler: &AvatarHandler{DB: db, UploadDir: root},
	}
}

// avatarBytes is a real one-pixel PNG, so what the handler returns can be
// compared byte for byte with what was asked for and served as an image.
var avatarBytes = func() []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		panic(err)
	}
	return buf.Bytes()
}()

// placeAvatar writes the file an upload would have written and returns the path
// the account row would hold for it.
func (f *avatarFixture) placeAvatar(relative string) string {
	f.t.Helper()

	onDisk := filepath.Join(f.root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(onDisk), 0o755); err != nil {
		f.t.Fatalf("create upload directory: %v", err)
	}
	if err := os.WriteFile(onDisk, avatarBytes, 0o644); err != nil {
		f.t.Fatalf("write avatar: %v", err)
	}
	return "/static/uploads/" + relative
}

// expectOwner queues the lookup that resolves a stored path to its account.
//
// Every case that gets past the identity check runs exactly one of these, so
// the cases below are written as "the file belongs to <role> <id>" and then a
// request from somebody.
func (f *avatarFixture) expectOwner(storedPath, role, id string) {
	f.t.Helper()
	f.mock.ExpectQuery(`FROM students WHERE avatar_path = \$1`).
		WithArgs(storedPath).
		WillReturnRows(sqlmock.NewRows([]string{"owner_role", "owner_id"}).AddRow(role, id))
}

// expectOwnerMissing queues the lookup for a path no account holds.
func (f *avatarFixture) expectOwnerMissing(storedPath string) {
	f.t.Helper()
	f.mock.ExpectQuery(`FROM students WHERE avatar_path = \$1`).
		WithArgs(storedPath).
		WillReturnError(sql.ErrNoRows)
}

// expectTeacher resets the two lookups a teacher's access runs: that the caller
// really is a teachers row, then whether that teacher is assigned to the
// student's class.
func (f *avatarFixture) expectTeacher(teacherID int, isTeacher bool) {
	f.t.Helper()
	f.mock.ExpectQuery(`FROM teachers WHERE id = \$1 AND role = 'teacher'`).
		WithArgs(teacherID).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(isTeacher))
}

func (f *avatarFixture) expectTeaches(studentID, teacherID int, teaches bool) {
	f.t.Helper()
	f.mock.ExpectQuery(`JOIN teacher_assignments ta ON ta.class_id = c.id`).
		WithArgs(studentID, teacherID).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(teaches))
}

func (f *avatarFixture) expectLinked(parentID, studentID int, linked bool) {
	f.t.Helper()
	f.mock.ExpectQuery(`FROM parent_children WHERE parent_id = \$1 AND student_id = \$2`).
		WithArgs(parentID, studentID).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(linked))
}

// get drives the handler as the given identity. An empty userID leaves the
// request unauthenticated, which is what the route would have rejected before
// the handler was reached; the handler is expected to refuse it on its own too.
func (f *avatarFixture) get(requestPath, userID, role string) *httptest.ResponseRecorder {
	f.t.Helper()

	req := httptest.NewRequest(http.MethodGet, requestPath, nil)
	if userID != "" || role != "" {
		req = middleware.WithIdentity(req, userID, role)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeAvatar(rec, req)
	return rec
}

// ---------------------------------------------------------------------------
// Rejected before anything is looked up
// ---------------------------------------------------------------------------

// TestAnUnauthenticatedAvatarRequestIsRefused is the original vulnerability,
// stated as a test: before this change the same request was answered with the
// photograph. No expectation is queued, so this also pins that an anonymous
// request costs no database work.
func TestAnUnauthenticatedAvatarRequestIsRefused(t *testing.T) {
	f := newAvatarFixture(t)
	stored := f.placeAvatar("avatars/student_1_1700000000_me.png")

	rec := f.get(stored, "", "")

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("an unauthenticated request for an uploaded avatar was answered %d, want %d -- "+
			"this is the request that used to return the photograph: %s",
			rec.Code, http.StatusUnauthorized, rec.Body.String())
	}
	if bytes.Contains(rec.Body.Bytes(), avatarBytes) {
		t.Errorf("the refusal carried the picture anyway")
	}
}

// TestAnAvatarPathCannotClimbOutOfTheUploadsDirectory checks the path guard.
// The request never reaches the database, so no expectation is queued: a
// traversal attempt must be refused before it can be matched against anything.
func TestAnAvatarPathCannotClimbOutOfTheUploadsDirectory(t *testing.T) {
	f := newAvatarFixture(t)

	for _, attempt := range []string{
		"/static/uploads/../../etc/passwd",
		"/static/uploads/avatars/../../../../etc/passwd",
		"/static/uploads/./../../../etc/passwd",
	} {
		rec := f.get(attempt, "1", "student")

		if rec.Code != http.StatusNotFound {
			t.Errorf("%q was answered %d, want %d -- a path that climbs out of the uploads "+
				"directory must be refused rather than resolved", attempt, rec.Code, http.StatusNotFound)
		}
	}
}

// ---------------------------------------------------------------------------
// Own picture
// ---------------------------------------------------------------------------

// TestAStudentCanLoadTheirOwnAvatar also covers "a valid avatar still loads":
// the response is checked for the exact bytes on disk and for being served as
// an image, not merely for a 200.
func TestAStudentCanLoadTheirOwnAvatar(t *testing.T) {
	f := newAvatarFixture(t)
	stored := f.placeAvatar("avatars/student_7_1700000000_me.png")
	f.expectOwner(stored, "student", "7")

	rec := f.get(stored, "7", "student")

	if rec.Code != http.StatusOK {
		t.Fatalf("a student loading their own avatar was answered %d, want %d: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
	if got := rec.Body.Bytes(); !bytes.Equal(got, avatarBytes) {
		t.Errorf("the avatar served (%d bytes) is not the avatar on disk (%d bytes)",
			len(got), len(avatarBytes))
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/png") {
		t.Errorf("the avatar was served as %q, so the browser would not render it", ct)
	}
	if rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("Cache-Control is %q, want \"private, no-store\" -- a shared cache must not hold a "+
			"copy of one account's photograph", rec.Header().Get("Cache-Control"))
	}
}

// TestAnAdminStaffTokenCanLoadItsOwnAvatar pins the one account whose id is a
// string rather than a row id. Both admin accounts live in admin_credentials,
// keyed "admin" and "admin_staff", so a self check that compared the role
// against the table name would lock the admin staff out of their own picture.
func TestAnAdminStaffTokenCanLoadItsOwnAvatar(t *testing.T) {
	f := newAvatarFixture(t)
	stored := f.placeAvatar("avatars/admin_staff_1700000000_me.png")
	f.expectOwner(stored, "admin", "admin_staff")

	rec := f.get(stored, "admin_staff", "staff")

	if rec.Code != http.StatusOK {
		t.Fatalf("admin staff loading their own avatar was answered %d, want %d: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
}

// ---------------------------------------------------------------------------
// Another account's picture
// ---------------------------------------------------------------------------

// TestAStudentCannotLoadAnotherStudentsAvatar is the case the audit named
// directly: knowing the filename must not be enough. The expectation is the
// owner lookup alone -- the request is refused as soon as the file is found to
// belong to somebody else, and no relationship is even asked about.
func TestAStudentCannotLoadAnotherStudentsAvatar(t *testing.T) {
	f := newAvatarFixture(t)
	stored := f.placeAvatar("avatars/student_8_1700000000_other.png")
	f.expectOwner(stored, "student", "8")

	rec := f.get(stored, "7", "student")

	if rec.Code != http.StatusForbidden {
		t.Fatalf("a student requesting another student's avatar was answered %d, want %d: %s",
			rec.Code, http.StatusForbidden, rec.Body.String())
	}
	if bytes.Contains(rec.Body.Bytes(), avatarBytes) {
		t.Errorf("the refusal carried the other student's photograph")
	}
}

// TestAStudentCannotLoadATeachersAvatar covers a role reaching outside the one
// relationship it has: a student's pages show no staff photograph anywhere, so
// there is no permission here to preserve.
func TestAStudentCannotLoadATeachersAvatar(t *testing.T) {
	f := newAvatarFixture(t)
	stored := f.placeAvatar("teachers/teacher-4-1700000000.png")
	f.expectOwner(stored, "teacher", "4")

	rec := f.get(stored, "7", "student")

	if rec.Code != http.StatusForbidden {
		t.Fatalf("a student requesting a teacher's avatar was answered %d, want %d: %s",
			rec.Code, http.StatusForbidden, rec.Body.String())
	}
}

// ---------------------------------------------------------------------------
// Parent and child
// ---------------------------------------------------------------------------

// TestAParentCanLoadALinkedChildsAvatar is the permission the parent facing
// pages already rely on: student/result.html draws its child selector with each
// child's avatar, and those children come from parent_children.
func TestAParentCanLoadALinkedChildsAvatar(t *testing.T) {
	f := newAvatarFixture(t)
	stored := f.placeAvatar("avatars/student_9_1700000000_child.png")
	f.expectOwner(stored, "student", "9")
	f.expectLinked(3, 9, true)

	rec := f.get(stored, "3", "parent")

	if rec.Code != http.StatusOK {
		t.Fatalf("a parent loading a linked child's avatar was answered %d, want %d: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
}

func TestAParentCannotLoadAnUnrelatedStudentsAvatar(t *testing.T) {
	f := newAvatarFixture(t)
	stored := f.placeAvatar("avatars/student_9_1700000000_child.png")
	f.expectOwner(stored, "student", "9")
	f.expectLinked(3, 9, false)

	rec := f.get(stored, "3", "parent")

	if rec.Code != http.StatusForbidden {
		t.Fatalf("a parent requesting a student they are not linked to was answered %d, want %d: %s",
			rec.Code, http.StatusForbidden, rec.Body.String())
	}
}

// ---------------------------------------------------------------------------
// Teacher and assigned class
// ---------------------------------------------------------------------------

func TestATeacherCanLoadAStudentTheyTeach(t *testing.T) {
	f := newAvatarFixture(t)
	stored := f.placeAvatar("avatars/student_9_1700000000_pupil.png")
	f.expectOwner(stored, "student", "9")
	f.expectTeacher(2, true)
	f.expectTeaches(9, 2, true)

	rec := f.get(stored, "2", "teacher")

	if rec.Code != http.StatusOK {
		t.Fatalf("a teacher loading an assigned student's avatar was answered %d, want %d: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
}

// TestATeacherCannotLoadAStudentTheyDoNotTeach is the boundary of the rule the
// score sheet already applies: a teacher's roster is one assigned class and
// subject, not the school.
func TestATeacherCannotLoadAStudentTheyDoNotTeach(t *testing.T) {
	f := newAvatarFixture(t)
	stored := f.placeAvatar("avatars/student_9_1700000000_pupil.png")
	f.expectOwner(stored, "student", "9")
	f.expectTeacher(2, true)
	f.expectTeaches(9, 2, false)

	rec := f.get(stored, "2", "teacher")

	if rec.Code != http.StatusForbidden {
		t.Fatalf("a teacher requesting a student they are not assigned to was answered %d, want %d: %s",
			rec.Code, http.StatusForbidden, rec.Body.String())
	}
}

func TestATeacherCanLoadTheirOwnAvatar(t *testing.T) {
	f := newAvatarFixture(t)
	stored := f.placeAvatar("teachers/teacher-2-1700000000.png")
	f.expectOwner(stored, "teacher", "2")

	rec := f.get(stored, "2", "teacher")

	if rec.Code != http.StatusOK {
		t.Fatalf("a teacher loading their own avatar was answered %d, want %d: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
}

// ---------------------------------------------------------------------------
// Admin and admin staff
// ---------------------------------------------------------------------------

// TestTheMainAdminCanLoadAnyAvatar follows the existing model rather than
// widening it: the main admin holds every student, teacher and parent list, and
// both settings pages.
func TestTheMainAdminCanLoadAnyAvatar(t *testing.T) {
	for _, owner := range []struct{ role, id, relative string }{
		{"student", "9", "avatars/student_9_1700000000_pupil.png"},
		{"teacher", "4", "teachers/teacher-4-1700000000.png"},
		{"parent", "3", "parents/parent-3-1700000000.png"},
		{"admin", "admin_staff", "avatars/admin_staff_1700000000_me.png"},
	} {
		t.Run(owner.role+"/"+owner.id, func(t *testing.T) {
			f := newAvatarFixture(t)
			stored := f.placeAvatar(owner.relative)
			f.expectOwner(stored, owner.role, owner.id)

			rec := f.get(stored, "admin", "admin")

			if rec.Code != http.StatusOK {
				t.Fatalf("the main admin loading the %s avatar was answered %d, want %d: %s",
					owner.role, rec.Code, http.StatusOK, rec.Body.String())
			}
		})
	}
}

// TestAdminStaffFollowTheListsTheyAlreadyHave is the admin staff branch, which
// is not the admin branch: staff hold the same student, teacher and parent
// lists and the same result workspace, and do not hold the main admin's
// settings page -- so the admin's own picture is refused.
func TestAdminStaffFollowTheListsTheyAlreadyHave(t *testing.T) {
	for _, c := range []struct {
		name     string
		owner    avatarOwner
		relative string
		want     int
	}{
		{"a student, on the student list and the result workspace", avatarOwner{"student", "9"}, "avatars/student_9_1700000000.png", http.StatusOK},
		{"a teacher, on the teacher list", avatarOwner{"teacher", "4"}, "teachers/teacher-4-1700000000.png", http.StatusOK},
		{"a parent, on the parent list", avatarOwner{"parent", "3"}, "parents/parent-3-1700000000.png", http.StatusOK},
		{"the main admin, whose settings page staff cannot open", avatarOwner{"admin", "admin"}, "avatars/admin_1700000000.png", http.StatusForbidden},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newAvatarFixture(t)
			stored := f.placeAvatar(c.relative)
			f.expectOwner(stored, c.owner.Role, c.owner.ID)

			rec := f.get(stored, "admin_staff", "staff")

			if rec.Code != c.want {
				t.Fatalf("admin staff loading %s was answered %d, want %d: %s",
					c.name, rec.Code, c.want, rec.Body.String())
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Unknown roles and colliding ids
// ---------------------------------------------------------------------------

// TestARoleWithNoRuleCannotLoadAnyAvatar covers the default deny.
//
// Every branch in mayViewAvatar names a role the application actually mints
// (admin, staff, teacher, parent) and a student is refused by falling through
// all of them. Anything else -- a token carrying a role no route grants, or a
// role minted by some future build -- must land on the same refusal rather than
// on the permissive side of a missing case. No relationship query is queued, so
// this also pins that an unknown role is refused without asking the database
// whether it happens to be related to the owner.
func TestARoleWithNoRuleCannotLoadAnyAvatar(t *testing.T) {
	for _, role := range []string{"accountant", "librarian", "adminstrator", " "} {
		t.Run(role, func(t *testing.T) {
			f := newAvatarFixture(t)
			stored := f.placeAvatar("avatars/student_9_1700000000_pupil.png")
			f.expectOwner(stored, "student", "9")

			// The id is the owner's, so this is refused by the role comparison
			// alone -- the "is this my own picture" shortcut must not fire for a
			// role that has no rule at all.
			rec := f.get(stored, "9", role)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("a %q token requesting an avatar was answered %d, want %d: %s",
					role, rec.Code, http.StatusForbidden, rec.Body.String())
			}
			if bytes.Contains(rec.Body.Bytes(), avatarBytes) {
				t.Errorf("the refusal carried the photograph")
			}
		})
	}
}

// TestACollidingIdIsNotProofOfOwnership is the trap the self check has to avoid.
//
// students, teachers and parents each have their own id sequence, so student #5
// and teacher #5 are different people who share a number -- the collision
// handlers/auth.go documents at length. A self check written as
// "userID == owner.ID" alone would hand student #5 the teacher's photograph,
// which is exactly the disclosure this route exists to stop.
//
// The two halves below are different code paths and are tested differently. A
// student has no rule reaching a teacher, a parent or an admin, so the owner's
// role refuses it outright and no relationship is ever asked about. A teacher or
// parent DOES have a rule reaching a student, so the handler goes on to ask the
// genuine relationship question -- and a shared number answers nothing there,
// which is the point.
func TestACollidingIdIsNotProofOfOwnership(t *testing.T) {
	t.Run("no rule reaches the owner's role", func(t *testing.T) {
		for _, c := range []struct {
			name     string
			owner    avatarOwner
			relative string
		}{
			{"a teacher", avatarOwner{"teacher", "5"}, "teachers/teacher-5-1700000000.png"},
			{"a parent", avatarOwner{"parent", "5"}, "parents/parent-5-1700000000.png"},
			{"an admin", avatarOwner{"admin", "admin"}, "avatars/admin_1700000000.png"},
		} {
			t.Run(c.name, func(t *testing.T) {
				f := newAvatarFixture(t)
				stored := f.placeAvatar(c.relative)
				f.expectOwner(stored, c.owner.Role, c.owner.ID)

				// Student 5 asking for the picture of id 5 in a table students have
				// no access to. Nothing else is queued, so a query here would mean
				// the handler had started asking a question it must not reach.
				rec := f.get(stored, "5", "student")

				if rec.Code != http.StatusForbidden {
					t.Fatalf("student 5 requesting the %s avatar of id 5 was answered %d, want %d -- "+
						"the id is shared across tables and is not proof of ownership: %s",
						c.owner.Role, rec.Code, http.StatusForbidden, rec.Body.String())
				}
				if bytes.Contains(rec.Body.Bytes(), avatarBytes) {
					t.Errorf("the refusal carried the other account's photograph")
				}
			})
		}
	})

	t.Run("a shared number does not answer the relationship question", func(t *testing.T) {
		for _, c := range []struct {
			name     string
			role     string
			relative string
		}{
			{"a parent with the student's id is not thereby the student's parent", "parent", "avatars/student_5_1700000000.png"},
			{"a teacher with the student's id does not thereby teach the student", "teacher", "avatars/student_5_1700000001.png"},
		} {
			t.Run(c.name, func(t *testing.T) {
				f := newAvatarFixture(t)
				stored := f.placeAvatar(c.relative)
				f.expectOwner(stored, "student", "5")

				// The real question is asked, with the caller's own id on both
				// sides, and the link table answers no.
				if c.role == "parent" {
					f.expectLinked(5, 5, false)
				} else {
					f.expectTeacher(5, true)
					f.expectTeaches(5, 5, false)
				}

				rec := f.get(stored, "5", c.role)

				if rec.Code != http.StatusForbidden {
					t.Fatalf("a %s with id 5 requesting student 5's avatar was answered %d, want %d: %s",
						c.role, rec.Code, http.StatusForbidden, rec.Body.String())
				}
				if bytes.Contains(rec.Body.Bytes(), avatarBytes) {
					t.Errorf("the refusal carried the student's photograph")
				}
			})
		}
	})
}

// ---------------------------------------------------------------------------
// Not there
// ---------------------------------------------------------------------------

// TestAnAvatarNoAccountHoldsIsNotFound covers a file that is present on disk
// but is nobody's current avatar -- what a replaced photograph becomes. It
// keeps its bytes; it stops having a URL.
func TestAnAvatarNoAccountHoldsIsNotFound(t *testing.T) {
	f := newAvatarFixture(t)
	stored := f.placeAvatar("avatars/student_7_1699999999_replaced.png")
	f.expectOwnerMissing(stored)

	// The student's own token, so this is not a permission refusal.
	rec := f.get(stored, "7", "student")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("a file no account holds as its avatar was answered %d, want %d: %s",
			rec.Code, http.StatusNotFound, rec.Body.String())
	}
}

// TestAnAvatarWithNoFileBehindItIsNotFound covers the other direction: the row
// names an avatar whose file is gone.
func TestAnAvatarWithNoFileBehindItIsNotFound(t *testing.T) {
	f := newAvatarFixture(t)
	stored := "/static/uploads/avatars/student_7_1700000000_deleted.png"
	f.expectOwner(stored, "student", "7")

	rec := f.get(stored, "7", "student")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("an avatar row whose file is missing was answered %d, want %d: %s",
			rec.Code, http.StatusNotFound, rec.Body.String())
	}
}

// TestAMadeUpFilenameIsNotFound is the guess: a name that matches nothing.
func TestAMadeUpFilenameIsNotFound(t *testing.T) {
	f := newAvatarFixture(t)
	stored := "/static/uploads/avatars/student_1_1700000000_guessed.jpg"
	f.expectOwnerMissing(stored)

	rec := f.get(stored, "1", "student")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("a made-up avatar filename was answered %d, want %d: %s",
			rec.Code, http.StatusNotFound, rec.Body.String())
	}
}

// TestAnUnresolvableLookupIsNotReportedAsTheCallersFault keeps a database
// outage from being answered as though the caller asked for something that does
// not exist, which is the 400/500 distinction the rest of the handlers keep.
func TestAnUnresolvableLookupIsNotReportedAsTheCallersFault(t *testing.T) {
	f := newAvatarFixture(t)
	stored := f.placeAvatar("avatars/student_7_1700000000_me.png")
	const detail = "pq: the database system is starting up"
	f.mock.ExpectQuery(`FROM students WHERE avatar_path = \$1`).
		WithArgs(stored).
		WillReturnError(errors.New(detail))

	rec := f.get(stored, "7", "student")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("a failed avatar lookup was answered %d, want %d",
			rec.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec.Body.String(), detail) {
		t.Errorf("the response repeats the database error:\n%s", rec.Body.String())
	}
}

// TestTheStoredPathIsMatchedWhateverTheRequestSpellsItLike pins that the
// comparison is on the cleaned path, so the URL the templates already hold is
// not the only spelling that works -- and, in the other direction, that
// cleaning does not let a different file through.
func TestTheStoredPathIsMatchedWhateverTheRequestSpellsItLike(t *testing.T) {
	f := newAvatarFixture(t)
	stored := f.placeAvatar("avatars/student_7_1700000000_me.png")
	f.expectOwner(stored, "student", "7")

	rec := f.get("/static/uploads//avatars/./student_7_1700000000_me.png", "7", "student")

	if rec.Code != http.StatusOK {
		t.Fatalf("the same file under a differently spelled path was answered %d, want %d: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
}
