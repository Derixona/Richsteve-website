package main

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"school-backend/helpers"

	"github.com/DATA-DOG/go-sqlmock"
)

// This file drives the whole sign-in the way a browser does it: POST the
// credentials to /login through the application's REAL router, take the
// destination the server answers with, and then request that destination with
// the cookie the same reply set.
//
// It exists because the two halves of this were proved separately and never
// joined up: the login handler's own tests show it returns the right role and
// redirect, and dashboard_access_test.go shows every dashboard refuses the wrong
// caller -- but neither shows that the page the server sends you to is a page
// your own freshly issued cookie actually opens. A redirect that leads to a
// refusal is a login that appears to succeed and then bounces, which is a
// failure mode that no single-handler test can see.
//
// The second half of each case is the check that matters for safety: the same
// cookie, presented at another account type's dashboard, is refused. Signing in
// as one thing and arriving at another's page is exactly what the role work is
// there to prevent.

const roundTripPassword = "the-password-every-case-signs-in-with"

// roundTripHash is hashed once for every case. bcrypt at the production cost is
// deliberately slow, and the property under test is the round trip, not the cost
// of a hash five separate ways.
var roundTripHash = sync.OnceValue(func() string {
	hash, err := helpers.HashPassword(roundTripPassword)
	if err != nil {
		panic(err)
	}
	return hash
})

// roundTripCase is one account type's whole journey.
type roundTripCase struct {
	name string
	// role and userID are what the server must resolve from the credentials --
	// and, for the account types that live in a table, what the row says.
	role   string
	userID string
	body   string
	env    map[string]string
	// accountQueries are the lookups the credentials are resolved by, in order.
	accountQueries []roundTripQuery
}

type roundTripQuery struct {
	match   string
	args    []driver.Value
	columns []string
	row     []driver.Value
	noRows  bool
}

func (q roundTripQuery) queue(mock sqlmock.Sqlmock) {
	expectation := mock.ExpectQuery(q.match)
	if len(q.args) > 0 {
		expectation = expectation.WithArgs(q.args...)
	}
	if q.noRows {
		expectation.WillReturnError(sql.ErrNoRows)
		return
	}
	expectation.WillReturnRows(sqlmock.NewRows(q.columns).AddRow(q.row...))
}

// TestSigningInThenFollowingTheRedirectOpensTheDashboard is the end-to-end
// journey for every account type this school issues.
func TestSigningInThenFollowingTheRedirectOpensTheDashboard(t *testing.T) {
	hash := roundTripHash()

	studentColumns := []string{"id", "full_name", "password_hashed", "role", "status"}
	teacherColumns := []string{"id", "full_name", "password_hashed", "role", "employee_role"}
	parentColumns := []string{"id", "full_name", "password_hashed", "role"}

	cases := []roundTripCase{
		{
			name:   "a student",
			role:   helpers.RoleStudent,
			userID: "7",
			body:   `{"email":"ada@example.com","password":"` + roundTripPassword + `"}`,
			// The reported incident in miniature: the old page defaulted to the
			// student tab, so this is the request an administrator's credentials
			// used to be sent in.
			accountQueries: []roundTripQuery{{
				match:   `FROM students WHERE LOWER\(email\)`,
				args:    []driver.Value{"ada@example.com"},
				columns: studentColumns,
				row:     []driver.Value{7, "Ada Student", hash, "student", "active"},
			}},
		},
		{
			name:   "a teacher",
			role:   helpers.RoleTeacher,
			userID: "2",
			body:   `{"email":"EMP-2026-000001","password":"` + roundTripPassword + `"}`,
			accountQueries: []roundTripQuery{
				{match: `FROM students WHERE LOWER\(email\)`, args: []driver.Value{"EMP-2026-000001"}, noRows: true},
				{match: `FROM teachers WHERE LOWER\(email\)`, args: []driver.Value{"EMP-2026-000001"}, columns: teacherColumns, row: []driver.Value{2, "Tunde Teacher", hash, "teacher", "Subject Teacher"}},
			},
		},
		{
			name:   "an admin staff employee",
			role:   helpers.RoleStaff,
			userID: "4",
			body:   `{"email":"staff@example.com","password":"` + roundTripPassword + `"}`,
			accountQueries: []roundTripQuery{
				{match: `FROM students WHERE LOWER\(email\)`, args: []driver.Value{"staff@example.com"}, noRows: true},
				{match: `FROM teachers WHERE LOWER\(email\)`, args: []driver.Value{"staff@example.com"}, columns: teacherColumns, row: []driver.Value{4, "Sade Staff", hash, "teacher", "Admin Staff"}},
			},
		},
		{
			name:   "a parent",
			role:   helpers.RoleParent,
			userID: "3",
			body:   `{"email":"parent@example.com","password":"` + roundTripPassword + `"}`,
			accountQueries: []roundTripQuery{
				{match: `FROM students WHERE LOWER\(email\)`, args: []driver.Value{"parent@example.com"}, noRows: true},
				{match: `FROM teachers WHERE LOWER\(email\)`, args: []driver.Value{"parent@example.com"}, noRows: true},
				{match: `FROM parents WHERE LOWER\(email\)`, args: []driver.Value{"parent@example.com"}, columns: parentColumns, row: []driver.Value{3, "Pat Parent", hash, "parent"}},
			},
		},
		{
			name:   "the administrator, whose password is configured rather than stored in a row",
			role:   helpers.RoleAdmin,
			userID: "admin",
			// THE REPORTED FAILURE, as a request. The identifier is the school's
			// real ADMIN_ID, and no role is sent -- the field the old form used to
			// carry its default in.
			body: `{"email":"admin@rccu.ng","password":"` + roundTripPassword + `"}`,
			env:  map[string]string{"ADMIN_ID": "admin@rccu.ng", "ADMIN_PASSWORD_HASH": hash},
			accountQueries: []roundTripQuery{{
				match:   `FROM admin_credentials WHERE account_id`,
				args:    []driver.Value{"admin@rccu.ng"},
				columns: []string{"password_hashed"},
				noRows:  true,
			}},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			runRoundTrip(t, c)
		})
	}
}

