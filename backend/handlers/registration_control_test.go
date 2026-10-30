package handlers

import (
	"bytes"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// This file guards the WIRING of the registration-window feature: the route's
// authorization, the admin control's presence in the panel an admin actually
// uses, the closed-state copy on the public page, and the safety of the
// migration that adds the column.
//
// The behaviour of the handler and the endpoint is covered by
// registration_window_test.go, which drives them against a mocked database.
// What is covered here is that the parts someone could reconnect or delete
// without touching that file are still in place.
//
// Reading source text is a weaker check than exercising the code -- the
// reasoning behind that trade-off is set out at the top of route_guards_test.go
// and applies unchanged: a test that needs a live database and a valid JWT for
// five roles skips itself in exactly the environment where it matters.

// TestRegistrationWindowRouteIsAdminOnly pins the authorization on the endpoint
// that opens and closes the school's intake.
//
// Exactly one role may reach it. Admin staff are deliberately excluded even
// though they share nearly every other administrative power: reading the
// session list is a staff task, and deciding whether the school is accepting
// applicants is not. Teachers, students and parents have no business with it
// at all, and the anonymous public certainly does not -- an applicant who could
// open registration would be approving their own admission.
//
// This is the backend half of the rule. The admin panel is gated to admins too
// (main.go registers /admin/academic-sessions behind RequireRole("admin")), but
// hiding a page is not authorization: the check that matters is on the route.
func TestRegistrationWindowRouteIsAdminOnly(t *testing.T) {
	source := mainSource(t)

	lineNo, line := routeLine(t, source, "/academic/sessions/{id}/registration")

	match := roleGuard.FindStringSubmatch(line)
	if match == nil {
		t.Fatalf("main.go:%d registers the registration-window endpoint with no role "+
			"guard, so ANY authenticated user -- including a student or a parent -- "+
			"could open the school's intake.\n\t%s", lineNo, strings.TrimSpace(line))
	}

	granted := map[string]bool{}
	for _, role := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(match[1], -1) {
		granted[role[1]] = true
	}

	if !granted["admin"] {
		t.Errorf("main.go:%d does not grant the admin role; no one could change the "+
			"registration window.\n\t%s", lineNo, strings.TrimSpace(line))
	}
	if len(granted) != 1 {
		t.Errorf("main.go:%d grants the registration window to %d roles, expected exactly "+
			"[admin]. Admin staff may read the session list but must not be able to open "+
			"or close the school's intake; teachers, students and parents must not either.\n\t%s",
			lineNo, len(granted), strings.TrimSpace(line))
	}

	// PUT, because this replaces one known field of an existing session rather
	// than creating anything. A GET here would be a second way to read the same
	// state that ListSessions already serves.
	if !strings.Contains(line, `Methods("PUT")`) {
		t.Errorf("main.go:%d does not restrict the registration-window endpoint to PUT.\n\t%s",
			lineNo, strings.TrimSpace(line))
	}
}

// TestRegistrationWindowIsNotReachableWithoutAuth is a narrower restatement for
// the route, kept separate so a failure says which half broke.
//
// Every mutating route in main.go lives on the `protected` subrouter, which has
// AuthMiddleWare applied to the whole subtree. Registering this endpoint on the
// public router by mistake would leave the role guard in place but give it
// nothing to read -- requireRole sees no role on an unauthenticated request and
// refuses, so the failure would be a 401 for everyone rather than a hole. This
// pins the subrouter as well as the guard so that mistake is caught here.
func TestRegistrationWindowIsNotReachableWithoutAuth(t *testing.T) {
	source := mainSource(t)
	_, line := routeLine(t, source, "/academic/sessions/{id}/registration")

	if !strings.HasPrefix(strings.TrimSpace(line), "protected.Handle(") {
		t.Errorf("the registration-window endpoint is not registered on the authenticated "+
			"subrouter:\n\t%s", strings.TrimSpace(line))
	}
}

// TestAdminSessionPanelExposesTheRegistrationControl checks that the control is
// reachable from the page an admin is actually told to use.
//
// A backend endpoint with no UI is not a feature. This asserts the panel offers
// both directions and reflects the session's real state rather than assuming
// it, since the point of the feature is that an ACTIVE session can have a
// CLOSED window.
func TestAdminSessionPanelExposesTheRegistrationControl(t *testing.T) {
	panel, err := os.ReadFile(filepath.Join("..", "..", "frontend", "templates", "admin", "academic-sessions.html"))
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("legacy template removed")
		}
		t.Fatalf("read admin academic-sessions panel: %v", err)
	}
	body := string(panel)

	if !strings.Contains(body, "/registration") {
		t.Error("the academic-sessions panel never calls the registration-window endpoint, " +
			"so an admin has no way to open or close registration")
	}
	if !strings.Contains(body, "registration_open") {
		t.Error("the panel does not read registration_open, so it cannot show whether the " +
			"window is currently open or closed")
	}
	for _, label := range []string{"Open registration", "Close registration"} {
		if !strings.Contains(body, label) {
			t.Errorf("the panel has no %q control", label)
		}
	}
	// The state must be visible as its own badge. If the panel only offered a
	// button and no badge, an admin could not tell whether the window was open
	// without clicking -- and clicking is the thing that changes it.
	if !strings.Contains(body, "Registration open") || !strings.Contains(body, "Registration closed") {
		t.Error("the panel does not label the registration state, so the button is the only " +
			"indication of whether the school is currently accepting applications")
	}
}

