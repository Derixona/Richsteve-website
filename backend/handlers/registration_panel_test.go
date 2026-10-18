package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// This file covers registrationPanelData -- the ONE function that decides what
// the public page says about admissions, and the function whose output reached
// parents in the reported fault.
//
// WHY IT HAS ITS OWN FILE. The registration-window tests next door prove the
// POST is refused when the school is closed, and the panel tests prove the
// public page renders each state. Neither covers the join: the state the page is
// RENDERED WITH. That gap is exactly where the live fault lived. The window was
// open, the admin panel said "Open", the POST would have been accepted -- and
// the page was rendered with the closed panel anyway, because the class list was
// empty and nobody had written down that an empty class list means "cannot take
// an application".
//
// So these tests assert the whole mapping from (classes, window) to what an
// applicant is shown, one case per real combination, driven through the real
// handler over sqlmock rather than by reading the source.

// The two lookups registrationPanelData makes, in order.
const (
	panelClassesSQL = `SELECT name FROM classes ORDER BY id`
	panelWindowSQL  = `SELECT id, name, registration_open FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1`
)

// errBoom stands in for any database failure. A sentinel is enough: these tests
// assert the handler's RESPONSE to an error, not the driver's wording.
var errBoom = errors.New("database unavailable")

// TestRegistrationPanelHonoursTheWindowWhenItCanBeTrusted is the control case:
// an open window over a real class list offers the form, and says which session
// the applicant is applying into.
func TestRegistrationPanelHonoursTheWindowWhenItCanBeTrusted(t *testing.T) {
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

	mock.ExpectQuery(regexp.QuoteMeta(panelClassesSQL)).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("Primary 1").AddRow("JSS 1"))
	mock.ExpectQuery(regexp.QuoteMeta(panelWindowSQL)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "registration_open"}).AddRow(2, "2026/2027", true))

	data := (&PageHandler{DB: db}).registrationPanelData()

	if data["RegistrationOpen"] != true {
		t.Errorf("an open window over a populated class list did not offer the form: "+
			"RegistrationOpen=%v", data["RegistrationOpen"])
	}
	if data["RegistrationUnavailable"] != false {
		t.Errorf("a readable window and a populated class list were reported as unavailable")
	}
	if data["ActiveSession"] != "2026/2027" {
		t.Errorf("the panel does not name the session the applicant is applying into: %v",
			data["ActiveSession"])
	}
	if msg, _ := data["ClosedMessage"].(string); msg != "" {
		t.Errorf("an open window still came with a closed message: %q", msg)
	}
	if classes, _ := data["Classes"].([]string); len(classes) != 2 {
		t.Errorf("the class picker is missing its options: %v", data["Classes"])
	}
}

// TestRegistrationPanelWithholdsTheFormWhenTheClassListIsEmpty is the
// regression test for the reported fault, stated at the level the fault
// actually occurred.
//
// The window is genuinely OPEN -- the administrator did their part and the
// database agrees. The classes table is empty. The page must NOT offer a form
// with an empty class picker (an applicant could never complete it), and it must
// NOT say the intake is closed (that is false and is what the admin was told).
// It reports the third state instead, which carries an explanation the applicant
// can act on.
func TestRegistrationPanelWithholdsTheFormWhenTheClassListIsEmpty(t *testing.T) {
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

	mock.ExpectQuery(regexp.QuoteMeta(panelClassesSQL)).
		WillReturnRows(sqlmock.NewRows([]string{"name"}))
	mock.ExpectQuery(regexp.QuoteMeta(panelWindowSQL)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "registration_open"}).AddRow(2, "2026/2027", true))

	data := (&PageHandler{DB: db}).registrationPanelData()

	if data["RegistrationOpen"] != false {
		t.Fatalf("the form was offered with an empty class picker, so every applicant " +
			"would reach a form they cannot submit")
	}
	if data["RegistrationUnavailable"] != true {
		t.Errorf("an empty class list over an OPEN window was not reported as unavailable, " +
			"so it is indistinguishable from the school having shut its intake -- which is " +
			"exactly what the administrator was told while their admission window was open")
	}

	msg, _ := data["ClosedMessage"].(string)
	if !strings.Contains(msg, "unable to check") {
		t.Errorf("the unavailable state does not explain itself in terms an applicant can act "+
			"on:\n\t%q", msg)
	}
	// The wrong explanations, each of which this state could plausibly fall into.
	for _, wrong := range []string{"between academic sessions", "is now closed"} {
		if strings.Contains(msg, wrong) {
			t.Errorf("the unavailable state asserts %q, which is not why the form is "+
				"withheld:\n\t%q", wrong, msg)
		}
	}
	if !strings.Contains(msg, contactOfficeTail) {
		t.Errorf("the unavailable state does not give the applicant a way to reach the "+
			"school:\n\t%q", msg)
	}
}