// runRoundTrip performs one account's journey: sign in, follow the answer,
// then try to use the same cookie somewhere it must not work.
func runRoundTrip(t *testing.T, c roundTripCase) {
	t.Helper()

	t.Setenv("JWT_SECRET", "round-trip-test-secret")
	for _, name := range []string{
		"ADMIN_ID", "ADMIN_PASSWORD_HASH", "ADMIN_PASSWORD_HASH_B64",
		"ADMIN_STAFF_ID", "ADMIN_STAFF_PASSWORD_HASH", "ADMIN_STAFF_PASSWORD_HASH_B64",
	} {
		t.Setenv(name, "")
	}
	for name, value := range c.env {
		t.Setenv(name, value)
	}

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	// The page handler behind the dashboard issues its own reads once the guard
	// admits the request; those are not what this test is asserting, and they
	// must not be able to consume the expectations below.
	mock.MatchExpectationsInOrder(false)
	helpers.SetSessionDB(db)
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		helpers.SetSessionDB(nil)
		db.Close()
	})

	router := newRouter(db)

	for _, q := range c.accountQueries {
		q.queue(mock)
	}
	// The session is written only after the credentials verify, and it is the
	// record every later request is validated against. Its identity and role are
	// asserted here: this is what the token carries.
	mock.ExpectExec(`INSERT INTO sessions`).
		WithArgs(sqlmock.AnyArg(), c.userID, c.role, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))

	signIn := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(c.body))
	signIn.Header.Set("Content-Type", "application/json")
	signInRec := httptest.NewRecorder()
	router.ServeHTTP(signInRec, signIn)

	if signInRec.Code != http.StatusOK {
		t.Fatalf("signing in was answered %d, want 200: %s", signInRec.Code, signInRec.Body.String())
	}

	var reply struct {
		Token    string `json:"token"`
		Role     string `json:"role"`
		Redirect string `json:"redirect"`
	}
	if err := json.Unmarshal(signInRec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("the sign-in reply is not JSON (%q): %v", signInRec.Body.String(), err)
	}

	if reply.Role != c.role {
		t.Errorf("the server resolved role %q, want %q", reply.Role, c.role)
	}
	wantPath, known := helpers.DashboardPathForRole(c.role)
	if !known {
		t.Fatalf("the central mapping has no dashboard for role %q", c.role)
	}
	if reply.Redirect != wantPath {
		t.Errorf("the server answered with destination %q, want %q", reply.Redirect, wantPath)
	}
	if reply.Token == "" {
		t.Fatal("no token was issued")
	}

	// The browser is given the token as an HttpOnly cookie, and that cookie --
	// not the JSON -- is what the page will present next.
	var cookie *http.Cookie
	for _, c := range signInRec.Result().Cookies() {
		if c.Name == "auth_token" {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("signing in did not set the auth cookie")
	}
	if !cookie.HttpOnly || cookie.Value != reply.Token {
		t.Errorf("the auth cookie is not the issued token (httponly=%v)", cookie.HttpOnly)
	}

	// FOLLOW THE REDIRECT. This is the step the requirement is about: the page
	// the server answered with must open for the account it was issued to.
	mock.ExpectQuery(`FROM sessions WHERE token = \$1`).
		WithArgs(reply.Token).
		WillReturnRows(sqlmock.NewRows([]string{"expires_at"}).AddRow(time.Now().Add(time.Hour)))

	arrive := httptest.NewRequest(http.MethodGet, reply.Redirect, nil)
	arrive.AddCookie(cookie)
	arriveRec := httptest.NewRecorder()
	router.ServeHTTP(arriveRec, arrive)

	assertNotAGuardRefusal(t, arriveRec)

	// AND SOMEBODY ELSE'S DASHBOARD DOES NOT. A cookie is an identity, not a
	// permission: the same one that just opened this account's page must be
	// refused at every other account type's page.
	for _, other := range []string{helpers.RoleStudent, helpers.RoleTeacher, helpers.RoleParent, helpers.RoleStaff, helpers.RoleAdmin} {
		if other == c.role {
			continue
		}
		otherPath, _ := helpers.DashboardPathForRole(other)

		mock.ExpectQuery(`FROM sessions WHERE token = \$1`).
			WithArgs(reply.Token).
			WillReturnRows(sqlmock.NewRows([]string{"expires_at"}).AddRow(time.Now().Add(time.Hour)))

		wrong := httptest.NewRequest(http.MethodGet, otherPath, nil)
		wrong.AddCookie(cookie)
		wrongRec := httptest.NewRecorder()
		router.ServeHTTP(wrongRec, wrong)

		if wrongRec.Code != http.StatusForbidden {
			t.Errorf("a %s's cookie was answered %d at %s, want 403: %s", c.role, wrongRec.Code, otherPath, wrongRec.Body.String())
		}
	}
}
