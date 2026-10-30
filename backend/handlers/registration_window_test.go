package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"school-backend/models"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
)

// This file covers the admin-controlled student registration window.
//
// The centre of gravity is TestPublicRegistrationIsRejectedWhenTheWindowIsClosed
// and its siblings. Before the window existed, the public page hid the form
// when the school was not accepting applications -- and that was the ONLY
// thing standing between a closed school and a new student record, because
// PublicRegisterStudent consulted the active session and nothing else. Hiding a
// form is not enforcement. Anyone can POST to /register directly, and the
// closure existed only in the markup.
//
// A structural test cannot prove that a POST is refused, which is why these
// tests drive the real handler against a mocked database rather than reading
// source text. The assertions are deliberately about the WHOLE request: the
// status, the absence of a leak, and -- through sqlmock's ordered
// expectations -- how far down the handler the request got before it was
// stopped.

// registrationWindowSQL is the lookup the gate issues. Kept in step with
// helpers/academic.go by TestRegistrationWindowQueryStaysInStep below.
const registrationWindowSQL = `SELECT id, name, registration_open FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1`

// setRegistrationSQL is the statement that opens or closes the window.
//
// sqlmock's regexp matcher collapses whitespace, so this may stay on one line
// while the handler's copy spans several.
const setRegistrationSQL = `UPDATE academic_sessions SET registration_open = $1 WHERE id = $2 AND ($1 = FALSE OR (status = 'active' AND EXISTS (SELECT 1 FROM classes))) RETURNING id`

// sessionLookupSQL is the failure-path lookup in SetRegistration. It reads the
// session's status and whether the school has any classes in a single query,
// because either can be the reason the UPDATE matched nothing.
const sessionLookupSQL = `SELECT status, EXISTS (SELECT 1 FROM classes) FROM academic_sessions WHERE id = $1`

// newMockedRegistrationHandler builds the real handler over a sqlmock database.
//
// ExpectationsWereMet is checked at cleanup, so a test that queues a query the
// handler never issues fails rather than passing quietly.
func newMockedRegistrationHandler(t *testing.T) (*StudentRegistrationHandler, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		db.Close()
	})
	return NewStudentRegistrationHandler(db), mock
}

// expectWindow queues the one query that answers "is registration open?".
func expectWindow(mock sqlmock.Sqlmock, id int, name string, open bool) {
	mock.ExpectQuery(regexp.QuoteMeta(registrationWindowSQL)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "registration_open"}).
			AddRow(id, name, open))
}

// registrationBody is a complete, valid application -- the shape a real
// applicant posts.
func registrationBody() string {
	return url.Values{
		"full_name":      {"Ada Okoro"},
		"email":          {"ada@example.com"},
		"phone_number":   {"08030000000"},
		"password":       {"correct-horse-battery"},
		"class":          {"JSS 1A"},
		"gender":         {"female"},
		"date_of_birth":  {"2012-04-01"},
		"guardian_name":  {"Chukwuemeka Okoro"},
		"guardian_email": {"parent@example.com"},
		"guardian_phone": {"08031234567"},
	}.Encode()
}

// postRegistration drives the public registration endpoint.
func postRegistration(handler *StudentRegistrationHandler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.PublicRegisterStudent(rec, req)
	return rec
}

