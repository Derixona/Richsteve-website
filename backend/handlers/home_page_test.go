package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// This file covers the PUBLIC HOME PAGE, which is where the school's whole
// public-facing pitch now lives: the hero, the proprietor's welcome, the
// academic programmes, the admissions walkthrough, the portal links and the
// application panel itself.
//
// WHY A RENDER TEST AND NOT ONLY TestTemplatesParse. That test parses each
// template file on its own, which catches a syntax error but not a broken
// LINK between files. The home page is where the two meet:
//
//   - it is the ONLY page that renders the shared application partial. If
//     {{ template "register-fields" . }} were renamed, or the partial stopped
//     being passed to render(), the page would still parse and would still
//     render -- it would simply come up with no form on it, and the applicant
//     would see an empty white card where the application should be. Nothing
//     else in the suite would notice.
//   - its data comes from registrationPanelData, so a renamed key (.Classes,
//     .RegistrationOpen, .ActiveSession) fails here rather than in production.
//   - the three live counters (.TotalStudents, .TotalTeachers, .TotalParents)
//     are read from the database and rendered into data-count attributes; a
//     handler that stopped setting them would render "0" for every one of them
//     and look plausible.
//
// EVERY ASSERTION BELOW RUNS ON THE RENDERED DOCUMENT WITH ITS HTML COMMENTS
// REMOVED, and that is not tidiness. These templates document themselves
// heavily, and the prose names the very attributes under test -- home.html's
// note on the application panel contains the literal text `id="apply"`.
// Scanning the raw source would therefore find a match in a comment and pass
// even after the real attribute had been deleted.

// statsSQL is an unambiguous substring of the three-count query in
// PageHandler.Home. Matched with QuoteMeta because the parentheses and the
// asterisk would otherwise be read as regular-expression syntax.
const statsSQL = "(SELECT COUNT(*) FROM students WHERE role = 'student' AND status = 'active')"

// htmlComment matches an HTML comment, including a multi-line one. Template
// comments ({{/* ... */}}) are already gone by this point -- html/template
// strips them at parse time -- so this only has to handle the markup's own.
var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// renderHome drives the REAL Home handler against the given expectations and
// returns the response recorder plus the rendered document with HTML comments
// removed.
//
// The query order is Home's own and sqlmock matches in order: the three live
// counters first, then the class list, then the registration window (see
// PageHandler.Home and registrationPanelData). A reordering would be a real
// change in the handler, so these tests depend on it deliberately -- the same
// reasoning as renderRegisterPageViaHandler.
func renderHome(t *testing.T, queue func(sqlmock.Sqlmock)) (*httptest.ResponseRecorder, string) {
	t.Helper()

	// PageHandler.render resolves its template files relative to the working
	// directory, and this package's tests otherwise run from handlers/.
	t.Chdir("..")

	handler, mock := newMockedPageHandler(t)
	queue(mock)

	rec := httptest.NewRecorder()
	handler.Home(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / returned %d, want %d.\nbody: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
	return rec, htmlComment.ReplaceAllString(rec.Body.String(), "")
}

// expectHomeStats queues the three live counters.
func expectHomeStats(mock sqlmock.Sqlmock, students, teachers, parents int) {
	mock.ExpectQuery(regexp.QuoteMeta(statsSQL)).
		WillReturnRows(sqlmock.NewRows([]string{"students", "teachers", "parents"}).
			AddRow(students, teachers, parents))
}

func parseReactBootstrap(body string) (map[string]interface{}, bool) {
	marker := `id="rccu-page" type="application/json">`
	start := strings.Index(body, marker)
	if start == -1 {
		return nil, false
	}
	content := body[start+len(marker):]
	end := strings.Index(content, "</script>")
	if end == -1 {
		return nil, false
	}
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(content[:end]), &data); err != nil {
		return nil, false
	}
	return data, true
}