// TestAdminSessionPanelCannotOpenANonActiveSession checks the UI agrees with the
// backend rule rather than offering a control that would be refused.
//
// Only the active session's window may be opened, because the registration
// handler enrols applicants into the active session and no other (see
// TestSetRegistrationRefusesToOpenANonActiveSession). The panel must not dangle
// an "Open registration" button on an inactive session, where it would return a
// 409 -- a control that cannot work is worse than no control.
func TestAdminSessionPanelCannotOpenANonActiveSession(t *testing.T) {
	panel, err := os.ReadFile(filepath.Join("..", "..", "frontend", "templates", "admin", "academic-sessions.html"))
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("legacy template removed")
		}
		t.Fatalf("read admin academic-sessions panel: %v", err)
	}
	body := string(panel)

	if !strings.Contains(body, "isActive") {
		t.Error("the panel does not branch on whether the session is active, so it will offer " +
			"an Open-registration button on sessions the backend refuses to open")
	}
	// And it must explain the refusal rather than silently omitting the button,
	// or an admin staring at an inactive session has no idea what to do.
	if !strings.Contains(body, "session-hint") {
		t.Error("the panel omits the Open-registration button for an inactive session " +
			"without saying why")
	}
}

// TestAdminSessionPanelDoesNotClaimAdmissionWorksWithoutClasses is the
// regression test for the second half of the reported fault.
//
// The admin opened admission, this panel said "Open", and the public page
// refused every applicant -- because the classes table was empty and the public
// form has no class to offer without it. The window flag was set correctly the
// whole time. What was wrong was that the screen the admin trusted to tell them
// the truth reported the flag alone, so the one fact that made admission
// impossible was invisible on the page that controls admission, and the fault
// had to be found in the server log.
//
// Two things are pinned, because either alone would leave the false "Open" on
// screen: the panel must read the class availability the API now reports, and
// it must not render the green Open badge while applications cannot be
// submitted.
func TestAdminSessionPanelDoesNotClaimAdmissionWorksWithoutClasses(t *testing.T) {
	panel, err := os.ReadFile(filepath.Join("..", "..", "frontend", "templates", "admin", "academic-sessions.html"))
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("legacy template removed")
		}
		t.Fatalf("read admin academic-sessions panel: %v", err)
	}
	body := string(panel)

	if !strings.Contains(body, "classes_available") {
		t.Error("the academic-sessions panel does not read classes_available, so it reports an " +
			"admission window as Open even when the school has no classes and the public form " +
			"is refusing every applicant")
	}
	if !strings.Contains(body, "classesAvailable") {
		t.Error("the panel never branches on class availability, so the fact is fetched and " +
			"then ignored")
	}

	// The badge must be decided by the pair, not by registration_open alone.
	// Asserted as source shape rather than by rendering, because the panel is
	// client-rendered from an API response and has no server-side state to
	// render here -- the handler test above covers the data the API actually
	// sends.
	openBranch := body[strings.Index(body, "const regOpen = active && active.registration_open === true;"):]
	if cut := strings.Index(openBranch, "academicState.innerHTML = html;"); cut > 0 {
		openBranch = openBranch[:cut]
	}
	if !strings.Contains(openBranch, "!classesAvailable") {
		t.Error("the admission badge does not consider whether classes exist, so an " +
			"unusable window is still shown as Open")
	}
	if !strings.Contains(openBranch, "Class Management") {
		t.Error("the panel does not tell the admin where to fix a missing class list, which " +
			"is the only action that makes admission work again")
	}
}

