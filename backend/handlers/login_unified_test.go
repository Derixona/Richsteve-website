package handlers

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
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
		match:   `FROM parents WHERE LOWER\(email\)`,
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
func TestUnifiedLoginSignsInEveryRole(t *testing.T) {
	studentHash := mustHash(t, studentPassword)
	teacherHash := mustHash(t, teacherPassword)
	parentHash := mustHash(t, parentPassword)
	adminHash := mustHash(t, adminPassword)
	staffHash := mustHash(t, adminStaffPasswd)

	cases := []struct {
		name string
		// env is the configuration the environment-configured accounts need.
		env map[string]string
		// body is the sign-in request, verbatim.
		body string
		// queries are the lookups the handler is expected to make, in order.
		queries []loginQuery

		wantStatus   int
		wantRole     string
		wantRedirect string
		wantUserID   string
	}{
		{
			name: "a student lands on the student dashboard",
			body: `{"email":"ada@example.com","password":"` + studentPassword + `"}`,
			queries: []loginQuery{
				studentsLookup("ada@example.com", []driver.Value{7, "Ada Student", studentHash, "student", "active"}),
			},
			wantStatus:   http.StatusOK,
			wantRole:     "student",
			wantRedirect: "/student/dashboard",
			wantUserID:   "7",
		},
		{
			name: "a student may sign in with their registration number",
			body: `{"email":"RCCU/2026/007","password":"` + studentPassword + `"}`,
			queries: []loginQuery{
				studentsLookup("RCCU/2026/007", []driver.Value{7, "Ada Student", studentHash, "student", "active"}),
			},
			wantStatus:   http.StatusOK,
			wantRole:     "student",
			wantRedirect: "/student/dashboard",
			wantUserID:   "7",
		},
		{
			name: "a teacher lands on the teacher dashboard",
			body: `{"email":"EMP-2026-000001","password":"` + teacherPassword + `"}`,
			queries: []loginQuery{
				noStudent("EMP-2026-000001"),
				teachersLookup("EMP-2026-000001", []driver.Value{2, "Tunde Teacher", teacherHash, "teacher", "Subject Teacher"}),
			},
			wantStatus:   http.StatusOK,
			wantRole:     "teacher",
			wantRedirect: "/teacher/dashboard",
			wantUserID:   "2",
		},
		{
			name: "an admin staff employee lands on the admin staff dashboard",
			body: `{"email":"staff@example.com","password":"` + teacherPassword + `"}`,
			queries: []loginQuery{
				noStudent("staff@example.com"),
				teachersLookup("staff@example.com", []driver.Value{4, "Sade Staff", teacherHash, "teacher", "Admin Staff"}),
			},
			wantStatus:   http.StatusOK,
			wantRole:     "staff",
			wantRedirect: "/admin-staff/dashboard",
			wantUserID:   "4",
		},
		{
			name: "a parent lands on the parent dashboard",
			body: `{"email":"parent@example.com","password":"` + parentPassword + `"}`,
			queries: []loginQuery{
				noStudent("parent@example.com"),
				noTeacher("parent@example.com"),
				parentsLookup("parent@example.com", []driver.Value{3, "Pat Parent", parentHash, "parent"}),
			},
			wantStatus:   http.StatusOK,
			wantRole:     "parent",
			wantRedirect: "/parent/dashboard",
			wantUserID:   "3",
		},
		{
			name: "the administrator lands on the admin dashboard",
			env:  map[string]string{"ADMIN_ID": "admin", "ADMIN_PASSWORD_HASH": adminHash},
			body: `{"email":"admin","password":"` + adminPassword + `"}`,
			queries: []loginQuery{
				{
					match:   `FROM admin_credentials WHERE account_id`,
					args:    []driver.Value{"admin"},
					columns: []string{"password_hashed"},
					noRows:  true, // no password change has been stored, so the configured hash is used
				},
			},
			wantStatus:   http.StatusOK,
			wantRole:     "admin",
			wantRedirect: "/admin/dashboard",
			wantUserID:   "admin",
		},
		{
			name: "the administrator's identifier is recognised however it is capitalised",
			// The school configures ADMIN_ID as an email address, and an email
			// address is typed by a person: a phone keyboard capitalises the
			// first letter of a text field, and a browser's autofill restores
			// whatever was saved. Every other identity source already looks its
			// account up case-insensitively; the configured account is an email
			// like any other and is matched the same way, with the password still
			// verified on its own immediately afterwards.
			env:  map[string]string{"ADMIN_ID": "admin@rccu.ng", "ADMIN_PASSWORD_HASH": adminHash},
			body: `{"email":"  Admin@RCCU.ng  ","password":"` + adminPassword + `"}`,
			queries: []loginQuery{
				{
					match:   `FROM admin_credentials WHERE account_id`,
					args:    []driver.Value{"admin@rccu.ng"},
					columns: []string{"password_hashed"},
					noRows:  true,
				},
			},
			wantStatus:   http.StatusOK,
			wantRole:     "admin",
			wantRedirect: "/admin/dashboard",
			wantUserID:   "admin",
		},
		{
			name: "the admin staff account lands on the admin staff dashboard",
			env: map[string]string{
				"ADMIN_ID":                  "admin",
				"ADMIN_PASSWORD_HASH":       adminHash,
				"ADMIN_STAFF_ID":            "admin_staff",
				"ADMIN_STAFF_PASSWORD_HASH": staffHash,
			},
			body: `{"email":"admin_staff","password":"` + adminStaffPasswd + `"}`,
			queries: []loginQuery{
				{
					match:   `FROM admin_credentials WHERE account_id`,
					args:    []driver.Value{"admin_staff"},
					columns: []string{"password_hashed"},
					noRows:  true,
				},
			},
			wantStatus:   http.StatusOK,
			wantRole:     "staff",
			wantRedirect: "/admin-staff/dashboard",
			wantUserID:   "admin_staff",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newLoginFixture(t)
			for name, value := range c.env {
				t.Setenv(name, value)
			}

			f.queueQueries(c.queries)
			// The session is created AFTER the credentials are verified, so its
			// INSERT is queued after the lookups.
			f.expectSession(c.wantUserID, c.wantRole)

			rec := f.post(c.body)
			if rec.Code != c.wantStatus {
				t.Fatalf("sign-in answered %d, want %d: %s", rec.Code, c.wantStatus, rec.Body.String())
			}

			reply := decodeLoginReply(t, rec)
			if reply.Role != c.wantRole {
				t.Errorf("role = %q, want %q", reply.Role, c.wantRole)
			}
			if reply.Redirect != c.wantRedirect {
				t.Errorf("redirect = %q, want %q", reply.Redirect, c.wantRedirect)
			}
			if reply.Token == "" {
				t.Fatal("no token was returned")
			}

			// The token itself is the authenticated session: its claims must
			// carry the identity and role the server resolved, because that is
			// what every route guard reads on the next request.
			claims, err := helpers.ParseJWT(reply.Token)
			if err != nil {
				t.Fatalf("the returned token does not parse: %v", err)
			}
			if claims.UserID != c.wantUserID {
				t.Errorf("token user_id = %q, want %q", claims.UserID, c.wantUserID)
			}
			if claims.Role != c.wantRole {
				t.Errorf("token role = %q, want %q", claims.Role, c.wantRole)
			}

			// And the browser is given it as an HttpOnly cookie, which is what
			// the protected pages read.
			cookie := findAuthCookie(t, rec)
			if !cookie.HttpOnly {
				t.Error("the auth cookie is not HttpOnly")
			}
			if cookie.Value != reply.Token {
				t.Error("the auth cookie does not carry the token that was returned")
			}
		})
	}
}

func findAuthCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == "auth_token" {
			return cookie
		}
	}
	t.Fatal("no auth_token cookie was set")
	return nil
}

// TestUnifiedLoginRejections covers every way a sign-in can fail, and asserts
// the same thing about all of them: the reply is a refusal, it says nothing
// about which accounts exist, and NO session is created.
//
// "No session is created" is checked by not queueing the sessions INSERT: a
// handler that authenticated this request anyway would run an extra statement
// the mock does not expect, and the cleanup reports the unmet expectations.
func TestUnifiedLoginRejections(t *testing.T) {
	studentHash := mustHash(t, studentPassword)

	const genericCredentials = "Invalid credentials"

	cases := []struct {
		name    string
		env     map[string]string
		body    string
		queries []loginQuery

		wantStatus  int
		wantMessage string
	}{
		{
			name:        "a missing identifier is a malformed request, not a lookup",
			body:        `{"email":"","password":"whatever"}`,
			wantStatus:  http.StatusBadRequest,
			wantMessage: "Enter your email, ID or username and your password.",
		},
		{
			name:        "a missing password is refused before any account is read",
			body:        `{"email":"ada@example.com","password":""}`,
			wantStatus:  http.StatusBadRequest,
			wantMessage: "Enter your email, ID or username and your password.",
		},
		{
			name:        "a malformed body is refused",
			body:        `{not json`,
			wantStatus:  http.StatusBadRequest,
			wantMessage: "Invalid request body",
		},
		{
			name: "a wrong password is refused",
			// The student row holds the real hash; the submitted password is a
			// different one. The handler goes on to look everywhere else before
			// giving up, so every remaining lookup is queued.
			body: `{"email":"ada@example.com","password":"not-the-password"}`,
			queries: []loginQuery{
				studentsLookup("ada@example.com", []driver.Value{7, "Ada Student", studentHash, "student", "active"}),
				noTeacher("ada@example.com"),
				noParent("ada@example.com"),
			},
			wantStatus:  http.StatusUnauthorized,
			wantMessage: genericCredentials,
		},
		{
			name:        "an identifier that exists nowhere is refused with the SAME message",
			body:        `{"email":"nobody@example.com","password":"whatever"}`,
			queries:     []loginQuery{noStudent("nobody@example.com"), noTeacher("nobody@example.com"), noParent("nobody@example.com")},
			wantStatus:  http.StatusUnauthorized,
			wantMessage: genericCredentials,
		},
		{
			name: "a pending application cannot sign in",
			// Self-registered students hold status='pending' until the office
			// admits them. The password here is CORRECT, which is what makes the
			// specific message safe to send: the caller has already proved they
			// hold this account's credentials.
			body: `{"email":"new@example.com","password":"` + studentPassword + `"}`,
			queries: []loginQuery{
				studentsLookup("new@example.com", []driver.Value{9, "New Applicant", studentHash, "student", "pending"}),
			},
			wantStatus:  http.StatusForbidden,
			wantMessage: "Your registration is still awaiting approval by the school office.",
		},
		{
			name: "an account whose stored role is not one this school issues gets no session",
			// The password is right, so this is not a credential failure. The
			// role column says something login does not recognise, and the
			// answer to that is no account here -- never a dashboard.
			body: `{"email":"odd@example.com","password":"` + studentPassword + `"}`,
			queries: []loginQuery{
				studentsLookup("odd@example.com", []driver.Value{11, "Odd Row", studentHash, "wizard", "active"}),
				noTeacher("odd@example.com"),
				noParent("odd@example.com"),
			},
			wantStatus:  http.StatusUnauthorized,
			wantMessage: genericCredentials,
		},
		{
			name: "a database failure is reported without any detail and without a session",
			body: `{"email":"ada@example.com","password":"` + studentPassword + `"}`,
			queries: []loginQuery{
				{
					match: `FROM students WHERE LOWER\(email\)`,
					args:  []driver.Value{"ada@example.com"},
					fails: errors.New("dial tcp 10.0.0.5:5432: connection refused"),
				},
			},
			wantStatus:  http.StatusInternalServerError,
			wantMessage: "Unable to sign you in right now. Please try again.",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newLoginFixture(t)
			for name, value := range c.env {
				t.Setenv(name, value)
			}

			f.queueQueries(c.queries)

			rec := f.post(c.body)
			if rec.Code != c.wantStatus {
				t.Fatalf("sign-in answered %d, want %d: %s", rec.Code, c.wantStatus, rec.Body.String())
			}

			body := rec.Body.String()
			if !strings.Contains(body, c.wantMessage) {
				t.Errorf("the refusal was %q, want it to contain %q", body, c.wantMessage)
			}

			// The refusal must not carry a session, a token or a cookie.
			if strings.Contains(body, "token") {
				t.Errorf("a refusal mentioned a token: %s", body)
			}
			if cookies := rec.Result().Cookies(); len(cookies) != 0 {
				t.Errorf("a refusal set cookies: %v", cookies)
			}

			// A database failure must not echo the driver's error text back to
			// the caller: that would name a host and a port.
			if strings.Contains(body, "connection refused") || strings.Contains(body, "10.0.0.5") {
				t.Errorf("the refusal leaked database detail: %s", body)
			}
		})
	}
}