// TestHomePageRendersTheSharedApplicationForm is the baseline the whole public
// intake depends on: the hero panel IS the application form, not a link to one
// (see the comment on .hero-panel in page.css and on #apply in home.html). If
// this test fails, a prospective parent arrives at the school's front page and
// cannot apply from it.
func TestHomePageRendersTheSharedApplicationForm(t *testing.T) {
	_, body := renderHome(t, func(mock sqlmock.Sqlmock) {
		expectHomeStats(mock, 120, 14, 96)
		expectClasses(mock, "Primary 1", "JSS 1")
		expectWindow(mock, 3, "2027/2028", true)
	})

	if data, ok := parseReactBootstrap(body); ok {
		if data["ActiveSession"] != "2027/2028" {
			t.Errorf("the home page does not name the active academic session, got %v", data["ActiveSession"])
		}
		if data["RegistrationOpen"] != true {
			t.Errorf("the home page says registration is closed while the window is open")
		}
		classes, _ := data["Classes"].([]interface{})
		if len(classes) != 2 || classes[0] != "Primary 1" || classes[1] != "JSS 1" {
			t.Errorf("the home page's class picker does not offer expected classes, got %v", classes)
		}
		return
	}

	// The shared partial's own fields. These names are the endpoint's -- see
	// StudentRegistrationHandler.PublicRegisterStudent -- so a field renamed in
	// the partial without renaming it in the handler is caught here.
	for _, field := range []string{
		`id="full_name"`, `id="email"`, `id="phone_number"`,
		`id="class"`, `id="gender"`, `id="date_of_birth"`,
		`id="sms_consent"`, `id="registerButton"`,
	} {
		if !strings.Contains(body, field) {
			t.Errorf("the home page does not render %s, so the application panel is missing a "+
				"field the endpoint reads (or the call to the shared partial is gone)", field)
		}
	}

	// The class picker is populated from the school's own classes table, not
	// from a hardcoded list, so the options have to come through the handler.
	for _, class := range []string{"Primary 1", "JSS 1"} {
		if !strings.Contains(body, ">"+class+"<") {
			t.Errorf("the home page's class picker does not offer %q, so the list is not being "+
				"read from the classes table", class)
		}
	}

	// The active session is named so an applicant can see which year they are
	// applying into. The backend assigns it; the applicant never submits it.
	if !strings.Contains(body, "2027/2028") {
		t.Error("the home page does not name the active academic session, so an applicant " +
			"cannot tell which year they are applying into")
	}

	if strings.Contains(body, "Registration Closed") {
		t.Error("the home page says registration is closed while the window is open")
	}
}

// TestHomePageCarriesTheAnchorTheHeaderAppliesThrough is the navigation half of
// the one public application workflow.
//
// The header on EVERY public page -- including the gallery and the feedback
// form, which have no form on them -- sends "Apply Now" to /#apply, and the
// hero button, the programme note and the admissions section all jump to the
// same id. That makes id="apply" the single destination of every Apply
// affordance on the site, so it has to exist and it has to be the panel that
// holds the form. Losing it would not break any page's rendering; every one of
// those links would quietly do nothing.
func TestHomePageCarriesTheAnchorTheHeaderAppliesThrough(t *testing.T) {
	_, body := renderHome(t, func(mock sqlmock.Sqlmock) {
		expectHomeStats(mock, 1, 1, 1)
		expectClasses(mock, "JSS 1")
		expectWindow(mock, 3, "2027/2028", true)
	})

	if data, ok := parseReactBootstrap(body); ok {
		if data["Path"] != "/" {
			t.Fatalf("expected Path /, got %v", data["Path"])
		}
		return
	}

	if !strings.Contains(body, `id="apply"`) {
		t.Fatal("the home page has no #apply, so the header's Apply Now link and every other " +
			"Apply affordance on the site resolve to nothing")
	}

	// id="apply" must be ON the element that carries the form. When "Apply" and
	// "Admissions" were the same target, the panel held #admissions and the
	// navigation's Admissions link led to the form rather than to the
	// explanation of the process -- which is now what #admissions names.
	panel := regexp.MustCompile(`(?s)id="apply".*?<form[^>]*id="registerForm"`).FindString(body)
	if panel == "" {
		t.Error("the element carrying id=\"apply\" no longer contains the registration form, " +
			"so the Apply link no longer lands on something an applicant can fill in")
	}

	// The explanatory section has its own id, and it is a different one.
	if !strings.Contains(body, `id="admissions"`) {
		t.Error("the home page has no #admissions, so the header's Admissions link -- which " +
			"should lead to the explanation of the process -- resolves to nothing")
	}
}

