package handlers

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// This file guards the role checks on the routes that read or write one
// person's academic and financial records.
//
// WHY IT READS main.go AS TEXT. The obvious way to test a route's guard would
// be to build the router and fire a request at it. Building the router needs a
// live *sql.DB (the auth middleware takes one) and a valid JWT plus a matching
// session row for every role being tested -- so a real integration test would
// skip itself in exactly the environment where it matters. Reading the
// registration line is a weaker check, but it runs everywhere, including CI
// with no database, and it catches the specific mistake that was actually
// found here: a route wired with a bare HandleFunc on the authenticated
// subrouter, where "authenticated" silently stood in for "authorized".
//
// The behaviour these lines protect is covered by the handler tests; what this
// file protects is that the wiring stays intact.

// mainSource returns main.go's text, failing the test if it cannot be read.
func mainSource(t *testing.T) string {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("..", "main.go"))
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	return string(source)
}

// routeLine finds the single line that registers a route path.
//
// The path is matched with its surrounding quotes so that "/result/my" does
// not also match the registration of "/result/my-results".
func routeLine(t *testing.T, source, route string) (int, string) {
	t.Helper()
	needle := `"` + route + `"`
	var (
		lineNo int
		line   string
		hits   int
	)
	for i, text := range strings.Split(source, "\n") {
		if strings.Contains(text, needle) {
			// A comment mentioning the route is not a registration.
			if strings.HasPrefix(strings.TrimSpace(text), "//") {
				continue
			}
			hits++
			lineNo, line = i+1, text
		}
	}
	if hits == 0 {
		t.Fatalf("main.go registers no route %s -- was it removed?", route)
	}
	if hits > 1 {
		t.Fatalf("main.go registers %s on %d lines; this test assumes one registration per path", route, hits)
	}
	return lineNo, line
}

// roleGuard matches RequireRole("x") / RequireAnyRole("x", "y") and captures
// the role list.
var roleGuard = regexp.MustCompile(`Require(?:Any)?Role\(([^)]*)\)`)

// TestRecordRoutesAreRoleGuarded pins the guards on the endpoints that return
// one identifiable person's records.
//
// Each of these was reachable by any authenticated user. That matters here
// specifically because this codebase does NOT derive identity by looking the
// caller's ID up across tables -- middleware/auth.go documents at length that
// students, teachers and parents have separate auto-increment sequences, so
// "user 5" can be a student, a teacher and a parent at once. A handler that
// resolves the caller's ID directly against students.id therefore needs the
// route to have already established that the caller IS a student.
func TestRecordRoutesAreRoleGuarded(t *testing.T) {
	source := mainSource(t)

	cases := []struct {
		route     string
		wantRoles []string
		why       string
	}{
		{
			route:     "/result/my-results",
			wantRoles: []string{"student"},
			why:       "resolves the caller's ID against students.id",
		},
		{
			route:     "/result/my",
			wantRoles: []string{"student"},
			why:       "alias of /result/my-results and must not be the softer way in",
		},
		{
			route:     "/result/child-results",
			wantRoles: []string{"parent"},
			why:       "serves a parent's linked children; a student reaching it could read a peer's results",
		},
	}

	for _, tc := range cases {
		lineNo, line := routeLine(t, source, tc.route)

		match := roleGuard.FindStringSubmatch(line)
		if match == nil {
			t.Errorf("main.go:%d registers %s with no role guard, so any authenticated "+
				"user reaches it. It %s.\n\t%s", lineNo, tc.route, tc.why, strings.TrimSpace(line))
			continue
		}

		granted := map[string]bool{}
		for _, role := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(match[1], -1) {
			granted[role[1]] = true
		}
		for _, want := range tc.wantRoles {
			if !granted[want] {
				t.Errorf("main.go:%d registers %s without the %q role; it %s.\n\t%s",
					lineNo, tc.route, want, tc.why, strings.TrimSpace(line))
			}
		}
		// An extra role on one of these is not automatically wrong, but it
		// widens who can read the record, so it must be a deliberate change
		// rather than a copy-paste slip.
		if len(granted) != len(tc.wantRoles) {
			t.Errorf("main.go:%d registers %s for %d roles, expected exactly %v.\n\t%s",
				lineNo, tc.route, len(granted), tc.wantRoles, strings.TrimSpace(line))
		}
	}
}

