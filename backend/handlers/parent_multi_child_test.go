package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
)

// One parent, many children.
//
// The relationship lives in parent_children, which is a many-to-many table --
// parent_children(parent_id, student_id) with UNIQUE (parent_id, student_id) --
// so the schema has always allowed a parent any number of children. Two things
// in the application did not:
//
//  1. RegisterParent answered "Parent email already registered" with 409 and
//     stopped, so a SECOND child could not be registered for a parent already on
//     file -- and since parents.email is UNIQUE, creating a second account for
//     that parent was not possible either. The child simply could not be added.
//  2. parent/dashboard.html rendered only children[0] (the chips and the stat
//     cards), so a parent with two children saw one of them and no sign the
//     other existed -- even where the links were correct.
//
// The tests below cover both, plus the boundary that must not move: a parent
// reaches their own children and nobody else's.

// parentDashboardTemplateFiles is what renderParentDashboard parses: the shared
// layout plus the one template both parent pages render.
var parentDashboardTemplateFiles = []string{
	"../../frontend/templates/dashboard-layout.html",
	parentTemplatePath,
}

// renderParentDashboardPage executes the real parent dashboard templates with
// the given view data, exactly as PageHandler.render does (same file list, same
// template name, same map shape).
func renderParentDashboardPage(t *testing.T, data map[string]interface{}) string {
	t.Helper()

	for _, f := range parentDashboardTemplateFiles {
		if _, err := os.Stat(f); os.IsNotExist(err) {
			t.Skipf("legacy template %s removed", f)
		}
	}

	tmpl, err := template.ParseFiles(parentDashboardTemplateFiles...)
	if err != nil {
		t.Fatalf("failed to parse %v: %v", parentDashboardTemplateFiles, err)
	}
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "dashboard-layout", data); err != nil {
		t.Fatalf("failed to execute the parent dashboard: %v", err)
	}
	return out.String()
}

// parentDashboardViewData mirrors the keys parentDashboardView sets for a parent
// whose linked children are the ones supplied. Keeping it in step with that
// function is TestParentTemplateFieldsAreSupplied's job.
func parentDashboardViewData(children []childSummary) map[string]interface{} {
	childName, childClass := "No child linked yet", "-"
	if len(children) > 0 {
		childName = children[0].FullName
		childClass = children[0].Class
	}
	return map[string]interface{}{
		"Title": "Parent Dashboard", "Role": "parent", "UserName": "Ada Okoro", "ParentName": "Ada Okoro",
		"ChildName": childName, "ChildClass": childClass, "Children": children,
		"PaymentStatus": "Unpaid", "RecentResults": []struct {
			Subject, Grade string
			TotalScore     float64
		}{},
		"FeeTotalDue": 0, "FeeTotalPaid": 0, "FeeOutstanding": 0, "FeeStatus": "unpaid",
		"CurrentSession": "2025/2026", "CurrentTerm": "First Term",
	}
}

// TestParentDashboardShowsEveryLinkedChild is the regression for the template
// half of the defect. It renders the real template, because the failure was
// purely one of rendering: the handler was already supplying the whole list as
// .Children, and the page ignored it.
func TestParentDashboardShowsEveryLinkedChild(t *testing.T) {
	children := []childSummary{
		{ID: 11, FullName: "Ada Okoro", RegNumber: "RC-011", Class: "JSS 1"},
		{ID: 12, FullName: "Chidi Okoro", RegNumber: "RC-012", Class: "JSS 3"},
	}

	out := renderParentDashboardPage(t, parentDashboardViewData(children))

	for _, child := range children {
		if !strings.Contains(out, child.FullName) {
			t.Errorf("the dashboard does not show the linked child %q.\n"+
				"A parent with more than one child must see all of them, not just the first.",
				child.FullName)
		}
		if !strings.Contains(out, child.RegNumber) {
			t.Errorf("the dashboard does not show %s's registration number %q",
				child.FullName, child.RegNumber)
		}
	}

	// The stat cards summarise one child. With several linked, they have to name
	// which one, or "Payment Status: Paid" reads as though it covered them all.
	if !strings.Contains(out, "Payment Status &mdash; Ada Okoro") {
		t.Errorf("with more than one child linked, the payment status card does not say "+
			"which child it describes:\n%s", sectionAround(out, "Payment Status"))
	}
}