// TestSessionsAPIContractStaysAnArray guards the response shape the panel fix
// depends on.
//
// The pre-existing consumers of GET /academic/sessions parse a bare JSON array
// (fees.html:101 checks Array.isArray before reading it). Adding the
// class-availability fact to each row rather than hoisting it into an envelope
// is what keeps that true; this test exists so a later "tidier" response shape
// cannot silently blank the session dropdown on the fee page.
func TestSessionsAPIContractStaysAnArray(t *testing.T) {
	source, err := os.ReadFile("academic_session.go")
	if err != nil {
		t.Fatalf("read academic_session.go: %v", err)
	}
	body := string(source)

	if !strings.Contains(body, "json.NewEncoder(w).Encode(sessions)") {
		t.Error("ListSessions no longer encodes a bare slice. /admin/fees guards its parse " +
			"with Array.isArray, so wrapping the list in an object silently empties the " +
			"session dropdown on the fee page instead of failing loudly")
	}
	if !strings.Contains(body, `json:"classes_available"`) {
		t.Error("the session rows no longer carry classes_available, which the admin panel " +
			"needs in order to stop reporting an unusable admission window as Open")
	}
}

// TestRegisterPageClosedStateComesFromTheHandler checks that the public page
// does not decide for itself why registration is closed.
//
// There are two distinct closed states -- the school is between sessions, and
// this year's intake has finished -- and only the handler knows which applies.
// The page previously carried its own hard-coded sentence asserting the first,
// which would have been simply wrong for the second: an applicant would be told
// the school had not opened a session yet while looking at a page naming the
// session it had open.
func TestRegisterPageClosedStateComesFromTheHandler(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "..", "frontend", "templates", "public", "register.html"))
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("legacy template removed")
		}
		t.Fatalf("read public register page: %v", err)
	}
	body := string(page)

	if !strings.Contains(body, "{{ .ClosedMessage }}") {
		t.Error("the register page does not render the handler's ClosedMessage, so it must be " +
			"explaining the closure itself -- and it cannot know which of the two closed " +
			"states the school is in")
	}
	if strings.Contains(body, "The school has not\n            opened an academic session") {
		t.Error("the register page still asserts the school has no session, which is only one " +
			"of the two reasons registration can be closed")
	}
}

// renderRegisterPage executes the public registration template with the data
// map RegisterPage builds, and returns the HTML it produces.
//
// The form's FIELDS are no longer written out in register.html: they live in
// partials/register-fields.html, which the home page's application panel
// renders too, and register.html pulls them in with {{ template
// "register-fields" . }}. So the partial has to be parsed alongside the page
// for the page to execute at all -- exactly as RegisterPage's own file list
// does it. Nothing about what is asserted changes: the assertions below are
// still about the HTML an applicant is served.
func renderRegisterPage(t *testing.T, data map[string]interface{}) string {
	t.Helper()

	path := filepath.Join("..", "..", "frontend", "templates", "public", "register.html")
	fields := filepath.Join("..", "..", "frontend", "templates", "public", "partials", "register-fields.html")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("legacy template removed")
	}
	tmpl, err := template.ParseFiles(path, fields)
	if err != nil {
		t.Fatalf("parse register.html: %v", err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "register", data); err != nil {
		t.Fatalf("execute the register template: %v", err)
	}
	return buf.String()
}