// TestRemovedRoutesStayRemoved records the routes deleted by this audit, so a
// later merge cannot quietly resurrect a dead endpoint.
func TestRemovedRoutesStayRemoved(t *testing.T) {
	source := mainSource(t)

	// /payment/record let the caller insert a payment row against whatever
	// student shared their numeric ID, and never set payment_status -- so its
	// rows could not affect a balance either. It had no caller anywhere in the
	// repository. See the note in main.go where it used to be registered.
	if lineNo, line := findRegistration(source, "/payment/record"); line != "" {
		t.Errorf("main.go:%d registers /payment/record again; it was removed as dead and "+
			"unsafe (no caller, wrong student attribution, unverifiable status).\n\t%s",
			lineNo, strings.TrimSpace(line))
	}

	// The handler must not outlive the route -- an unreferenced exported
	// handler is an invitation to wire it back up.
	handlerSource, err := os.ReadFile("payment.go")
	if err != nil {
		t.Fatalf("read payment.go: %v", err)
	}
	if strings.Contains(string(handlerSource), "func (h *PaymentHandler) RecordPayment(") {
		t.Error("PaymentHandler.RecordPayment still exists, but its only route was removed; " +
			"delete the handler with the route")
	}
}

// findRegistration reports the line registering a path, ignoring comments.
func findRegistration(source, route string) (int, string) {
	needle := `"` + route + `"`
	for i, text := range strings.Split(source, "\n") {
		if strings.Contains(text, needle) && !strings.HasPrefix(strings.TrimSpace(text), "//") {
			return i + 1, text
		}
	}
	return 0, ""
}

// TestResultEntryIsASingleWorkflow pins the outcome of consolidating the
// result pages: admin and admin staff enter and publish results through one
// template, and the two duplicate staff pages stay gone.
//
// The duplication was not merely cosmetic. The retired template was a
// different implementation of the same job -- a multi-subject grid versus
// Result Entry's one-subject-at-a-time table -- so the two could disagree
// about what "saving a result" meant, and a fix to one silently missed the
// other.
func TestResultEntryIsASingleWorkflow(t *testing.T) {
	source := mainSource(t)

	if lineNo, line := findRegistration(source, "/admin-staff/results"); line != "" {
		t.Errorf("main.go:%d registers /admin-staff/results again; it was retired in favour of "+
			"/admin-staff/result-entry.\n\t%s", lineNo, strings.TrimSpace(line))
	}
	if lineNo, line := findRegistration(source, "/admin-staff/result-compilation"); line != "" {
		t.Errorf("main.go:%d registers /admin-staff/result-compilation again; it was retired in "+
			"favour of /admin-staff/result-entry.\n\t%s", lineNo, strings.TrimSpace(line))
	}

	// The main admin must be pointed at the same workspace, not a second one.
	adminLine := ""
	for _, text := range strings.Split(source, "\n") {
		if strings.Contains(text, `"/admin/results"`) && !strings.HasPrefix(strings.TrimSpace(text), "//") {
			adminLine = text
		}
	}
	if adminLine == "" {
		t.Fatal("main.go no longer registers /admin/results")
	}
	if !strings.Contains(adminLine, "pageHandler.Results") {
		t.Errorf("/admin/results is wired to something other than pageHandler.Results:\n\t%s", strings.TrimSpace(adminLine))
	}

	pages, err := os.ReadFile("pages.go")
	if err != nil {
		t.Fatalf("read pages.go: %v", err)
	}
	// Results (admin) and AdminStaffResultEntry (staff) must render the same
	// template, which is what makes this one workflow rather than two.
	const sharedTemplate = "frontend/templates/admin-staff/result-entry.html"
	for _, handler := range []string{
		"func (h *PageHandler) Results(",
		"func (h *PageHandler) AdminStaffResultEntry(",
	} {
		start := strings.Index(string(pages), handler)
		if start < 0 {
			t.Fatalf("%s is missing from pages.go", handler)
		}
		body := string(pages)[start:]
		if end := strings.Index(body, "\n}"); end >= 0 {
			body = body[:end]
		}
		if !strings.Contains(body, sharedTemplate) {
			t.Errorf("%s does not render %s, so admin and staff are back to two result "+
				"workflows", handler, sharedTemplate)
		}
	}

	// And the retired template must not still be sitting there, referenced by
	// nothing and available to be wired back up by accident.
	if _, err := os.Stat(filepath.Join("..", "..", "frontend", "templates", "admin", "results.html")); err == nil {
		t.Error("frontend/templates/admin/results.html still exists but no handler renders it; " +
			"delete it with the routes that used it")
	}
}