// TestParentDashboardIsUnchangedForASingleChild pins the other half of the
// requirement: parents who have always had one child must keep the page they
// had. The list gains their child (harmless), and the summary cards gain no
// disambiguation they do not need.
func TestParentDashboardIsUnchangedForASingleChild(t *testing.T) {
	out := renderParentDashboardPage(t, parentDashboardViewData([]childSummary{
		{ID: 11, FullName: "Ada Okoro", RegNumber: "RC-011", Class: "JSS 1"},
	}))

	if !strings.Contains(out, "Ada Okoro") {
		t.Error("a single-child parent's dashboard no longer shows their child")
	}
	if strings.Contains(out, "Payment Status &mdash; ") {
		t.Error("a single-child parent's payment card is disambiguated by name, which it " +
			"does not need -- only the multi-child case should add the child's name")
	}
	if !strings.Contains(out, "Payment Status") {
		t.Error("the payment status card is missing entirely")
	}
}

// TestParentDashboardRendersWithNoChildren covers the empty case, which is the
// one a template error would turn into a blank 500 rather than a page.
func TestParentDashboardRendersWithNoChildren(t *testing.T) {
	out := renderParentDashboardPage(t, parentDashboardViewData([]childSummary{}))

	if !strings.Contains(out, "No child is linked to your account yet") {
		t.Error("a parent with no linked children is not told so on the dashboard")
	}
}

// sectionAround returns a small window of the rendered page around needle, so a
// failure prints the relevant markup rather than the whole document.
func sectionAround(haystack, needle string) string {
	i := strings.Index(haystack, needle)
	if i < 0 {
		return "(not found)"
	}
	end := i + 400
	if end > len(haystack) {
		end = len(haystack)
	}
	return haystack[i:end]
}

// ---------------------------------------------------------------------------
// Registration
// ---------------------------------------------------------------------------

// newParentRegisterRequest builds the POST the admin or admin-staff "Add Parent"
// form makes.
func newParentRegisterRequest(t *testing.T, email, childRegNumber string) *http.Request {
	t.Helper()
	body := fmt.Sprintf(`{"full_name":"Ada Okoro","phone_number":"08030000000",`+
		`"email":%q,"password":"Correct-Horse-9","child_reg_number":%q}`, email, childRegNumber)
	req := httptest.NewRequest(http.MethodPost, "/parent/register", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}

// expectChildLookup queues the registration's first query: resolving the child's
// registration number to a students.id.
func expectChildLookup(mock sqlmock.Sqlmock, regNumber string, childID int) {
	mock.ExpectQuery(`SELECT id FROM students WHERE reg_number = \$1`).
		WithArgs(regNumber).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(childID))
}

// TestRegisterParentAddsAChildToAnExistingParent is the regression for the
// registration half of the defect.
//
// The parent is already on file. The correct outcome is NOT a second account --
// parents.email is UNIQUE, so there cannot be one -- and not a 409 either, which
// is what used to happen and left the office unable to register the child at
// all. It is a new row in parent_children.
//
// ExpectationsWereMet is the load-bearing assertion: sqlmock fails on an
// unexpected statement, so the absence of an INSERT INTO parents expectation
// proves no duplicate account was created, and the presence of the link
// expectation proves the child was attached.
func TestRegisterParentAddsAChildToAnExistingParent(t *testing.T) {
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

	handler := &ParentHandler{DB: db}

	expectChildLookup(mock, "RC-012", 12)
	// The parent already exists: the lookup returns their id rather than no rows.
	mock.ExpectQuery(`SELECT id FROM parents WHERE email = \$1 OR user_name = \$1`).
		WithArgs("ada@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	// Not linked yet.
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM parent_children WHERE parent_id = \$1 AND student_id = \$2`).
		WithArgs(7, 12).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	// LinkParentToStudent verifies both ends exist, then links.
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM parents WHERE id = \$1`).
		WithArgs(7).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM students WHERE id = \$1`).
		WithArgs(12).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectExec(`INSERT INTO parent_children`).
		WithArgs(7, 12).
		WillReturnResult(sqlmock.NewResult(1, 1))

	rec := httptest.NewRecorder()
	handler.RegisterParent(rec, newParentRegisterRequest(t, "ada@example.com", "RC-012"))

	if rec.Code != http.StatusOK {
		t.Fatalf("registering a second child for an existing parent was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}

	var response struct {
		Message  string `json:"message"`
		ParentID int    `json:"parent_id"`
		Created  bool   `json:"created"`
		Linked   bool   `json:"linked"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("the response is not the JSON the form expects: %v (%s)", err, rec.Body.String())
	}
	if response.Created {
		t.Error("the response claims a parent account was created when the parent already existed")
	}
	if !response.Linked {
		t.Error("the response does not report the child as linked")
	}
	if response.ParentID != 7 {
		t.Errorf("the response names parent %d, want the existing parent 7", response.ParentID)
	}
	// The office has to be able to tell "a new account was made" apart from "the
	// child was added to the account that already exists".
	if !strings.Contains(response.Message, "existing parent account") {
		t.Errorf("the message does not say the existing account was reused: %q", response.Message)
	}
}