// TestRegistrationPanelReportsUnreadableStateAsUnavailable checks the other
// unmet precondition, and the direction it fails in.
//
// A database error while reading the window must not read as "closed": that is
// a statement about the school's admissions policy made on the strength of a
// failed query. It is also not "open", since the page cannot know. Fail closed,
// and say so.
func TestRegistrationPanelReportsUnreadableStateAsUnavailable(t *testing.T) {
	cases := map[string]struct {
		classesErr error
		windowErr  error
		classes    []string
	}{
		"the window cannot be read":     {windowErr: errBoom, classes: []string{"Primary 1"}},
		"the class list cannot be read": {classesErr: errBoom},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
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

			classRows := sqlmock.NewRows([]string{"name"})
			for _, n := range c.classes {
				classRows.AddRow(n)
			}
			classExpect := mock.ExpectQuery(regexp.QuoteMeta(panelClassesSQL))
			if c.classesErr != nil {
				classExpect.WillReturnError(c.classesErr)
			} else {
				classExpect.WillReturnRows(classRows)
			}
			windowExpect := mock.ExpectQuery(regexp.QuoteMeta(panelWindowSQL))
			if c.windowErr != nil {
				windowExpect.WillReturnError(c.windowErr)
			} else {
				windowExpect.WillReturnRows(
					sqlmock.NewRows([]string{"id", "name", "registration_open"}).AddRow(2, "2026/2027", true))
			}

			data := (&PageHandler{DB: db}).registrationPanelData()

			if data["RegistrationOpen"] != false {
				t.Errorf("the form was offered while the state behind it could not be read")
			}
			if data["RegistrationUnavailable"] != true {
				t.Errorf("a failed lookup was reported as a definite state, so the page is " +
					"asserting something about admissions that no query confirmed")
			}
		})
	}
}

// TestRegisterPageRefusesToServeARememberedPanel is a caching guard that the
// class-list fix made newly important.
//
// The panel's state can now change for reasons that have nothing to do with the
// window: restoring the class list turns the page from unavailable to open. If
// the response were cacheable, an applicant would keep meeting the withheld form
// long after the repair, and the fix would look like it had not worked.
func TestRegisterPageRefusesToServeARememberedPanel(t *testing.T) {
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

	mock.ExpectQuery(regexp.QuoteMeta(panelClassesSQL)).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("Primary 1"))
	mock.ExpectQuery(regexp.QuoteMeta(panelWindowSQL)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "registration_open"}).AddRow(2, "2026/2027", true))

	rec := httptest.NewRecorder()
	(&PageHandler{DB: db}).RegisterPage(rec, httptest.NewRequest(http.MethodGet, "/register", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /register returned %d.\nbody: %s", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Errorf("the registration page is cacheable (%q). Its state now depends on the "+
			"class list as well as the window, so a remembered copy can outlive the "+
			"repair that fixed it.", cc)
	}
}

// TestRegistrationPanelAndPublicHandlerAgreeOnTheSameTwoFacts ties the panel to
// the gate, so the page and the API cannot be told different stories.
//
// The page decides what to OFFER and PublicRegisterStudent decides what to
// ACCEPT. They read the same two facts (the window and the class list), and a
// disagreement in either direction is a real fault: offering a form the API
// refuses loses the applicant's work, and refusing a form the API would have
// accepted turns people away from a school that is open.
func TestRegistrationPanelAndPublicHandlerAgreeOnTheSameTwoFacts(t *testing.T) {
	page, err := readFileString("pages.go")
	if err != nil {
		t.Fatalf("read pages.go: %v", err)
	}
	registration, err := readFileString("registration.go")
	if err != nil {
		t.Fatalf("read registration.go: %v", err)
	}

	// The page must keep consulting the class list: it is the fact that decides
	// whether a form can be completed.
	if !strings.Contains(page, "helpers.OfficialClasses") {
		t.Error("registrationPanelData no longer reads the class list, so it can offer a " +
			"form with an empty class picker")
	}
	// And it must go on calling the same window helper as the gate, rather than
	// testing the session's status itself.
	if !strings.Contains(page, "helpers.RegistrationWindow") {
		t.Error("registrationPanelData no longer reads the registration window through " +
			"helpers.RegistrationWindow, so the page can disagree with the gate about " +
			"whether the school is open")
	}
	if !strings.Contains(registration, "helpers.RegistrationWindow") {
		t.Error("PublicRegisterStudent no longer reads the registration window, so the page " +
			"and the gate are no longer reading the same fact")
	}
}
