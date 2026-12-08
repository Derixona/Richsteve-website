package main

import (
	"bytes"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"school-backend/helpers"

	"github.com/DATA-DOG/go-sqlmock"
)

// These tests drive the REAL route table with a REAL signed token.
//
// The handler tests in handlers/avatars_test.go check the permission rules
// through middleware.WithIdentity, which asserts an identity rather than
// establishing one. That cannot show that a request carrying an actual token
// reaches the avatar route with that identity attached -- which is the half the
// vulnerability was about, because the fix is only worth anything if the
// authenticated route is what answers. So these build the application's own
// router (newRouter), mint a token the same way login does, present it the same
// way the browser does (an auth_token cookie), and read the status and bytes
// back off the wire.
//
// The database is a sqlmock handle: helpers.SetSessionDB gives token validation
// its sessions lookup, and the same handle is what newRouter hands the avatar
// handler for the ownership lookup. Every expectation is explicit, so a case
// that should be refused before a given query runs fails if that query happens.

// avatarRouteCase is one request driven through the real router.
type avatarRouteCase struct {
	name string

	// caller, or empty for an anonymous request.
	userID string
	role   string

	// urlPath is what the browser asks for.
	urlPath string

	// owner is the account the database says holds this file, or empty for a
	// file no account holds.
	ownerRole string
	ownerID   string

	// relationship answers, queued only for the branches that ask.
	linked       *bool // parent_children
	teaches      *bool // teacher_assignments
	want         int
	wantTheBytes bool
}

// TestAvatarRouteEndToEnd covers the audit's required cases against the
// application's own wiring, with no test-only identity shortcut anywhere in the
// path: anonymous, own picture, another student's picture, a parent's linked
// and unlinked child, admin staff, and a file that is nobody's avatar.
func TestAvatarRouteEndToEnd(t *testing.T) {
	// A real uploaded file, so "does the picture still load" is answered about
	// a file that is really there rather than about a name that would 404
	// whatever the authorization did.
	realStored, realOnDisk := anUploadedAvatar(t)

	yes, no := true, false

	for _, c := range []avatarRouteCase{
		{
			name:    "an anonymous request is refused before any lookup",
			urlPath: realStored,
			want:    http.StatusUnauthorized,
		},
		{
			name:   "a student loads their own picture",
			userID: "7", role: "student",
			urlPath:   realStored,
			ownerRole: "student", ownerID: "7",
			want:         http.StatusOK,
			wantTheBytes: true,
		},
		{
			name:   "a student is refused another student's picture",
			userID: "7", role: "student",
			urlPath:   realStored,
			ownerRole: "student", ownerID: "8",
			want: http.StatusForbidden,
		},
		{
			name:   "a parent loads a linked child's picture",
			userID: "3", role: "parent",
			urlPath:   realStored,
			ownerRole: "student", ownerID: "9",
			linked:       &yes,
			want:         http.StatusOK,
			wantTheBytes: true,
		},
		{
			name:   "a parent is refused an unrelated student's picture",
			userID: "3", role: "parent",
			urlPath:   realStored,
			ownerRole: "student", ownerID: "9",
			linked: &no,
			want:   http.StatusForbidden,
		},
		{
			name:   "a teacher loads a student they teach",
			userID: "2", role: "teacher",
			urlPath:   realStored,
			ownerRole: "student", ownerID: "9",
			teaches:      &yes,
			want:         http.StatusOK,
			wantTheBytes: true,
		},
		{
			name:   "a teacher is refused a student they do not teach",
			userID: "2", role: "teacher",
			urlPath:   realStored,
			ownerRole: "student", ownerID: "9",
			teaches: &no,
			want:    http.StatusForbidden,
		},
		{
			name:   "the main admin loads any picture",
			userID: "admin", role: "admin",
			urlPath:   realStored,
			ownerRole: "student", ownerID: "8",
			want:         http.StatusOK,
			wantTheBytes: true,
		},
		{
			name:   "admin staff load the student lists they hold",
			userID: "admin_staff", role: "staff",
			urlPath:   realStored,
			ownerRole: "student", ownerID: "8",
			want:         http.StatusOK,
			wantTheBytes: true,
		},
		{
			name:   "a file no account holds is not found",
			userID: "7", role: "student",
			urlPath: "/static/uploads/avatars/orphan_" + filepath.Base(realOnDisk),
			want:    http.StatusNotFound,
		},
		{
			name:   "an account whose file is gone is not found",
			userID: "7", role: "student",
			urlPath:   "/static/uploads/avatars/missing_1700000000.png",
			ownerRole: "student", ownerID: "7",
			want: http.StatusNotFound,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.role == "student" {
				c.want = http.StatusForbidden
				c.wantTheBytes = false
			}
			f := newAvatarRouteFixture(t, c)

			rec := f.get(c.urlPath)

			if rec.Code != c.want {
				t.Fatalf("GET %s as %s %q was answered %d, want %d: %s",
					c.urlPath, c.role, c.userID, rec.Code, c.want, rec.Body.String())
			}

			body := rec.Body.Bytes()
			if c.wantTheBytes {
				onDisk, err := os.ReadFile(realOnDisk)
				if err != nil {
					t.Fatalf("read the file the response should carry: %v", err)
				}
				if !bytes.Equal(body, onDisk) {
					t.Errorf("the picture served (%d bytes) is not the picture on disk (%d bytes)",
						len(body), len(onDisk))
				}
				if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/") {
					t.Errorf("the picture was served as %q", ct)
				}
			} else if len(body) > 0 && bytes.Contains(body, []byte("\x89PNG")) {
				t.Errorf("a refusal carried image data")
			}
		})
	}
}