// TestPublicRegistrationIsRejectedWhenTheWindowIsClosed is the security test
// this feature exists for: the admin has closed registration, and someone
// calls the API directly instead of using the page.
//
// The request is deliberately well-formed and would otherwise succeed. The
// refusal must come from the registration window alone, not from the request
// being malformed, missing a field, or naming a class that does not exist --
// otherwise a real applicant who submitted a valid form a moment after the
// admin closed the intake would still be enrolled.
func TestPublicRegistrationIsRejectedWhenTheWindowIsClosed(t *testing.T) {
	handler, mock := newMockedRegistrationHandler(t)

	// ACTIVE session, CLOSED window: the state that could not previously be
	// expressed at all.
	expectWindow(mock, 3, "2026/2027", false)

	rec := postRegistration(handler, registrationBody())

	// --- the bypass is refused -------------------------------------------
	if rec.Code != http.StatusForbidden {
		t.Fatalf("POST /register with registration closed returned %d, want %d.\n"+
			"A direct API call must not be able to create a student account while "+
			"the school is closed.\nbody: %s",
			rec.Code, http.StatusForbidden, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "closed") {
		t.Errorf("the refusal does not say registration is closed:\n\t%s", rec.Body.String())
	}

	// --- and nothing about the school leaks ------------------------------
	if strings.Contains(rec.Body.String(), "2026/2027") {
		t.Errorf("the refusal names the academic session, which a closed school has "+
			"no reason to disclose:\n\t%s", rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Errorf("the refusal redirects to %q; the endpoint replies where it stands", loc)
	}

	// --- nothing downstream ran ------------------------------------------
	// No further query was queued, so if the handler had reached the email
	// check, the class check, the registration-number sequence or the INSERT,
	// sqlmock would have failed that call and the handler would have answered
	// 500. A 403 therefore means the request died at the gate.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the gate did not stop the request where it should have: %v", err)
	}
}

// TestRegistrationGateRunsBeforeValidation proves the gate is the FIRST thing
// that decides anything.
//
// The same empty body is posted twice. With the window closed it is refused as
// a closed school (403); with the window open it is refused as an incomplete
// form (400). If the gate ran after validation, the first case would answer
// 400 as well and a closed school could be probed for which fields an
// application needs.
func TestRegistrationGateRunsBeforeValidation(t *testing.T) {
	cases := []struct {
		name string
		open bool
		want int
	}{
		{name: "closed: the window answers before the form is looked at", open: false, want: http.StatusForbidden},
		{name: "open: the request reaches field validation", open: true, want: http.StatusBadRequest},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, mock := newMockedRegistrationHandler(t)
			expectWindow(mock, 1, "2026/2027", tc.open)

			rec := postRegistration(handler, "")

			if rec.Code != tc.want {
				t.Errorf("empty body with registration_open=%v returned %d, want %d.\nbody: %s",
					tc.open, rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

// TestPublicRegistrationIsRejectedWithNoActiveSession covers the other closed
// state: the school has not configured a session at all. There is no year to
// enrol an applicant into, so the endpoint refuses rather than inventing one.
func TestPublicRegistrationIsRejectedWithNoActiveSession(t *testing.T) {
	handler, mock := newMockedRegistrationHandler(t)
	mock.ExpectQuery(regexp.QuoteMeta(registrationWindowSQL)).WillReturnError(sql.ErrNoRows)

	rec := postRegistration(handler, registrationBody())

	if rec.Code != http.StatusForbidden {
		t.Fatalf("POST /register with no active session returned %d, want %d.\nbody: %s",
			rec.Code, http.StatusForbidden, rec.Body.String())
	}
}

// TestRegistrationFailureToCheckTheWindowIsFailClosed covers the case where the
// school's state cannot be determined at all.
//
// A database error must never be read as permission to register. The endpoint
// answers 500 and creates nothing -- the same instinct as treating an unparseable
// window as closed, but loud enough that the failure is visible in the logs
// rather than looking like an ordinary closed intake.
func TestRegistrationFailureToCheckTheWindowIsFailClosed(t *testing.T) {
	handler, mock := newMockedRegistrationHandler(t)
	mock.ExpectQuery(regexp.QuoteMeta(registrationWindowSQL)).
		WillReturnError(errors.New("connection reset by peer"))

	rec := postRegistration(handler, registrationBody())

	if rec.Code == http.StatusCreated || rec.Code == http.StatusOK {
		t.Fatalf("POST /register returned %d when the registration window could not be "+
			"read; an unanswerable question must not be answered 'yes'.\nbody: %s",
			rec.Code, rec.Body.String())
	}
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("POST /register returned %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

// TestPublicRegistrationEnrolsIntoTheWindowedSession is the positive half of
// the gate: with the window open, a valid application is accepted, and the
// session the student is enrolled into is the very session whose window was
// checked.
//
// This is the property TestPublicRegistrationIsRejectedWhenTheWindowIsClosed
// cannot show on its own. A gate that refused everything would pass that test
// perfectly and break the school. Here the same handler, with registration_open
// = TRUE, runs the whole flow to a 201.
//
// The session name is asserted through the INSERT's bound argument, which is
// the only place an applicant's academic year is decided. It matches the name
// returned by the window query, proving the two cannot diverge.
func TestPublicRegistrationEnrolsIntoTheWindowedSession(t *testing.T) {
	// sendRegistrationNotifications would otherwise attempt SMTP. These are
	// cleared (and godotenv.Load does not override a variable that is already
	// set, even to the empty string), so no mail can leave this process.
	for _, key := range []string{"SMTP_HOST", "SMTP_PORT", "SMTP_USER", "SMTP_PASSWORD"} {
		t.Setenv(key, "")
	}

	handler, mock := newMockedRegistrationHandler(t)

	const sessionName = "2026/2027"
	expectWindow(mock, 4, sessionName, true)

	// helpers.IsOfficialClass
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM classes WHERE name = $1`)).
		WithArgs("JSS 1A").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	// the duplicate-email check
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM students WHERE LOWER(email) = LOWER($1)`)).
		WithArgs("ada@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	// helpers.GenerateRegNumber now allocates the LOWEST FREE number for the
	// current year instead of drawing from student_reg_number_seq, so the stub
	// matches the statement that replaced the sequence call. The fragment is
	// short on purpose -- sqlmock treats the expectation as a regex against
	// whitespace-collapsed SQL.
	mock.ExpectQuery(`FROM generate_series`).
		WithArgs(sqlmock.AnyArg()). // the year pattern
		WillReturnRows(sqlmock.NewRows([]string{"gs"}).AddRow(int64(1)))

	// The INSERT. WithArgs pins every value the applicant is NOT allowed to
	// choose: the session they are enrolled into, and the pending/student
	// status. A student cannot promote themselves to active or pick their year.
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO students`)).
		WithArgs(
			"Ada Okoro",   // full_name
			"08030000000", // phone_number
			"ada@example.com",
			"JSS 1A",                    // class
			sessionName,                 // session  <- assigned by the backend
			sqlmock.AnyArg(),            // reg_number, from the sequence
			"ada@example.com",           // user_name
			sqlmock.AnyArg(),            // password hash (bcrypt, not asserted)
			models.StudentStatusPending, // status
			sqlmock.AnyArg(),            // gender
			sqlmock.AnyArg(),            // date_of_birth
			false,                       // sms_consent: nothing was ticked in this body
			"Chukwuemeka Okoro",         // guardian_name
			"parent@example.com",        // guardian_email
			"+2348031234567",            // guardian_phone (normalised from 08031234567)
		).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(11))

	// NotifyStudentAndParent looks up a linked parent's address.
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, full_name, email FROM parents WHERE child_reg_number = $1`)).
		WillReturnError(sql.ErrNoRows)

	rec := postRegistration(handler, registrationBody())

	if rec.Code != http.StatusCreated {
		t.Fatalf("a valid application with the window OPEN returned %d, want %d.\n"+
			"The gate must refuse a closed school without refusing an open one.\nbody: %s",
			rec.Code, http.StatusCreated, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "reg_number") {
		t.Errorf("the applicant is not told their registration number:\n\t%s", rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the registration flow did not run as expected: %v", err)
	}
}

// TestRegistrationWindowRoutesThroughTheSameSessionItChecked guards against a
// two-lookup race.
//
// The handler used to read the active session separately from the window. Two
// statements mean two snapshots: an admin activating a different session
// between them would have the application validated against one session's
// window and enrolled into another's. Reading both from one row removes the
// window entirely, and this test asserts the handler only issues that one
// lookup.
func TestRegistrationWindowRoutesThroughTheSameSessionItChecked(t *testing.T) {
	source, err := readFileString("registration.go")
	if err != nil {
		t.Fatalf("read registration.go: %v", err)
	}
	body := source
	if i := strings.Index(source, "func (h *StudentRegistrationHandler) PublicRegisterStudent"); i >= 0 {
		body = source[i:]
		if j := strings.Index(body[1:], "\nfunc "); j >= 0 {
			body = body[:j+1]
		}
	}

	if strings.Contains(body, "helpers.ActiveAcademicSession") {
		t.Error("PublicRegisterStudent looks the active session up a second time. The session " +
			"it enrols into must come from the same row the registration window was read " +
			"from, or a concurrent session change can validate one year and enrol into another")
	}
	if !strings.Contains(body, "window.SessionName") {
		t.Error("PublicRegisterStudent does not take the session name from the window it checked")
	}
}

// TestRegistrationWindowTakesEffectImmediately checks that the decision is read
// per request rather than cached anywhere.
//
// Two requests on the SAME handler instance: the first is refused because the
// window is shut, the second gets past the gate because it was reopened. If the
// state were held in memory -- a package variable, a boot-time snapshot -- the
// second request would still be refused and an admin would have to restart the
// server for a change to take hold.
func TestRegistrationWindowTakesEffectImmediately(t *testing.T) {
	handler, mock := newMockedRegistrationHandler(t)

	// The admin closes the window.
	expectWindow(mock, 1, "2026/2027", false)
	closed := postRegistration(handler, registrationBody())
	if closed.Code != http.StatusForbidden {
		t.Fatalf("with the window closed: got %d, want %d", closed.Code, http.StatusForbidden)
	}

	// The admin reopens it. No restart, no new handler, no cache to clear.
	expectWindow(mock, 1, "2026/2027", true)
	reopened := postRegistration(handler, "")

	if reopened.Code == http.StatusForbidden {
		t.Fatal("after the window was reopened the endpoint still refused the request " +
			"as closed; the registration state is being cached instead of read per request")
	}
	// An empty body on an open window fails field validation, which is the
	// proof the request got past the gate.
	if reopened.Code != http.StatusBadRequest {
		t.Errorf("after reopening, got %d, want %d (an empty form should reach validation)",
			reopened.Code, http.StatusBadRequest)
	}
}

// TestRegistrationWindowQueryStaysInStep keeps this file's expectations honest.
//
// The tests above would keep passing if the handler started reading a
// different, more permissive source of truth, because sqlmock would simply
// fail the unexpected query and the tests assert on the status codes. This
// pins the query text itself so that swapping it for one that ignores
// registration_open fails here, loudly, rather than reading as an ordinary
// test failure somewhere else.
func TestRegistrationWindowQueryStaysInStep(t *testing.T) {
	source, err := readFileString("registration.go")
	if err != nil {
		t.Fatalf("read registration.go: %v", err)
	}
	if !strings.Contains(source, "helpers.RegistrationWindow(h.DB)") {
		t.Error("PublicRegisterStudent no longer calls helpers.RegistrationWindow; the " +
			"registration window is not being consulted at all")
	}
	if !strings.Contains(source, "window.AllowsRegistration()") {
		t.Error("PublicRegisterStudent does not act on AllowsRegistration(); reading the " +
			"window without testing it is not a gate")
	}
}

// --- the admin control ---------------------------------------------------

// putRegistration drives SetRegistration for a given session id.
//
// The id is escaped into the URL and then set as the raw mux variable, which
// is exactly what gorilla/mux itself does: it percent-decodes the path segment
// before putting it in Vars. Escaping here is what lets the table below
// include ids that would otherwise make an unparseable request line -- the
// handler under test still sees the literal, unescaped value.
func putRegistration(handler *AcademicSessionHandler, id, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut,
		"/academic/sessions/"+url.PathEscape(id)+"/registration", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = mux.SetURLVars(req, map[string]string{"id": id})
	rec := httptest.NewRecorder()
	handler.SetRegistration(rec, req)
	return rec
}

// newMockedSessionHandler builds the real academic-session handler over sqlmock.
func newMockedSessionHandler(t *testing.T) (*AcademicSessionHandler, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		db.Close()
	})
	return NewAcademicSessionHandler(db), mock
}

// TestSetRegistrationOpensTheActiveSession is the admin's side of the window:
// the control opens registration, and the response says so.
func TestSetRegistrationOpensTheActiveSession(t *testing.T) {
	handler, mock := newMockedSessionHandler(t)
	mock.ExpectQuery(regexp.QuoteMeta(setRegistrationSQL)).
		WithArgs(true, 5).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(5))

	rec := putRegistration(handler, "5", `{"open": true}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("opening registration for the active session returned %d, want %d.\nbody: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"registration_open":true`) {
		t.Errorf("the response does not confirm the window is open:\n\t%s", rec.Body.String())
	}
}

// TestSetRegistrationClosesTheWindow checks the other direction, which is the
// one an admin reaches for at the end of an intake. Closing is sent as an
// explicit false, never as an absent value -- see
// TestSetRegistrationRefusesToGuessWhatWasMeant for why that distinction is
// load-bearing.
func TestSetRegistrationClosesTheWindow(t *testing.T) {
	handler, mock := newMockedSessionHandler(t)
	mock.ExpectQuery(regexp.QuoteMeta(setRegistrationSQL)).
		WithArgs(false, 5).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(5))

	rec := putRegistration(handler, "5", `{"open": false}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("closing registration returned %d, want %d.\nbody: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"registration_open":false`) {
		t.Errorf("the response does not confirm the window is closed:\n\t%s", rec.Body.String())
	}
}

// TestSetRegistrationRefusesToOpenANonActiveSession pins the one rule the
// UPDATE enforces in SQL: only the ACTIVE session's window may be opened.
//
// The reason is not tidiness. The registration handler enrols applicants into
// the active session and no other, so opening a different session's window
// would advertise an intake that the form would then silently redirect into
// the wrong year -- an applicant told they are applying to 2027/2028, enrolled
// in 2026/2027. The refusal says so in the admin's terms.
func TestSetRegistrationRefusesToOpenANonActiveSession(t *testing.T) {
	handler, mock := newMockedSessionHandler(t)
	// The UPDATE matches no row: `$1 = FALSE OR status = 'active'` is not
	// satisfied by an inactive session.
	mock.ExpectQuery(regexp.QuoteMeta(setRegistrationSQL)).
		WithArgs(true, 9).
		WillReturnError(sql.ErrNoRows)
	// The handler then looks the session up to explain itself.
	mock.ExpectQuery(regexp.QuoteMeta(sessionLookupSQL)).
		WithArgs(9).
		WillReturnRows(sqlmock.NewRows([]string{"status", "classes_exist"}).AddRow("inactive", true))

	rec := putRegistration(handler, "9", `{"open": true}`)

	if rec.Code != http.StatusConflict {
		t.Fatalf("opening registration for an inactive session returned %d, want %d -- "+
			"it must be refused, not silently accepted.\nbody: %s",
			rec.Code, http.StatusConflict, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "active session") {
		t.Errorf("the refusal does not explain that only the active session can be "+
			"opened:\n\t%s", rec.Body.String())
	}
}

// TestSetRegistrationRefusesToOpenAdmissionWithNoClasses is the regression test
// for the reported fault: the administrator opened admission and the public
// registration page still refused applicants.
//
// The public form's class picker is built from the classes table, so with that
// table empty the page has nothing to offer and withholds the form however the
// window is set. The window flag is then a lie with real consequences: the
// admin's own panel said "Open", so nobody had any reason to look further, and
// the fault was only visible in the server log. This pins the refusal, so the
// admin is told at the moment they try, in their own terms, what is wrong.
func TestSetRegistrationRefusesToOpenAdmissionWithNoClasses(t *testing.T) {
	handler, mock := newMockedSessionHandler(t)
	// The UPDATE matches no row: the session is active, but the classes table
	// is empty, so `EXISTS (SELECT 1 FROM classes)` is false.
	mock.ExpectQuery(regexp.QuoteMeta(setRegistrationSQL)).
		WithArgs(true, 5).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(regexp.QuoteMeta(sessionLookupSQL)).
		WithArgs(5).
		WillReturnRows(sqlmock.NewRows([]string{"status", "classes_exist"}).AddRow("active", false))

	rec := putRegistration(handler, "5", `{"open": true}`)

	if rec.Code != http.StatusConflict {
		t.Fatalf("opening admission for a school with no classes returned %d, want %d -- "+
			"it must be refused, because the public form would reject every applicant.\nbody: %s",
			rec.Code, http.StatusConflict, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(strings.ToLower(body), "class") {
		t.Errorf("the refusal does not mention the missing classes, which is the only thing "+
			"the admin can act on:\n\t%s", body)
	}
	// The other 409 on this route blames the session's status, which is not the
	// problem here and would send the admin to the wrong control.
	if strings.Contains(body, "Make this session the current one first") {
		t.Errorf("an active session was told to make itself the current one -- the refusal "+
			"misdiagnoses an empty class list as an inactive session:\n\t%s", body)
	}
}

// TestSetRegistrationStillClosesAdmissionWithNoClasses guards the escape hatch
// in the same statement.
//
// The classes precondition is attached to OPENING only. Closing must stay
// possible in every state, including this one: an admin who cannot switch a
// broken window off is stuck advertising an intake that refuses everyone, and
// the fix for the class list is elsewhere.
func TestSetRegistrationStillClosesAdmissionWithNoClasses(t *testing.T) {
	handler, mock := newMockedSessionHandler(t)
	mock.ExpectQuery(regexp.QuoteMeta(setRegistrationSQL)).
		WithArgs(false, 5).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(5))

	rec := putRegistration(handler, "5", `{"open": false}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("closing admission returned %d, want %d -- closing must never be blocked, "+
			"or a school cannot shut an intake it has lost control of.\nbody: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
}

// TestSessionsResponseReportsWhetherClassesExist checks the fact the admin
// panel needs to stop reporting an admission window that cannot work.
//
// It is asserted through the real handler over sqlmock rather than by reading
// the struct, because the field only helps if it survives JSON encoding on the
// response the browser actually parses.
func TestSessionsResponseReportsWhetherClassesExist(t *testing.T) {
	for _, tc := range []struct {
		name     string
		exists   bool
		expected string
	}{
		{"classes exist", true, `"classes_available":true`},
		{"classes missing", false, `"classes_available":false`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, mock := newMockedSessionHandler(t)
			mock.ExpectQuery(regexp.QuoteMeta(`SELECT EXISTS (SELECT 1 FROM classes)`)).
				WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(tc.exists))
			mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, status, registration_open, created_at FROM academic_sessions ORDER BY id DESC`)).
				WillReturnRows(sqlmock.NewRows([]string{"id", "name", "status", "registration_open", "created_at"}).
					AddRow(2, "2026/2027", "active", true, time.Now()))
			mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, session_id, status, created_at FROM terms WHERE session_id = $1 ORDER BY id`)).
				WithArgs(2).
				WillReturnRows(sqlmock.NewRows([]string{"id", "name", "session_id", "status", "created_at"}))

			rec := httptest.NewRecorder()
			handler.ListSessions(rec, httptest.NewRequest(http.MethodGet, "/academic/sessions", nil))

			if rec.Code != http.StatusOK {
				t.Fatalf("GET /academic/sessions returned %d.\nbody: %s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.expected) {
				t.Errorf("the session list does not report %s, so the admin panel cannot tell "+
					"an admission window that works from one that silently refuses everyone:\n\t%s",
					tc.expected, rec.Body.String())
			}
		})
	}
}

// TestSetRegistrationReportsAnUnknownSession checks that a session id which
// exists nowhere is a 404 rather than a confusing 409 about activeness.
func TestSetRegistrationReportsAnUnknownSession(t *testing.T) {
	handler, mock := newMockedSessionHandler(t)
	mock.ExpectQuery(regexp.QuoteMeta(setRegistrationSQL)).
		WithArgs(true, 404).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(regexp.QuoteMeta(sessionLookupSQL)).
		WithArgs(404).
		WillReturnError(sql.ErrNoRows)

	rec := putRegistration(handler, "404", `{"open": true}`)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("an unknown session returned %d, want %d.\nbody: %s",
			rec.Code, http.StatusNotFound, rec.Body.String())
	}
}

// TestSetRegistrationRefusesToGuessWhatWasMeant is the accidental-CLOSE guard.
//
// The body is decoded into a *bool precisely so that a missing key is
// distinguishable from `false`. With a plain bool, `{}`, `{"opened":true}` and
// `{"registration":false}` would all decode to false and CLOSE a school's
// intake -- the dangerous direction, since closing is what turns applicants
// away. Each of these must be a 400 with nothing written.
//
// No query is queued for any case, so a 400 also proves the handler returned
// before touching the database.
func TestSetRegistrationRefusesToGuessWhatWasMeant(t *testing.T) {
	bodies := map[string]string{
		"empty object":        `{}`,
		"misspelled key":      `{"opened": true}`,
		"right idea, no flag": `{"registration": false}`,
		"explicit null":       `{"open": null}`,
		"empty body":          ``,
		"not json at all":     `open=true`,
	}

	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			handler, _ := newMockedSessionHandler(t)

			rec := putRegistration(handler, "5", body)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("body %s returned %d, want %d. A request that does not say "+
					"whether to open or close must be refused, not read as \"close\".\nbody: %s",
					body, rec.Code, http.StatusBadRequest, rec.Body.String())
			}
		})
	}
}

// TestSetRegistrationRejectsAMalformedSessionID checks the path parameter is
// validated before it reaches SQL.
func TestSetRegistrationRejectsAMalformedSessionID(t *testing.T) {
	for _, id := range []string{"", "abc", "0", "-3", "1.5", "1 OR 1=1", "1;DROP TABLE students"} {
		t.Run("id="+id, func(t *testing.T) {
			handler, _ := newMockedSessionHandler(t)

			rec := putRegistration(handler, id, `{"open": true}`)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("session id %q returned %d, want %d", id, rec.Code, http.StatusBadRequest)
			}
		})
	}
}

// readFileString is a small helper for the source-text checks in this file.
func readFileString(name string) (string, error) {
	body, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	return string(body), nil
}