// TestRegisterParentDoesNotLinkTheSameChildTwice covers the second press of the
// button, and the case where the office re-registers a child who is already
// linked. Linking is idempotent, so the answer is a plain success -- and it must
// NOT delete or recreate anything, because a link that is torn down and rebuilt
// is a link that can be lost.
func TestRegisterParentDoesNotLinkTheSameChildTwice(t *testing.T) {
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

	handler := &ParentHandler{DB: db}

	expectChildLookup(mock, "RC-012", 12)
	mock.ExpectQuery(`SELECT id FROM parents WHERE email = \$1 OR user_name = \$1`).
		WithArgs("ada@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	// Already linked: no INSERT follows, and none is expected.
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM parent_children WHERE parent_id = \$1 AND student_id = \$2`).
		WithArgs(7, 12).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	rec := httptest.NewRecorder()
	handler.RegisterParent(rec, newParentRegisterRequest(t, "ada@example.com", "RC-012"))

	if rec.Code != http.StatusOK {
		t.Fatalf("re-registering an already linked child was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}
	if body := rec.Body.String(); !strings.Contains(body, "already linked") {
		t.Errorf("the response does not say the child was already linked: %s", body)
	}
}

// TestRegisterParentStillCreatesTheFirstAccountAndLinksTheChild covers the path
// that already worked, so the change above cannot have broken it. It also pins
// the linking: an account created with no child attached is the state the office
// cannot see and the parent reads as "the school never linked my child".
func TestRegisterParentStillCreatesTheFirstAccountAndLinksTheChild(t *testing.T) {
	// No mail transport is configured for this test, so sending fails on the
	// missing configuration rather than reaching the network. The handler treats
	// that as a warning and still reports the account as created, which is the
	// behaviour asserted below.
	t.Setenv("MAIL_PROVIDER", "")
	t.Setenv("BREVO_API_KEY", "")
	t.Setenv("SMTP_HOST", "")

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

	handler := &ParentHandler{DB: db}

	expectChildLookup(mock, "RC-011", 11)
	// No parent holds this email yet.
	mock.ExpectQuery(`SELECT id FROM parents WHERE email = \$1 OR user_name = \$1`).
		WithArgs("new.parent@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery(`INSERT INTO parents`).
		WithArgs("Ada Okoro", "08030000000", "new.parent@example.com", "new.parent@example.com",
			sqlmock.AnyArg(), true, "parent", "RC-011", sqlmock.AnyArg(),
			// sms_consent. FALSE because the request body carries no consent
			// field, which must mean "no": the caller has not said the parent
			// agreed, and agreeing cannot be inferred from a phone number.
			false).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(21))
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM parents WHERE id = \$1`).
		WithArgs(21).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM students WHERE id = \$1`).
		WithArgs(11).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectExec(`INSERT INTO parent_children`).
		WithArgs(21, 11).
		WillReturnResult(sqlmock.NewResult(1, 1))

	rec := httptest.NewRecorder()
	handler.RegisterParent(rec, newParentRegisterRequest(t, "new.parent@example.com", "RC-011"))

	if rec.Code != http.StatusCreated {
		t.Fatalf("registering a new parent was answered %d, want %d: %s",
			rec.Code, http.StatusCreated, strings.TrimSpace(rec.Body.String()))
	}
}

// ---------------------------------------------------------------------------
// The boundary that must not move
// ---------------------------------------------------------------------------

// TestParentCanReadTheirOwnChildren confirms the API returns EVERY linked child
// -- the "Parent -> Child A and Parent -> Child B returns both" case, at the
// JSON layer the admin interface and the child picker read.
func TestParentCanReadTheirOwnChildren(t *testing.T) {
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

	handler := &ParentHandler{DB: db}

	// The id reaches the handler as query-string text, so the argument is the
	// string "7" and not the number.
	mock.ExpectQuery(`JOIN parent_children pc`).
		WithArgs("7").
		WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "reg_number", "email", "class", "session", "avatar_path"}).
			AddRow(11, "Ada Okoro", "RC-011", "ada@example.com", "JSS 1", "2025/2026", "/static/uploads/students/a.jpg").
			AddRow(12, "Chidi Okoro", "RC-012", "chidi@example.com", "JSS 3", "2025/2026", nil))

	req := httptest.NewRequest(http.MethodGet, "/parent/7/children?id=7", nil)
	req = middleware.WithIdentity(req, "7", "parent")
	rec := httptest.NewRecorder()
	handler.GetParentChildren(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("a parent reading their own children was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}

	var children []struct {
		ID        int    `json:"id"`
		FullName  string `json:"full_name"`
		RegNumber string `json:"reg_number"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &children); err != nil {
		t.Fatalf("the children response is not valid JSON: %v (%s)", err, rec.Body.String())
	}
	if len(children) != 2 {
		t.Fatalf("a parent with two linked children was returned %d of them: %s", len(children), rec.Body.String())
	}
	if children[0].RegNumber != "RC-011" || children[1].RegNumber != "RC-012" {
		t.Errorf("both children are expected, in name order; got %q and %q",
			children[0].RegNumber, children[1].RegNumber)
	}
}