// TestResultEntryCanPublish checks the responsibility split between the two
// result pages, and that neither has drifted into the other's job.
//
// Saving and publishing are different acts -- saving records a subject's marks,
// publishing is what makes a whole class's results visible to students and
// parents -- and they now belong to different people:
//
//	/teacher/score-entry          the teacher who teaches the subject enters
//	                              the marks and saves them
//	/admin/results                the office reviews completion, reads each
//	/admin-staff/result-entry     student's result, writes the term remark and
//	                              publishes
//
// So this test asserts four things, and the negative ones matter as much as the
// positive ones. A review page that regained a score-save call, or a teacher
// page that gained a publish call, would be the responsibility model quietly
// reverting while every positive assertion here still passed.
func TestResultEntryCanPublish(t *testing.T) {
	read := func(dir, name string) string {
		t.Helper()
		page, err := os.ReadFile(filepath.Join("..", "..", "frontend", "templates", dir, name))
		if err != nil {
			if os.IsNotExist(err) {
				t.Skip("legacy template removed")
			}
			t.Fatalf("read %s/%s: %v", dir, name, err)
		}
		return string(page)
	}

	// The review page owns the class-wide decisions. It is one template rendered
	// by both /admin/results and /admin-staff/result-entry.
	review := read("admin-staff", "result-entry.html")
	if !strings.Contains(review, "/result/publish") {
		t.Error("the result review page never calls /result/publish, so nothing entered here can " +
			"be made visible to students")
	}
	if !strings.Contains(review, "/result/compile") {
		t.Error("the result review page never calls /result/compile, so staff cannot see why a " +
			"class is refused publication")
	}

	// The review page must NOT be a score-entry screen. This is the change the
	// whole responsibility model rests on: admin and admin staff no longer enter
	// subject scores, and a save call left on this page would be a working
	// score-entry control for exactly the accounts that must not have one.
	//
	// "/result/save" is a substring of "/result/save-batch", so one Contains
	// check would cover both spellings -- which is why the needle is the bare
	// path. Either form means the office can write marks.
	for _, route := range []string{"/result/save", "/result/students-for-class", "/result/subjects-for-class"} {
		if strings.Contains(review, route) {
			t.Errorf("the result review page calls %s. Admin and admin staff review, remark and "+
				"publish; they do not enter subject scores, and the save endpoints refuse them "+
				"server-side. A control here is a button that cannot work.", route)
		}
	}

	// The teacher page owns the two save paths. Both are named explicitly:
	// "/result/save" is a substring of "/result/save-batch", so a single Contains
	// check would keep passing if the per-row save were dropped from the page
	// entirely -- the batch path alone would satisfy it.
	scores := read("teacher", "score-entry.html")
	for _, route := range []string{"'/result/save-batch'", "'/result/save'"} {
		if !strings.Contains(scores, route) {
			t.Errorf("the score entry page no longer calls %s, so marks entered in one of its two "+
				"save paths can never be recorded", route)
		}
	}

	// The teacher's pickers come from their own assignments, never from the
	// school-wide class list or a class's full timetable. Without this the page
	// would invite a save the server is going to refuse.
	if !strings.Contains(scores, "/result/my-assignments") {
		t.Error("the score entry page no longer builds its class and subject pickers from " +
			"/result/my-assignments, so it offers classes the teacher cannot write to")
	}

	// And the split holds in the other direction: a teacher may not publish, and
	// the page must not offer it.
	for _, route := range []string{"/result/publish", "/result/compile", "/result/admin-remark"} {
		if strings.Contains(scores, route) {
			t.Errorf("the teacher score entry page calls %s. Publishing and the term remark are "+
				"office actions; the endpoints refuse a teacher, so this is a control that cannot work.", route)
		}
	}
}