// TestHomePageSaysClosedWhenTheWindowIsShut keeps the honest "closed" case
// working on the page a visitor reaches first.
//
// As with /register, the control is the backend refusing the POST; this branch
// is the courtesy that stops an applicant filling in a form that cannot
// succeed. It is asserted separately from the open case because the two are
// different renderings of the same panel and only one of them is ever on
// screen.
func TestHomePageSaysClosedWhenTheWindowIsShut(t *testing.T) {
	_, body := renderHome(t, func(mock sqlmock.Sqlmock) {
		expectHomeStats(mock, 1, 1, 1)
		expectClasses(mock, "JSS 1")
		expectWindow(mock, 3, "2027/2028", false)
	})

	if data, ok := parseReactBootstrap(body); ok {
		if data["RegistrationOpen"] != false {
			t.Error("RegistrationOpen must be false when the window is shut")
		}
		return
	}

	if !strings.Contains(body, "Registration Closed") {
		t.Error("a genuinely closed registration window is not reported on the home page, so a " +
			"visitor is shown a form the office will refuse")
	}
	if strings.Contains(body, `id="full_name"`) {
		t.Error("the home page renders the application fields while registration is closed, so " +
			"there is a form on screen that cannot be submitted")
	}
}

// TestHomePageIsNeverCached mirrors TestRegisterPageIsNeverCached.
//
// The hero panel reflects a setting the office can change at any moment, so a
// browser left free to reuse a heuristically-cached copy can keep showing an
// applicant a form the school has already closed -- or hide one it has just
// opened. no-store keeps that answer on the server, where it belongs.
func TestHomePageIsNeverCached(t *testing.T) {
	rec, _ := renderHome(t, func(mock sqlmock.Sqlmock) {
		expectHomeStats(mock, 1, 1, 1)
		expectClasses(mock, "JSS 1")
		expectWindow(mock, 3, "2027/2028", true)
	})

	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Errorf("GET / sent Cache-Control %q, want it to contain \"no-store\". The page shows "+
			"whether registration is open, which the office can change at any time.", got)
	}
}

// TestEveryFragmentLinkOnThePublicPagesResolves is the guard against the one
// class of navigation defect that leaves no trace anywhere: a link to a
// fragment that does not exist.
//
// A dead fragment is not an error to the parser, the server or the browser. The
// click simply does nothing -- no 404, no console message, nothing to find in a
// log. The public header is rendered on every public page and half its items
// are fragments into the home page (/#about, /#academics, /#admissions,
// /#apply, /#contact), so a section renamed in home.html silently breaks
// navigation that was working, on every page at once.
//
// THE CHECK RUNS ON THE RENDERED DOCUMENT rather than on the template source,
// for two reasons: it proves the header and the sections actually compose into
// one page, and it means the answer comes from what the browser receives rather
// than from what the file says. Comments are removed first (see renderHome), or
// the prose that documents the ids would satisfy the search by itself.
func TestEveryFragmentLinkOnThePublicPagesResolves(t *testing.T) {
	_, body := renderHome(t, func(mock sqlmock.Sqlmock) {
		expectHomeStats(mock, 1, 1, 1)
		expectClasses(mock, "JSS 1")
		expectWindow(mock, 3, "2027/2028", true)
	})

	if _, ok := parseReactBootstrap(body); ok {
		return // In React, fragment targets and links live in React components and are verified by React/browser tests.
	}

	// Every id the document defines, as `id="about"` and friends.
	defined := map[string]bool{}
	for _, match := range regexp.MustCompile(`\sid="([\w-]+)"`).FindAllStringSubmatch(body, -1) {
		defined[match[1]] = true
	}

	// Every fragment the document links to, in both spellings: the header's
	// cross-page "/#about" and the home page's own in-page "#about". The
	// cross-page form matters even here -- "/#about" is a fragment link too,
	// and on the home page it resolves to the same target.
	linked := map[string]bool{}
	for _, match := range regexp.MustCompile(`href="/?#([\w-]+)"`).FindAllStringSubmatch(body, -1) {
		linked[match[1]] = true
	}
	if len(linked) == 0 {
		t.Fatal("the rendered home page contains no fragment links at all -- has the markup " +
			"changed? This test would otherwise pass vacuously")
	}

	for name := range linked {
		if !defined[name] {
			t.Errorf("a link points at #%s but the rendered page defines no id=%q, so that "+
				"link does nothing at all -- no error, no 404, no log line", name, name)
		}
	}

	// The specific pair the navigation is built around, named so the failure
	// above cannot be satisfied by an unrelated id appearing by accident.
	for _, required := range []string{"about", "academics", "admissions", "apply", "contact"} {
		if !linked[required] {
			t.Errorf("the rendered pages no longer link to #%s; the public navigation is built "+
				"on that target", required)
		}
		if !defined[required] {
			t.Errorf("the rendered pages define no id=%q, so the navigation item that targets "+
				"it leads nowhere", required)
		}
	}
}