// TestParentCannotReadAnotherParentsChildren is the isolation rule. It is
// asserted with NO database expectations queued, so any query at all fails the
// ExpectationsWereMet check -- the refusal has to happen before the handler
// looks anything up, not after it has the rows in hand.
func TestParentCannotReadAnotherParentsChildren(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("a parent's request for another parent's children reached the "+
				"database before being refused: %v", err)
		}
		db.Close()
	})

	handler := &ParentHandler{DB: db}

	req := httptest.NewRequest(http.MethodGet, "/parent/9/children?id=9", nil)
	req = middleware.WithIdentity(req, "7", "parent") // parent 7, asking for parent 9's children
	rec := httptest.NewRecorder()
	handler.GetParentChildren(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("parent 7 asking for parent 9's children was answered %d, want %d: %s",
			rec.Code, http.StatusForbidden, strings.TrimSpace(rec.Body.String()))
	}
	if body := rec.Body.String(); strings.Contains(body, "RC-0") {
		t.Errorf("the refusal leaks child data: %s", body)
	}
}

// TestAdminAndStaffMayReadAnyParentsChildren keeps the isolation rule from
// being tightened into a regression: the office has to be able to see a
// parent's linked children in order to manage them.
func TestAdminAndStaffMayReadAnyParentsChildren(t *testing.T) {
	for _, role := range []string{"admin", "staff"} {
		t.Run(role, func(t *testing.T) {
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

			handler := &ParentHandler{DB: db}
			mock.ExpectQuery(`JOIN parent_children pc`).
				WithArgs("9").
				WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "reg_number", "email", "class", "session", "avatar_path"}).
					AddRow(11, "Ada Okoro", "RC-011", "ada@example.com", "JSS 1", "2025/2026", nil))

			req := httptest.NewRequest(http.MethodGet, "/parent/9/children?id=9", nil)
			req = middleware.WithIdentity(req, "admin", role)
			rec := httptest.NewRecorder()
			handler.GetParentChildren(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("%s reading a parent's children was answered %d, want %d: %s",
					role, rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
			}
		})
	}
}

// ---------------------------------------------------------------------------
// The schema the rule rests on
// ---------------------------------------------------------------------------