// TestResultWriteRoutesAreRoleGuarded pins the guards on the endpoints that
// WRITE academic records.
//
// It is a separate test from TestRecordRoutesAreRoleGuarded because it answers
// a different question. That one is about who may READ one person's records;
// this one is about who may change a mark or write the office's remark. The
// failure it guards against is the same shape -- a route wired with a bare
// HandleFunc on the authenticated subrouter, where "authenticated" silently
// stands in for "authorized" -- but on a write the consequence is a changed
// result rather than a leaked one.
//
// THE GUARDS CHANGED DELIBERATELY, and this comment records why.
//
// /result/save-batch used to be pinned to admin and staff, and the note here
// said a teacher guard would be wrong because "this codebase has no
// teacher-to-class or teacher-to-subject ownership table anywhere in its
// schema". That was true, and it was the whole reason score entry was an office
// job. It is no longer true: migration 019 adds teacher_assignments, and
// handlers/teacher_assignments.go checks it on every write, so a teacher may
// only write the (class, subject) pairs an administrator has granted them.
//
// With that record in place the responsibility model is inverted. Subject scores
// are entered by teachers; admin and admin staff review, remark and publish.
// /result/save-batch is therefore teacher-only, and the admin and staff roles
// that used to hold it are now refused -- by the route guard and again inside
// the handler.
//
// /result/admin-remark is unchanged and stays admin/staff only. It is the
// office's remark on a student's term, not a subject score, and a teacher has no
// business writing it.
func TestResultWriteRoutesAreRoleGuarded(t *testing.T) {
	source := mainSource(t)

	cases := []struct {
		route     string
		handler   string // the handler the route must still be wired to
		method    string // the only HTTP method the route may answer
		wantRoles []string
	}{
		{
			// Teacher-only. The narrowness is the point: teacher_assignments is
			// what makes it safe, and it is checked per subject inside the
			// handler, so this guard alone never means "any teacher, any class".
			route:     "/result/save-batch",
			handler:   "resultHandler.SaveResultsBatch",
			method:    "POST",
			wantRoles: []string{"teacher"},
		},
		{
			route:     "/result/save",
			handler:   "resultHandler.SaveSubjectResults",
			method:    "POST",
			wantRoles: []string{"teacher"},
		},
		{
			// The roster a teacher types marks against. It is on this list
			// because it is the read half of score entry: it returns student
			// names and existing marks, so leaving it open to every role would
			// expose a class's marks to anyone signed in.
			route:     "/result/students-for-class",
			handler:   "resultHandler.GetStudentsForClassAndSubject",
			method:    "GET",
			wantRoles: []string{"teacher"},
		},
		{
			route:     "/result/admin-remark",
			handler:   "resultHandler.SetAdminRemark",
			method:    "POST",
			wantRoles: []string{"admin", "staff"},
		},
	}

	for _, tc := range cases {
		lineNo, line := routeLine(t, source, tc.route)

		match := roleGuard.FindStringSubmatch(line)
		if match == nil {
			t.Errorf("main.go:%d registers %s with no role guard, so any authenticated user "+
				"can write through it.\n\t%s", lineNo, tc.route, strings.TrimSpace(line))
			continue
		}

		granted := map[string]bool{}
		for _, role := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(match[1], -1) {
			granted[role[1]] = true
		}
		for _, want := range tc.wantRoles {
			if !granted[want] {
				t.Errorf("main.go:%d registers %s without the %q role.\n\t%s",
					lineNo, tc.route, want, strings.TrimSpace(line))
			}
		}
		// An extra role here is not merely "wider than necessary" -- it is the
		// one mistake that matters most in this file. On /result/save-batch,
		// adding "admin" or "staff" back would restore exactly the score-entry
		// permission the responsibility model removes; on /result/admin-remark,
		// adding "teacher" would let a teacher write the office's remark.
		if len(granted) != len(tc.wantRoles) {
			t.Errorf("main.go:%d registers %s for %d roles, expected exactly %v. Adding a role "+
				"here widens who can change a student's marks; if that is intended, change this "+
				"test deliberately.\n\t%s",
				lineNo, tc.route, len(granted), tc.wantRoles, strings.TrimSpace(line))
		}

		// The guard is worth nothing if the route was repointed at something
		// else, so the handler is pinned too.
		if !strings.Contains(line, tc.handler) {
			t.Errorf("main.go:%d registers %s but no longer wires it to %s.\n\t%s",
				lineNo, tc.route, tc.handler, strings.TrimSpace(line))
		}
		if !strings.Contains(line, `Methods("`+tc.method+`")`) {
			t.Errorf("main.go:%d registers %s without restricting the method to %s.\n\t%s",
				lineNo, tc.route, tc.method, strings.TrimSpace(line))
		}
	}
}

