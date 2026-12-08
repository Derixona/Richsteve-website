package handlers

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"school-backend/helpers"

	"github.com/DATA-DOG/go-sqlmock"
)

// This file covers the unified sign-in: ONE login page, ONE endpoint, and an
// account whose ROLE the server works out for itself.
//
// What it is asserting, in the order the handler does it:
//
//  1. the credentials are matched against every place an account can live, and
//     the account that answers is the one whose OWN password was typed;
//  2. the role comes from the row the server just read -- never from the
//     request body, which is where a role would come from if it were trusted;
//  3. that role is turned into a landing page by the one central mapping, so
//     each account type reaches its own existing dashboard;
//  4. a session is issued for exactly the account and role that were verified,
//     and for nothing else -- every refusal below is also an assertion that no
//     session row was written.
//
// The database is a sqlmock handle. Every query the handler makes is queued
// explicitly and in order, so a case that would be refused before a given
// lookup runs fails if that lookup happens. That is what makes "no session was
// created" checkable: the INSERT into sessions is simply not queued, and
// ExpectationsWereMet in the cleanup would report it as an extra call.

// loginQuery is one database answer the handler is expected to ask for.
type loginQuery struct {
	match   string         // regexp matched against the SQL text
	args    []driver.Value // the arguments, when which identifier was looked up is the point
	columns []string
	row     []driver.Value
	noRows  bool  // the identifier matched nothing
	fails   error // a database failure, which is not the same thing as no rows
}

// loginFixture is the handler under test over a mocked database, with the
// session store pointed at the same handle so token issuance is observable.
type loginFixture struct {
	t       *testing.T
	handler *AuthHandler
	db      *sql.DB
	mock    sqlmock.Sqlmock
}

func newLoginFixture(t *testing.T) *loginFixture {
	t.Helper()

	// jwtSecret refuses to sign a token without this, exactly as in production.
	t.Setenv("JWT_SECRET", "unified-login-test-secret")

	// The environment-configured accounts are cleared here and set per case, so
	// that an ADMIN_ID which happens to be set in the environment running the
	// tests cannot decide what a test proves.
	for _, name := range []string{
		"ADMIN_ID", "ADMIN_PASSWORD_HASH", "ADMIN_PASSWORD_HASH_B64",
		"ADMIN_STAFF_ID", "ADMIN_STAFF_PASSWORD_HASH", "ADMIN_STAFF_PASSWORD_HASH_B64",
	} {
		t.Setenv(name, "")
	}

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}

	// Left unset rather than restored on the way out: no other test in this
	// package mints a token, and clearing it keeps a session minted for one case
	// from validating during the next.
	helpers.SetSessionDB(db)
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		helpers.SetSessionDB(nil)
		db.Close()
	})

	return &loginFixture{t: t, handler: &AuthHandler{DB: db}, db: db, mock: mock}
}

// queue adds one expected query, in order.
func (f *loginFixture) queue(q loginQuery) {
	f.t.Helper()

	expectation := f.mock.ExpectQuery(q.match)
	if len(q.args) > 0 {
		expectation = expectation.WithArgs(q.args...)
	}
	switch {
	case q.fails != nil:
		expectation.WillReturnError(q.fails)
	case q.noRows:
		expectation.WillReturnError(sql.ErrNoRows)
	default:
		expectation.WillReturnRows(sqlmock.NewRows(q.columns).AddRow(q.row...))
	}
}

// queueQueries adds a whole list of expected queries, in order.
func (f *loginFixture) queueQueries(queries []loginQuery) {
	f.t.Helper()
	for _, q := range queries {
		f.queue(q)
	}
}

// expectSession queues the sessions INSERT that issuing a token performs, and
// asserts the identity and role written into it. A case that must NOT establish
// a session simply does not call this.
func (f *loginFixture) expectSession(userID, role string) {
	f.t.Helper()
	f.mock.ExpectExec(`INSERT INTO sessions`).
		WithArgs(sqlmock.AnyArg(), userID, role, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
}

// post drives one sign-in through the handler and returns the reply.
func (f *loginFixture) post(body string) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.handler.Login(rec, req)
	return rec
}

// loginReply is the decoded successful response.
type loginReply struct {
	Token    string `json:"token"`
	Role     string `json:"role"`
	UserName string `json:"user_name"`
	Redirect string `json:"redirect"`
}

func decodeLoginReply(t *testing.T, rec *httptest.ResponseRecorder) loginReply {
	t.Helper()
	var reply loginReply
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("the sign-in reply is not JSON (%q): %v", rec.Body.String(), err)
	}
	return reply
}

// The hashes the mocked rows hold. Hashed once here through the same helper the
// application uses, so the comparison under test is the real bcrypt comparison.
// (handlers' TestMain lowers the cost, which is why this is not slow.)
var (
	studentPassword  = "student-password"
	teacherPassword  = "teacher-password"
	parentPassword   = "parent-password"
	adminPassword    = "administrator-password"
	adminStaffPasswd = "admin-staff-password"
)

func mustHash(t *testing.T, password string) string {
	t.Helper()
	hash, err := helpers.HashPassword(password)
	if err != nil {
		t.Fatalf("hash %q: %v", password, err)
	}
	return hash
}

// The lookups each account type is found by. Spelled as functions so a case
// only has to say WHICH account it is testing, not how the SQL is written.
func studentsLookup(identifier string, row []driver.Value) loginQuery {
	return loginQuery{
		match:   `FROM students WHERE LOWER\(email\)`,
		args:    []driver.Value{identifier},
		columns: []string{"id", "full_name", "password_hashed", "role", "status"},
		row:     row,
	}
}