// TestUnifiedLoginIgnoresARoleFromTheRequest is the security property the whole
// change rests on: the request can say anything about roles, and it decides
// nothing.
//
// Two directions are asserted. A student who asks to be signed in as an
// administrator is signed in as a student -- the role is read from their row.
// And a caller who knows nothing but the word "admin" cannot reach the
// administrator account at all, even when that account is fully configured in
// the environment.
//
// A third direction is asserted below and is the one that matters in practice:
// the request's role is not evidence FOR the caller either. The administrator
// sending the form's default "student" role is still signed in as the
// administrator, because a stale or defaulted field in a browser cannot be
// allowed to decide which account is looked up -- that is what produced the
// reported "Invalid credentials" for a valid administrator login.
func TestUnifiedLoginIgnoresARoleFromTheRequest(t *testing.T) {
	studentHash := mustHash(t, studentPassword)
	adminHash := mustHash(t, adminPassword)

	t.Run("a student claiming the admin role is signed in as a student", func(t *testing.T) {
		f := newLoginFixture(t)

		f.queueQueries([]loginQuery{
			studentsLookup("ada@example.com", []driver.Value{7, "Ada Student", studentHash, "student", "active"}),
		})
		f.expectSession("7", "student")

		rec := f.post(`{"email":"ada@example.com","password":"` + studentPassword + `","role":"admin","id":"admin"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("sign-in answered %d, want 200: %s", rec.Code, rec.Body.String())
		}

		reply := decodeLoginReply(t, rec)
		if reply.Role != "student" {
			t.Errorf("the request's role=admin produced role %q", reply.Role)
		}
		if reply.Redirect != "/student/dashboard" {
			t.Errorf("the request's role=admin produced redirect %q", reply.Redirect)
		}

		claims, err := helpers.ParseJWT(reply.Token)
		if err != nil {
			t.Fatalf("the returned token does not parse: %v", err)
		}
		if claims.Role != "student" || claims.UserID != "7" {
			t.Errorf("the token claims carry (%q, %q), want (\"7\", \"student\")", claims.UserID, claims.Role)
		}
	})

	t.Run("claiming the admin role is no way into the administrator account", func(t *testing.T) {
		f := newLoginFixture(t)
		t.Setenv("ADMIN_ID", "admin")
		t.Setenv("ADMIN_PASSWORD_HASH", adminHash)

		// The identifier "admin" is not what this caller typed, and the
		// administrator account is not consulted for it, so the only lookups
		// are the three identity tables -- all empty.
		f.queueQueries([]loginQuery{
			noStudent("someone-else"),
			noTeacher("someone-else"),
			noParent("someone-else"),
		})

		rec := f.post(`{"email":"someone-else","password":"guessing","role":"admin","id":"admin"}`)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("sign-in answered %d, want 401: %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "Invalid credentials") {
			t.Errorf("the refusal was %q", rec.Body.String())
		}
	})

	t.Run("the administrator's identifier with the wrong password is refused", func(t *testing.T) {
		f := newLoginFixture(t)
		t.Setenv("ADMIN_ID", "admin")
		t.Setenv("ADMIN_PASSWORD_HASH", adminHash)

		// The admin password does not match, so the identifier falls through to
		// the identity tables like any other -- and finds nothing.
		f.queueQueries([]loginQuery{
			{
				match:   `FROM admin_credentials WHERE account_id`,
				args:    []driver.Value{"admin"},
				columns: []string{"password_hashed"},
				noRows:  true,
			},
			noStudent("admin"),
			noTeacher("admin"),
			noParent("admin"),
		})

		rec := f.post(`{"email":"admin","password":"not-the-admin-password","role":"admin"}`)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("sign-in answered %d, want 401: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("the administrator's own credentials sign the administrator in whatever role the request carries", func(t *testing.T) {
		// THE REPORTED INCIDENT, as a test.
		//
		// The login page used to send a role with every attempt, and it defaulted
		// to "student" -- the identifier field was even labelled "Student ID"
		// until the user chose otherwise. A request like this one, carrying the
		// administrator's real identifier and password but the form's default
		// role, was answered by looking the credentials up in the STUDENTS table,
		// where the administrator has no row, and came back as "Invalid
		// credentials" -- the same answer a wrong password gets, from a server
		// that had never been asked to consider the administrator at all.
		//
		// The identifier here is the school's own ADMIN_ID, and the role sent is
		// the one the old form defaulted to. It must sign the administrator in.
		f := newLoginFixture(t)
		t.Setenv("ADMIN_ID", "admin@rccu.ng")
		t.Setenv("ADMIN_PASSWORD_HASH", adminHash)

		f.queueQueries([]loginQuery{
			{
				match:   `FROM admin_credentials WHERE account_id`,
				args:    []driver.Value{"admin@rccu.ng"},
				columns: []string{"password_hashed"},
				noRows:  true,
			},
		})
		f.expectSession("admin", "admin")

		rec := f.post(`{"email":"admin@rccu.ng","password":"` + adminPassword + `","role":"student"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("the administrator's credentials were answered %d, want 200: %s", rec.Code, rec.Body.String())
		}

		reply := decodeLoginReply(t, rec)
		if reply.Role != "admin" || reply.Redirect != "/admin/dashboard" {
			t.Errorf("the administrator signed in as (%q, %q), want (\"admin\", \"/admin/dashboard\")", reply.Role, reply.Redirect)
		}
	})
}

// TestUnifiedLoginSettlesACollidingIdentifierByPassword covers the one genuinely
// ambiguous case the unified lookup creates: the same identifier existing in two
// tables at once. The schema does not forbid it -- a student's email may also be
// a teacher's username -- so the account that signs in must be the one whose
// password was typed, not simply the first table consulted.
func TestUnifiedLoginSettlesACollidingIdentifierByPassword(t *testing.T) {
	teacherHash := mustHash(t, teacherPassword)
	studentHash := mustHash(t, "the-student-password")

	f := newLoginFixture(t)

	f.queueQueries([]loginQuery{
		// The students row answers to this identifier, but its password does not
		// match what was submitted, so it is not this person's account.
		studentsLookup("shared@example.com", []driver.Value{7, "Ada Student", studentHash, "student", "active"}),
		// The teachers row does match.
		teachersLookup("shared@example.com", []driver.Value{2, "Tunde Teacher", teacherHash, "teacher", "Subject Teacher"}),
	})
	f.expectSession("2", "teacher")

	rec := f.post(`{"email":"shared@example.com","password":"` + teacherPassword + `"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("sign-in answered %d, want 200: %s", rec.Code, rec.Body.String())
	}

	reply := decodeLoginReply(t, rec)
	if reply.Role != "teacher" || reply.Redirect != "/teacher/dashboard" {
		t.Errorf("the colliding identifier signed in as (%q, %q), want the teacher", reply.Role, reply.Redirect)
	}

	claims, err := helpers.ParseJWT(reply.Token)
	if err != nil {
		t.Fatalf("the returned token does not parse: %v", err)
	}
	if claims.UserID != "2" {
		t.Errorf("token user_id = %q, want \"2\" -- the teacher whose password was typed", claims.UserID)
	}
}

// TestUnifiedLoginReturnsOnlyKnownDashboardPaths pins the redirect a successful
// sign-in may name. It is the same mapping the route guards use, so a change to
// it cannot quietly send one account type to another's page.
func TestUnifiedLoginReturnsOnlyKnownDashboardPaths(t *testing.T) {
	studentHash := mustHash(t, studentPassword)

	f := newLoginFixture(t)
	f.queueQueries([]loginQuery{
		studentsLookup("ada@example.com", []driver.Value{7, "Ada Student", studentHash, "student", "active"}),
	})
	f.expectSession("7", "student")

	rec := f.post(`{"email":"ada@example.com","password":"` + studentPassword + `"}`)
	reply := decodeLoginReply(t, rec)

	want, known := helpers.DashboardPathForRole(reply.Role)
	if !known {
		t.Fatalf("the handler returned role %q, which the central mapping does not know", reply.Role)
	}
	if reply.Redirect != want {
		t.Errorf("redirect = %q, want %q (the mapping's answer for role %q)", reply.Redirect, want, reply.Role)
	}
	if !strings.HasPrefix(reply.Redirect, "/") {
		t.Errorf("redirect = %q, which is not a path on this site", reply.Redirect)
	}
}