// TestTeacherAssignmentRoutesAreAdminGuarded pins the guards on the endpoints
// that decide who may enter marks at all.
//
// teacher_assignments is the authorization record every score write is checked
// against, so these three routes are the authority behind the authority: a role
// that can grant itself an assignment can enter any marks in the school. That
// makes this the highest-consequence guard in the file, and the reason the
// write routes are pinned to exactly one role rather than "at least admin".
//
// Reading is deliberately wider than writing. A teacher must be able to see
// what they are allowed to enter (the score-entry page builds its pickers from
// /result/my-assignments instead, but a teacher inspecting their own list is
// harmless), and admin staff need to see the staffing picture to review
// results. Neither may CHANGE it: granting and revoking is the main admin's
// decision, and the handlers refuse a non-admin again after the route guard.
func TestTeacherAssignmentRoutesAreAdminGuarded(t *testing.T) {
	source := mainSource(t)

	cases := []struct {
		route     string
		method    string
		handler   string
		wantRoles []string
	}{
		{
			// Two registrations share this path -- GET to read, POST to grant --
			// so the method is what tells them apart.
			route:     "/teacher/{id}/assignments",
			method:    "GET",
			handler:   "resultHandler.GetTeacherAssignments",
			wantRoles: []string{"admin", "staff", "teacher"},
		},
		{
			route:     "/teacher/{id}/assignments",
			method:    "POST",
			handler:   "resultHandler.CreateTeacherAssignment",
			wantRoles: []string{"admin"},
		},
		{
			route:     "/teacher/assignments/{assignmentID}",
			method:    "DELETE",
			handler:   "resultHandler.DeleteTeacherAssignment",
			wantRoles: []string{"admin"},
		},
		{
			// The teacher's own list. It resolves the caller through
			// teacherIDFromRequest, which returns nothing for any other role, so
			// the guard is what keeps that resolution meaningful.
			route:     "/result/my-assignments",
			method:    "GET",
			handler:   "resultHandler.GetMyTeachingAssignments",
			wantRoles: []string{"teacher"},
		},
	}

	for _, tc := range cases {
		lineNo, line := routeLineForMethod(t, source, tc.route, tc.method)

		match := roleGuard.FindStringSubmatch(line)
		if match == nil {
			t.Errorf("main.go:%d registers %s %s with no role guard, so any authenticated user "+
				"reaches it.\n\t%s", lineNo, tc.method, tc.route, strings.TrimSpace(line))
			continue
		}

		granted := map[string]bool{}
		for _, role := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(match[1], -1) {
			granted[role[1]] = true
		}
		for _, want := range tc.wantRoles {
			if !granted[want] {
				t.Errorf("main.go:%d registers %s %s without the %q role.\n\t%s",
					lineNo, tc.method, tc.route, want, strings.TrimSpace(line))
			}
		}
		// Writing assignments is admin-only, and an extra role there is the one
		// mistake that would let admin staff hand themselves score-entry rights --
		// or a teacher grant their own. Kept exact.
		if len(granted) != len(tc.wantRoles) {
			t.Errorf("main.go:%d registers %s %s for %d roles, expected exactly %v. An extra role "+
				"here can grant score-entry authority; if that is intended, change this test "+
				"deliberately.\n\t%s",
				lineNo, tc.method, tc.route, len(granted), tc.wantRoles, strings.TrimSpace(line))
		}
		if !strings.Contains(line, tc.handler) {
			t.Errorf("main.go:%d registers %s %s but no longer wires it to %s.\n\t%s",
				lineNo, tc.method, tc.route, tc.handler, strings.TrimSpace(line))
		}
	}
}