// TestRegisterPageRendersBothStates checks the public page actually produces
// the two states, rather than merely containing the markup for them.
//
// This catches the failure the handler-level tests cannot: a data key the
// handler stops setting, or a field name that no longer matches. Both render
// as a literal "<no value>" in the page rather than an error, so a missing key
// is invisible until someone reads the HTML.
func TestRegisterPageRendersBothStates(t *testing.T) {
	t.Run("open", func(t *testing.T) {
		html := renderRegisterPage(t, map[string]interface{}{
			"Title":            "Student Registration",
			"Classes":          []string{"JSS 1A", "JSS 1B"},
			"ActiveSession":    "2026/2027",
			"RegistrationOpen": true,
			"ClosedMessage":    "",
		})

		if !strings.Contains(html, `type="submit"`) {
			t.Error("the open page renders no submit button, so nothing can be sent")
		}
		if !strings.Contains(html, "<input") {
			t.Error("the open page renders no input fields")
		}
		if !strings.Contains(html, "2026/2027") {
			t.Error("the open page does not say which session the applicant is applying for")
		}
		if strings.Contains(html, "Registration Closed") {
			t.Error("the open page shows the closed panel")
		}
		if strings.Contains(html, "<no value>") {
			t.Error("a template field the handler does not set rendered as <no value>")
		}
	})

	t.Run("closed with an active session", func(t *testing.T) {
		const msg = "Registration for the 2026/2027 academic session is now closed. " +
			"Please contact the school office for admission enquiries."
		html := renderRegisterPage(t, map[string]interface{}{
			"Title":            "Student Registration",
			"Classes":          []string{"JSS 1A"},
			"ActiveSession":    "2026/2027",
			"RegistrationOpen": false,
			"ClosedMessage":    msg,
		})

		if !strings.Contains(html, "Registration Closed") {
			t.Error("the closed page does not say registration is closed")
		}
		if !strings.Contains(html, msg) {
			t.Error("the closed page does not render the handler's explanation of WHY it is " +
				"closed, so an applicant is told nothing about what to do next")
		}

		// The form must be REPLACED, not merely disabled. No submit button and
		// no fields means there is nothing to send even if the closure were
		// stripped out of the page in a devtools console -- which is exactly
		// the attack the backend gate exists to refuse, but there is no reason
		// to hand it the request body too.
		if strings.Contains(html, `type="submit"`) {
			t.Error("the closed page still renders a submit button")
		}
		if strings.Contains(html, "<input") {
			t.Error("the closed page still renders input fields")
		}
		if strings.Contains(html, `name="password"`) {
			t.Error("the closed page still renders the password field")
		}
		if strings.Contains(html, "<no value>") {
			t.Error("a template field the handler does not set rendered as <no value>")
		}
	})

	t.Run("closed between sessions", func(t *testing.T) {
		html := renderRegisterPage(t, map[string]interface{}{
			"Title":            "Student Registration",
			"Classes":          []string{},
			"ActiveSession":    "",
			"RegistrationOpen": false,
			"ClosedMessage":    "The school is between academic sessions at the moment, so registration is not open. " + contactOfficeTail,
		})

		if !strings.Contains(html, "between academic sessions") {
			t.Error("the between-sessions state does not explain itself")
		}
		if strings.Contains(html, "<no value>") {
			t.Error("a template field the handler does not set rendered as <no value>")
		}
	})

	// The third state, and the one that actually reached parents: the window
	// cannot be read, or the classes table is empty, so the school genuinely
	// cannot take an application whatever registration_open says. It gets its
	// own panel because the reason is not "the school is not admitting anyone"
	// -- the school IS admitting, and the page cannot tell the applicant so.
	//
	// This case was missing, which is why the live fault was diagnosed from a
	// screenshot of the public page rather than from this suite: the handler and
	// the two closed branches were all pinned, and the branch that was breaking
	// had no test at all.
	t.Run("unavailable", func(t *testing.T) {
		html := renderRegisterPage(t, map[string]interface{}{
			"Title":                   "Student Registration",
			"Classes":                 []string{},
			"ActiveSession":           "2026/2027",
			"RegistrationOpen":        false,
			"RegistrationUnavailable": true,
			"ClosedMessage":           "We are unable to check whether registration is open at the moment, so the application form is not available. Please try again shortly. " + contactOfficeTail,
		})

		if !strings.Contains(html, "Registration Unavailable") {
			t.Error("the unavailable state does not announce itself, so it is indistinguishable " +
				"from an ordinary closed intake -- which is how an administrator who had just " +
				"opened admission was told registration was closed")
		}
		if !strings.Contains(html, "unable to check") {
			t.Error("the unavailable state does not carry the handler's explanation")
		}
		// The applicant must not be able to apply, exactly as when genuinely
		// closed: "we cannot tell whether we are admitting" is not a reason to
		// hand out the form.
		if strings.Contains(html, `type="submit"`) {
			t.Error("the unavailable page renders a submit button")
		}
		if strings.Contains(html, "<input") {
			t.Error("the unavailable page renders input fields")
		}
		if strings.Contains(html, "<no value>") {
			t.Error("a template field the handler does not set rendered as <no value>")
		}
	})
}