func noStudent(identifier string) loginQuery {
	q := studentsLookup(identifier, nil)
	q.noRows = true
	return q
}

func teachersLookup(identifier string, row []driver.Value) loginQuery {
	return loginQuery{
		match:   `FROM teachers WHERE LOWER\(email\)`,
		args:    []driver.Value{identifier},
		columns: []string{"id", "full_name", "password_hashed", "role", "employee_role"},
		row:     row,
	}
}

func noTeacher(identifier string) loginQuery {
	q := teachersLookup(identifier, nil)
	q.noRows = true
	return q
}

func parentsLookup(identifier string, row []driver.Value) loginQuery {
	return loginQuery{
		match:   `FROM parents WHERE \(LOWER\(email\)`,
		args:    []driver.Value{identifier},
		columns: []string{"id", "full_name", "password_hashed", "role"},
		row:     row,
	}
}

func noParent(identifier string) loginQuery {
	q := parentsLookup(identifier, nil)
	q.noRows = true
	return q
}

// TestUnifiedLoginSignsInEveryRole covers the four account types this school
// issues (five identities, since admin staff arrive by two different routes) and
// asserts, for each: the role the server resolved, the existing dashboard that
// role lands on, the identity written into the session, and the token claims.
// Student identifiers are no longer an authentication source. Only teachers,
// active verified parents, and configured office accounts can get a session.
func TestUnifiedLoginParentCentricIdentities(t *testing.T) {
	hash := mustHash(t, "Parent!Test2026")
	for _, tc := range []struct {
		name, identifier, role, id, redirect string
		queries                              []loginQuery
	}{
		{"parent email", "parent@example.invalid", "parent", "3", "/parent/dashboard", []loginQuery{noTeacher("parent@example.invalid"), parentsLookup("parent@example.invalid", []driver.Value{3, "Parent", hash, "parent"})}},
		{"parent Nigerian phone", "08012345678", "parent", "3", "/parent/dashboard", []loginQuery{noTeacher("08012345678"), parentsLookup("+2348012345678", []driver.Value{3, "Parent", hash, "parent"})}},
		{"teacher", "teacher@example.invalid", "teacher", "2", "/teacher/dashboard", []loginQuery{teachersLookup("teacher@example.invalid", []driver.Value{2, "Teacher", hash, "teacher", "Subject Teacher"})}},
		{"employee adminStaff", "staff@example.invalid", "staff", "4", "/admin-staff/dashboard", []loginQuery{teachersLookup("staff@example.invalid", []driver.Value{4, "Staff", hash, "teacher", "Admin Staff"})}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newLoginFixture(t)
			f.queueQueries(tc.queries)
			f.expectSession(tc.id, tc.role)
			rec := f.post(`{"email":"` + tc.identifier + `","password":"Parent!Test2026","role":"admin"}`)
			if rec.Code != 200 {
				t.Fatalf("%d: %s", rec.Code, rec.Body.String())
			}
			reply := decodeLoginReply(t, rec)
			if reply.Role != tc.role || reply.Redirect != tc.redirect {
				t.Fatalf("wrong identity: %+v", reply)
			}
		})
	}
}
func TestUnifiedLoginDoesNotAuthenticateStudentRecords(t *testing.T) {
	f := newLoginFixture(t)
	f.queueQueries([]loginQuery{noTeacher("ADM-1"), noParent("ADM-1")})
	rec := f.post(`{"email":"ADM-1","password":"Anything!2026","role":"student"}`)
	if rec.Code != 401 {
		t.Fatalf("student record login: %d %s", rec.Code, rec.Body.String())
	}
}
func TestUnifiedLoginRejectsWrongPasswordOrUnverifiedParent(t *testing.T) {
	for _, exists := range []bool{false, true} {
		t.Run(fmt.Sprint(exists), func(t *testing.T) {
			f := newLoginFixture(t)
			q := noParent("p@example.invalid")
			if exists {
				q = parentsLookup("p@example.invalid", []driver.Value{3, "Parent", mustHash(t, "Correct!2026"), "parent"})
			}
			f.queueQueries([]loginQuery{noTeacher("p@example.invalid"), q})
			rec := f.post(`{"email":"p@example.invalid","password":"Wrong!2026"}`)
			if rec.Code != 401 {
				t.Fatalf("%d %s", rec.Code, rec.Body.String())
			}
		})
	}
}
func TestUnifiedLoginConfiguredOfficeAccounts(t *testing.T) {
	for _, staff := range []bool{false, true} {
		t.Run(fmt.Sprint(staff), func(t *testing.T) {
			f := newLoginFixture(t)
			role, id, prefix := "admin", "admin", "ADMIN"
			if staff {
				role, id, prefix = "staff", "admin_staff", "ADMIN_STAFF"
			}
			t.Setenv(prefix+"_ID", id)
			t.Setenv(prefix+"_PASSWORD_HASH", mustHash(t, "Office!2026Aa"))
			f.queue(loginQuery{match: `FROM admin_credentials WHERE account_id`, args: []driver.Value{id}, noRows: true})
			f.expectSession(id, role)
			rec := f.post(`{"email":"` + id + `","password":"Office!2026Aa"}`)
			if rec.Code != 200 || decodeLoginReply(t, rec).Role != role {
				t.Fatalf("%d %s", rec.Code, rec.Body.String())
			}
		})
	}
}