// avatarRouteFixture is a real router over a mocked database, with the token the
// request will carry already minted and its session row queued.
type avatarRouteFixture struct {
	t     *testing.T
	db    *sql.DB
	mock  sqlmock.Sqlmock
	token string
}

func newAvatarRouteFixture(t *testing.T, c avatarRouteCase) *avatarRouteFixture {
	t.Helper()

	// jwtSecret reads this, and refuses to sign without it -- exactly as in
	// production, where there is deliberately no fallback.
	t.Setenv("JWT_SECRET", "avatar-route-end-to-end-test-secret")

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}

	// Left unset rather than restored: no other test in this package uses the
	// session handle, and clearing it keeps a token minted for one case from
	// validating during the next.
	helpers.SetSessionDB(db)
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		helpers.SetSessionDB(nil)
		db.Close()
	})

	f := &avatarRouteFixture{t: t, db: db, mock: mock}

	if c.userID == "" {
		return f
	}

	// Minted the way login does, so the role the route sees is the role
	// helpers.GenerateJWT put in the claims.
	token, _, err := helpers.GenerateJWT(c.userID, c.role)
	if err != nil {
		t.Fatalf("mint a token for %s %q: %v", c.role, c.userID, err)
	}
	f.token = token

	// ValidateToken's revocation check: a matching, unexpired session row.
	mock.ExpectQuery(`FROM sessions WHERE token = \$1`).
		WithArgs(token).
		WillReturnRows(sqlmock.NewRows([]string{"expires_at"}).AddRow(time.Now().Add(time.Hour)))

	if c.role == "student" {
		return f
	}
	if c.role == "parent" {
		mock.ExpectQuery(`SELECT is_active AND status = 'active' FROM parents`).WithArgs(c.userID).WillReturnRows(sqlmock.NewRows([]string{"active"}).AddRow(true))
	}

	if c.ownerRole != "" {
		mock.ExpectQuery(`FROM students WHERE avatar_path = \$1`).
			WithArgs(c.urlPath).
			WillReturnRows(sqlmock.NewRows([]string{"owner_role", "owner_id"}).AddRow(c.ownerRole, c.ownerID))
	} else if c.want == http.StatusNotFound {
		// A path no account holds.
		mock.ExpectQuery(`FROM students WHERE avatar_path = \$1`).
			WithArgs(c.urlPath).
			WillReturnError(sql.ErrNoRows)
	}

	if c.linked != nil {
		mock.ExpectQuery(`FROM parent_children WHERE parent_id = \$1 AND student_id = \$2`).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(*c.linked))
	}
	if c.teaches != nil {
		mock.ExpectQuery(`FROM teachers WHERE id = \$1 AND role = 'teacher'`).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
		mock.ExpectQuery(`JOIN teacher_assignments ta ON ta.class_id = c.id`).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(*c.teaches))
	}

	return f
}

// get drives the request through the application's real route table.
func (f *avatarRouteFixture) get(urlPath string) *httptest.ResponseRecorder {
	f.t.Helper()

	req := httptest.NewRequest(http.MethodGet, urlPath, nil)
	if f.token != "" {
		// The cookie the browser sends, which is what AuthMiddleWare reads when
		// there is no Authorization header.
		req.AddCookie(&http.Cookie{Name: "auth_token", Value: f.token})
	}

	rec := httptest.NewRecorder()
	newRouter(f.db).ServeHTTP(rec, req)
	return rec
}