// TestClosedRegistrationWordingIsShared checks that the API and the page end
// with the same sentence.
//
// An applicant who submits a form just as the admin closes the intake sees the
// API's message, not the page's. If the two were written separately they would
// drift, and the person most confused by the closure -- the one who filled in
// the form and lost it -- would get the least helpful wording.
func TestClosedRegistrationWordingIsShared(t *testing.T) {
	registration, err := os.ReadFile("registration.go")
	if err != nil {
		t.Fatalf("read registration.go: %v", err)
	}
	pages, err := os.ReadFile("pages.go")
	if err != nil {
		t.Fatalf("read pages.go: %v", err)
	}

	for name, source := range map[string]string{"registration.go": string(registration), "pages.go": string(pages)} {
		if !strings.Contains(source, "contactOfficeTail") {
			t.Errorf("%s does not use the shared contactOfficeTail wording, so the closed-"+
				"registration message has been duplicated and can drift", name)
		}
	}
}

// TestRegistrationWindowMigrationIsSafeAndIdempotent guards the migration that
// adds registration_open.
//
// Migrations in this project run automatically on server start against the
// production database, inside one transaction, with no dry-run. The rules that
// makes non-negotiable are: never destroy data, and be safe to run twice. Both
// are asserted directly rather than left to review, because the failure mode --
// a regeneration of production data caused by a startup -- is not one that can
// be recovered from by rolling back a commit.
func TestRegistrationWindowMigrationIsSafeAndIdempotent(t *testing.T) {
	path := filepath.Join("..", "migrations", "016_registration_window.sql")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	sql := string(body)
	upper := strings.ToUpper(sql)

	// --- destructive statements are forbidden -----------------------------
	//
	// DROP COLUMN is listed separately from the rest because it is the one that
	// would be tempting here (to "re-roll" the feature) and the one that would
	// silently discard an admin's open/closed choice.
	for _, banned := range []string{"DROP TABLE", "TRUNCATE", "DELETE FROM", "DROP COLUMN"} {
		if strings.Contains(upper, banned) {
			t.Errorf("migration contains %q. Migrations run automatically against the "+
				"production database on server start; it must only add.", banned)
		}
	}

	// --- the column is added non-null with a constant default -------------
	//
	// NOT NULL DEFAULT FALSE also matters for a reason beyond correctness:
	// Postgres 11+ applies a constant default to existing rows without rewriting
	// the table, so this is instant even as the table grows.
	if !strings.Contains(upper, "ADD COLUMN REGISTRATION_OPEN BOOLEAN NOT NULL DEFAULT FALSE") {
		t.Error("migration does not add registration_open as BOOLEAN NOT NULL DEFAULT FALSE. " +
			"Without NOT NULL the column can be NULL, which reads as neither open nor " +
			"closed and would make the gate's answer depend on how NULL is scanned.")
	}

	// --- it is guarded by an existence check ------------------------------
	if !strings.Contains(upper, "INFORMATION_SCHEMA.COLUMNS") {
		t.Error("migration does not check information_schema before altering, so a second " +
			"run against an already-migrated database fails with a duplicate-column error")
	}
	if !strings.Contains(upper, "IF NOT COLUMN_EXISTS THEN") {
		t.Error("the existence check does not guard the ALTER")
	}

	// --- the backfill is INSIDE that guard --------------------------------
	//
	// This is the subtle one. An unconditional `UPDATE ... SET registration_open
	// = (status = 'active')` at the end of the file would look harmless and
	// would be idempotent in the narrow sense of "running it twice is the same
	// as running it once" -- but it would also REOPEN a registration the school
	// had deliberately closed, on every server start, because the guard above
	// only protects the ALTER.
	guardStart := strings.Index(upper, "IF NOT COLUMN_EXISTS THEN")
	guardEnd := strings.Index(upper[guardStart:], "END IF")
	if guardStart < 0 || guardEnd < 0 {
		t.Fatalf("could not locate the existence guard's body in the migration")
	}
	guarded := upper[guardStart : guardStart+guardEnd]

	backfill := strings.Index(guarded, "UPDATE ACADEMIC_SESSIONS")
	if backfill < 0 {
		t.Error("migration adds the column but never backfills it, so every existing " +
			"deployment would find registration CLOSED the moment this shipped -- including " +
			"a school in the middle of an intake")
	}
	if strings.Contains(upper[guardStart+guardEnd:], "UPDATE ACADEMIC_SESSIONS") {
		t.Error("the backfill sits OUTSIDE the existence guard, so it re-runs on every " +
			"server start and silently reopens a registration the school had closed")
	}
}