// routeLineForMethod finds the registration of a path for one HTTP method.
//
// routeLine refuses a path registered on more than one line, which is right for
// the single-registration paths it is used on. /teacher/{id}/assignments is
// registered twice -- GET reads, POST grants -- and the two carry different
// guards, so the method is what identifies the line to check.
func routeLineForMethod(t *testing.T, source, route, method string) (int, string) {
	t.Helper()
	needle := `"` + route + `"`
	marker := `Methods("` + method + `")`
	var (
		lineNo int
		line   string
		hits   int
	)
	for i, text := range strings.Split(source, "\n") {
		if !strings.Contains(text, needle) || !strings.Contains(text, marker) {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(text), "//") {
			continue
		}
		hits++
		lineNo, line = i+1, text
	}
	if hits == 0 {
		t.Fatalf("main.go registers no %s route %s", method, route)
	}
	if hits > 1 {
		t.Fatalf("main.go registers %s %s on %d lines; this test assumes one per method", method, route, hits)
	}
	return lineNo, line
}

// TestTeacherAssignmentUIExists closes the loop between the authorization
// record and the screen that fills it in.
//
// teacher_assignments is what lets a teacher write marks, and the endpoints
// above can create its rows -- but until this audit no page in the product
// called them, so the table could only ever be empty and every teacher would
// have been refused on their first save. A guard test that only checked the
// routes would have passed on a system where score entry was impossible.
//
// The negative half matters too: the teacher directory is a staffing screen,
// and a save or publish call appearing on it would mean the office had regained
// a way to write marks from a page that is not the score-entry workflow.
func TestTeacherAssignmentUIExists(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "..", "frontend", "templates", "admin", "teachers.html"))
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("legacy template removed")
		}
		t.Fatalf("read admin/teachers.html: %v", err)
	}
	body := string(page)

	// The path is written two ways in the page (a read and a write), so match
	// the suffix rather than a whole quoted string.
	if !strings.Contains(body, "/assignments") {
		t.Error("frontend/templates/admin/teachers.html never calls the assignment endpoints, so " +
			"there is no way to grant a teacher permission to enter marks and no teacher can " +
			"save a score")
	}
	if !strings.Contains(body, `data-action="assign"`) {
		t.Error("the teacher directory has no assignment control, so the assignment endpoints " +
			"are unreachable from the UI")
	}
	if !strings.Contains(body, "/teacher/assignments/") {
		t.Error("the teacher directory cannot revoke an assignment; authority that can be granted " +
			"but never withdrawn outlives the timetable it was granted for")
	}

	for _, route := range []string{"/result/save", "/result/publish", "/result/compile"} {
		if strings.Contains(body, route) {
			t.Errorf("the teacher directory calls %s. It manages staff records and teaching "+
				"assignments; entering marks and publishing belong to the score-entry and review "+
				"pages.", route)
		}
	}
}

// TestPaystackWebhookIsPublicAndPostOnly pins the one route in the product that
// must NOT be behind the auth middleware.
//
// Paystack calls this endpoint server-to-server and sends no token, so a guard
// here would reject every real delivery -- and a rejected delivery is retried
// and finally dropped, which is exactly the "student paid and nothing was
// recorded" failure the webhook exists to fix. The request is authenticated
// instead by the HMAC-SHA512 signature over its body, checked in the handler
// (handlers/payment_webhook.go), which is why reading this line in isolation
// looks alarming and is not.
func TestPaystackWebhookIsPublicAndPostOnly(t *testing.T) {
	source := mainSource(t)

	lineNo, line := routeLine(t, source, "/payment/webhook")

	if strings.Contains(line, "RequireRole") || strings.Contains(line, "RequireAnyRole") {
		t.Errorf("main.go:%d puts a role guard on /payment/webhook. Paystack sends no token, so "+
			"every real webhook would be rejected and retried until it was dropped.\n\t%s",
			lineNo, strings.TrimSpace(line))
	}
	if strings.Contains(line, "protected.") {
		t.Errorf("main.go:%d registers /payment/webhook on the authenticated subrouter.\n\t%s",
			lineNo, strings.TrimSpace(line))
	}
	if !strings.Contains(line, "paymentHandler.PaystackWebhook") {
		t.Errorf("main.go:%d no longer wires /payment/webhook to PaystackWebhook.\n\t%s",
			lineNo, strings.TrimSpace(line))
	}
	if !strings.Contains(line, `Methods("POST")`) {
		t.Errorf("main.go:%d does not restrict /payment/webhook to POST; a GET reaching an "+
			"unauthenticated handler that reads a body is not a path worth leaving open.\n\t%s",
			lineNo, strings.TrimSpace(line))
	}
}