// TestParentChildrenSchemaAllowsManyChildrenPerParent is the schema half of the
// rule, and it is the half no mock can speak to.
//
// Every handler test above runs against sqlmock, which answers with whatever
// rows it is handed -- it would report a parent with two children just as
// happily if the table carried UNIQUE (parent_id), in which case the second
// link could never have been stored and the test would be describing a database
// that cannot exist. What actually permits a parent to hold any number of
// children is the constraint in 003_parent_child_relationships.sql, so that
// constraint is read and asserted directly.
//
// It reads the migration rather than a live database on purpose. There is no
// throwaway Postgres in this environment, and a test that asserted the shape of
// a table it had created itself would be checking its own transcription of this
// file rather than the file the server actually applies.
//
// The scan covers every migration rather than 003 alone, because the restriction
// this guards against could equally be introduced by a later ALTER TABLE -- and
// migrations here are applied automatically on start, so such a change would
// take effect on the next deploy with nothing to preview it.
func TestParentChildrenSchemaAllowsManyChildrenPerParent(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "migrations", "*.sql"))
	if err != nil {
		t.Fatalf("list the migrations: %v", err)
	}
	if len(paths) == 0 {
		t.Fatal("no migrations found -- the test is looking in the wrong place")
	}

	// Any UNIQUE constraint, however it is spelled and whether it arrives with
	// the CREATE TABLE or a later ALTER TABLE.
	unique := regexp.MustCompile(`(?i)UNIQUE\s*\(([^)]*)\)`)
	// The whitespace inside a column list is not meaningful; the columns are.
	columnsOf := func(list string) []string {
		var cols []string
		for _, col := range strings.Split(list, ",") {
			if col = strings.ToLower(strings.TrimSpace(col)); col != "" {
				cols = append(cols, col)
			}
		}
		return cols
	}
	// Exactly these columns, in any order.
	isExactly := func(cols []string, want ...string) bool {
		if len(cols) != len(want) {
			return false
		}
		for _, w := range want {
			found := false
			for _, c := range cols {
				if c == w {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}

	mentions := 0
	pairIsUnique := false
	for _, path := range paths {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		ddl := string(source)
		if !strings.Contains(ddl, "parent_children") {
			continue
		}
		mentions++

		for _, match := range unique.FindAllStringSubmatch(ddl, -1) {
			cols := columnsOf(match[1])
			if isExactly(cols, "parent_id") {
				t.Errorf("%s puts UNIQUE (parent_id) on parent_children: one child per parent.\n"+
					"A parent must be able to hold any number of children -- that is the whole "+
					"point of this table. The uniqueness belongs on the (parent_id, student_id) "+
					"pair, which is what stops the same child being linked to the same parent "+
					"twice without limiting how many children that parent has.", path)
			}
			if isExactly(cols, "parent_id", "student_id") {
				pairIsUnique = true
			}
		}

		// A link must not outlive the account it points at. Without the cascade,
		// deleting a student leaves a row naming an id that no longer exists, and
		// the parent's child list would try to render it.
		flat := strings.Join(strings.Fields(ddl), " ")
		for _, fk := range []string{
			"REFERENCES parents(id) ON DELETE CASCADE",
			"REFERENCES students(id) ON DELETE CASCADE",
		} {
			if !strings.Contains(flat, fk) {
				t.Errorf("%s does not carry %q, so a deleted parent or student leaves its "+
					"parent_children rows behind", path, fk)
			}
		}
	}

	if mentions == 0 {
		t.Fatal("no migration creates or alters parent_children -- the relationship this " +
			"suite is about has no table behind it")
	}
	if !pairIsUnique {
		t.Error("no migration makes (parent_id, student_id) unique on parent_children, so " +
			"nothing stops the same child being linked to the same parent twice")
	}
}

// TestParentAccountIsUniquePerPerson pins the other side of the reuse rule: the
// columns RegisterParent looks a parent up by are the ones the database will not
// let two accounts share. If either stopped being unique, the "reuse the existing
// parent" branch would be looking for a collision that the schema no longer
// prevents, and two accounts could hold the same address.
func TestParentAccountIsUniquePerPerson(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "migrations", "*.sql"))
	if err != nil {
		t.Fatalf("list the migrations: %v", err)
	}

	// The CREATE TABLE, with newlines flattened so the columns can be read as one
	// run of text.
	create := regexp.MustCompile(`(?is)CREATE TABLE IF NOT EXISTS parents\s*\((.*?)\n\s*\)`)
	checked := 0
	for _, path := range paths {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		match := create.FindStringSubmatch(string(source))
		if match == nil {
			continue
		}
		checked++

		body := strings.Join(strings.Fields(match[1]), " ")
		for _, column := range []string{"email", "user_name"} {
			// Column, its type, then NOT NULL and UNIQUE in whichever order they
			// were written -- the declaration is read up to the next comma.
			declaration := regexp.MustCompile(`(?i)(?:^|,\s*)` + column + `\s+[^,]*`).FindString(body)
			if declaration == "" {
				t.Fatalf("%s no longer declares parents.%s", path, column)
			}
			if !strings.Contains(strings.ToUpper(declaration), "UNIQUE") {
				t.Errorf("%s: parents.%s is not UNIQUE.\n"+
					"RegisterParent resolves an existing parent by this column and reuses "+
					"that account rather than creating a second one. Without the unique "+
					"constraint the lookup can match more than one account, and two parents "+
					"can hold the same login identity.", path, column)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no migration creates the parents table -- has it been renamed?")
	}
}