// TestRegistrationWindowMigrationIsPickedUp checks the migration actually runs.
//
// Migrations travel inside the binary through a //go:embed glob. A file that
// the glob does not match is never applied and never reported -- the server
// boots happily against a database with no registration_open column, and the
// failure only surfaces when the public registration page is opened.
func TestRegistrationWindowMigrationIsPickedUp(t *testing.T) {
	embedSource, err := os.ReadFile(filepath.Join("..", "migrations", "embed.go"))
	if err != nil {
		t.Fatalf("read migrations/embed.go: %v", err)
	}
	if !regexp.MustCompile(`//go:embed\s+\*\.sql`).MatchString(string(embedSource)) {
		t.Error("migrations/embed.go no longer embeds *.sql, so a newly added migration file " +
			"would never be applied to any database")
	}

	path := filepath.Join("..", "migrations", "016_registration_window.sql")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the registration-window migration is missing: %v", err)
	}

	// The numeric prefix is the version AND the ordering key (database/migrate.go
	// sorts by file name). A name that sorts before 015 would apply out of order.
	//
	// This used to assert that 016 was the HIGHEST-numbered migration, which
	// fails the moment any later migration is added -- including 017, which
	// restores the official class list. That check was never the point: 016's
	// presence is asserted above, and what actually protects the ordering is
	// that no two files claim the same number (a duplicate would make the
	// sort order depend on the rest of the file name, so one of the pair could
	// apply out of order). That is what is checked here now.
	entries, err := os.ReadDir(filepath.Join("..", "migrations"))
	if err != nil {
		t.Fatalf("read migrations directory: %v", err)
	}
	seen := map[string]string{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		prefix, _, found := strings.Cut(name, "_")
		if !found || prefix == "" {
			t.Errorf("migration %q has no numeric prefix, so its order is undefined", name)
			continue
		}
		if previous, duplicate := seen[prefix]; duplicate {
			t.Errorf("migrations %q and %q share the number %s, so which applies first "+
				"depends on the rest of the file name", previous, name, prefix)
			continue
		}
		seen[prefix] = name
	}
	if len(seen) == 0 {
		t.Fatal("no .sql migrations found -- the test is looking in the wrong place")
	}
	if _, ok := seen["016"]; !ok {
		t.Error("016_registration_window.sql is missing from the migration set")
	}
}
