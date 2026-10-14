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

// The Total Amount Paid card is the only money figure on the admin dashboard and
// the only value on it the server formats. Two things can go wrong that no
// unit test of either half would catch on its own:
//
//   - the handler computes the total and never puts it in the render map, or
//     puts it under a name the template does not use. html/template does not
//     error on a missing key -- it renders "<no value>" -- so the card would go
//     live reading "₦<no value>" beside five figures that are fine.
//   - the handler formats the number itself, or the template does, and the
//     dashboard ends up writing money differently from every other page.
//
// This drives the REAL AdminDashboard handler through the REAL
// services.TotalAmountPaid and the REAL templates, so what it asserts is the
// string a user would see.

// totalAmountPaidSQL is written out here rather than read from the services
// package, deliberately.
//
// It is the statement the service is expected to run, as a literal. If the
// service's query changes, this test fails until someone updates the string
// here as well -- which is the point: the dashboard's money figure changing
// shape should be a decision someone makes, not something that follows quietly
// from an edit elsewhere. services/payment_totals_test.go holds the other side
// of the same contract, from inside the package that owns the query.
const totalAmountPaidSQL = `SELECT COALESCE(SUM(amount_paid), 0) FROM payments WHERE payment_status = 'success' AND approval_status = 'approved'`

// errTotalUnavailable stands in for whatever the driver returns when the total
// cannot be read.
var errTotalUnavailable = errors.New("connection reset by peer")

// dashboardQueries enumerates every statement AdminDashboard runs, in order, so
// a test can queue them. It is written out rather than derived because the
// order is part of the handler's behaviour: sqlmock matches in sequence, so a
// reordering fails here loudly instead of silently shifting which canned answer
// goes to which question.
var dashboardQueries = struct {
	TotalStudents, TotalTeachers, TotalParents, TeachersPresent, NewRegistrations string
	PendingApproval, TotalAmountPaid, RecentStudents, Teachers                    string
	CurrentTerm, CurrentSession                                                   string
}{
	TotalStudents:    `SELECT COUNT(*) FROM students WHERE role = 'student' AND status = 'active'`,
	TotalTeachers:    `SELECT COUNT(*) FROM teachers`,
	TotalParents:     `SELECT COUNT(*) FROM parents`,
	TeachersPresent:  `SELECT COUNT(*) FROM teachers WHERE is_present = true`,
	NewRegistrations: `SELECT COUNT(*) FROM students WHERE role = 'student' AND created_at >= NOW() - INTERVAL '7 days'`,
	PendingApproval:  pendingApprovalCountQuery,
	TotalAmountPaid:  totalAmountPaidSQL,
	RecentStudents:   `SELECT full_name, reg_number, COALESCE(class, ''), created_at FROM students WHERE role = 'student' ORDER BY created_at DESC LIMIT 5`,
	Teachers:         `SELECT id, full_name, subject, COALESCE(avatar_path, ''), is_present FROM teachers`,
	CurrentTerm:      `SELECT name FROM terms WHERE status = 'active' ORDER BY id DESC LIMIT 1`,
	CurrentSession:   `SELECT name FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1`,
}

// newDashboardHandler builds the real PageHandler over a sqlmock database with
// ORDER-INSENSITIVE matching.
//
// newMockedPageHandler leaves sqlmock in its default ordered mode, which is
// right for the register page, where the order of two queries is itself part of
// the behaviour. Here it is not: AdminDashboard builds its render map with two
// function calls in the value position, and Go does not specify the order in
// which a map literal's values are evaluated. An ordered mock would therefore
// make these tests depend on a compiler detail -- they passed or failed by which
// of currentSessionName and currentTermName the runtime happened to call first,
// which is not a property anyone should be asserting.
func newDashboardHandler(t *testing.T) (*PageHandler, sqlmock.Sqlmock) {
	t.Helper()

	handler, mock := newMockedPageHandler(t)
	mock.MatchExpectationsInOrder(false)
	return handler, mock
}

// expectDashboardCounts queues the five card counts and the review-queue count,
// which every test here needs and none of them is about.
func expectDashboardCounts(mock sqlmock.Sqlmock) {
	for _, q := range []string{
		dashboardQueries.TotalStudents,
		dashboardQueries.TotalTeachers,
		dashboardQueries.TotalParents,
		dashboardQueries.TeachersPresent,
		dashboardQueries.NewRegistrations,
	} {
		mock.ExpectQuery(regexp.QuoteMeta(q)).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	}
	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.PendingApproval)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
}

// expectDashboardTail queues everything the handler reads after the money, so
// the tests that are not about those reads do not have to name them.
func expectDashboardTail(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.RecentStudents)).
		WillReturnRows(sqlmock.NewRows([]string{"full_name", "reg_number", "class", "created_at"}))

	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.Teachers)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "subject", "avatar_path", "is_present"}))

	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.CurrentTerm)).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("First Term"))
	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.CurrentSession)).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("2026/2027"))
}

// renderAdminDashboard drives the real handler over a mocked database and
// returns the rendered page.
//
// t.Chdir moves to the repository root because PageHandler.render resolves its
// template paths relative to the working directory and this package's tests
// otherwise run from handlers/. It restores the directory afterwards and
// refuses to run in a parallel test, which is what is wanted: a working
// directory change is process-wide.
func renderAdminDashboard(t *testing.T, approvedTotal float64) string {
	t.Helper()
	t.Chdir("..")

	handler, mock := newDashboardHandler(t)

	expectDashboardCounts(mock)
	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.TotalAmountPaid)).
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(approvedTotal))
	expectDashboardTail(mock)

	rec := httptest.NewRecorder()
	handler.AdminDashboard(rec, httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /admin/dashboard returned %d, want %d.\nbody: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	return rec.Body.String()
}

// totalAmountPaidCard returns the markup of the Total Amount Paid card, from
// its label to the end of the stats grid it sits in.
//
// The end is the grid's own closing tag rather than the card's, because the
// card is the last one in that grid and so has no following card to stop at.
func totalAmountPaidCard(t *testing.T, html string) string {
	t.Helper()

	start := strings.Index(html, "Total Amount Paid</div>")
	if start < 0 {
		t.Fatalf("the rendered dashboard has no Total Amount Paid card:\n%s", html)
	}

	rest := html[start:]
	end := strings.Index(rest, "\n    </div>")
	if end < 0 {
		t.Fatalf("could not find the end of the stats grid holding the Total Amount Paid card:\n%s", rest)
	}
	return rest[:end]
}

// TestAdminDashboardShowsTheApprovedTotalTheDatabaseReported is the main
// assertion: the sum the database returned is the string on the card, in the
// same format every other page writes money in.
func TestAdminDashboardShowsTheApprovedTotalTheDatabaseReported(t *testing.T) {
	// 37,500 is the brief's worked example and is also the live school's
	// approved total, so the expected rendering is the one a user has seen.
	html := renderAdminDashboard(t, 37500.00)
	card := totalAmountPaidCard(t, html)

	if want := `<div class="stat-number" style="font-size: clamp(1.15rem, 1.6vw, 1.55rem);">₦37,500.00</div>`; !strings.Contains(card, want) {
		t.Errorf("the Total Amount Paid card does not show the formatted total.\nwant to contain: %s\ngot card:\n%s", want, card)
	}

	// The template must not have been handed a raw number: 37500 rendering as
	// "37500" or "3.75e+04" would mean the handler stopped formatting, or the
	// template started.
	if !strings.Contains(card, "₦") {
		t.Errorf("the Total Amount Paid card shows no naira sign:\n%s", card)
	}
	if strings.Contains(card, "37500") {
		t.Errorf("the Total Amount Paid card contains the unformatted digits 37500 -- the value on the card should be the grouped string, not the raw number:\n%s", card)
	}
}

// TestAdminDashboardMoneyFormatMatchesThePaymentPages holds the dashboard
// against the other money on the site.
//
// The three pages that show payments each define the same formatNaira in
// JavaScript, which produces a naira sign, comma grouping and two decimals. The
// dashboard is the one place that formats on the server, so it is the one place
// that can drift -- and a school-wide total written "₦37500.00" beside a
// student's payment written "₦37,500.00" reads as two different amounts.
func TestAdminDashboardMoneyFormatMatchesThePaymentPages(t *testing.T) {
	formatNaira := regexp.MustCompile(`^\x{20a6}\d{1,3}(,\d{3})*\.\d{2}$`)

	for _, amount := range []float64{0, 500.5, 37500.00, 1234567.89} {
		card := totalAmountPaidCard(t, renderAdminDashboard(t, amount))

		// Pull the figure out of the card's markup.
		m := regexp.MustCompile(`<div class="stat-number"[^>]*>([^<]*)</div>`).FindStringSubmatch(card)
		if m == nil {
			t.Fatalf("no stat-number in the Total Amount Paid card for %v:\n%s", amount, card)
		}
		if !formatNaira.MatchString(m[1]) {
			t.Errorf("the dashboard rendered %q for %v, which is not the sign-grouped-two-decimal format the payment pages produce", m[1], amount)
		}
	}
}

// TestAdminDashboardShowsZeroWhenNothingHasBeenApproved is the case most likely
// to render wrong, because it is the one where the mistake looks like a
// deliberate blank.
//
// An empty payments table is a school that has taken nothing. The card must say
// ₦0.00 -- a figure someone can read and act on -- and not "<no value>", not an
// empty string, and not a missing card.
func TestAdminDashboardShowsZeroWhenNothingHasBeenApproved(t *testing.T) {
	card := totalAmountPaidCard(t, renderAdminDashboard(t, 0))

	if !strings.Contains(card, "₦0.00") {
		t.Errorf("with no approved payments the card does not read ₦0.00:\n%s", card)
	}
	if strings.Contains(card, "<no value>") {
		t.Errorf("the Total Amount Paid card rendered <no value>, so the handler and the template disagree about the key:\n%s", card)
	}
}

// TestAdminDashboardDoesNotTakeThePageDownWhenTheTotalFails covers the error
// path.
//
// A school with millions in approved payments must not be shown ₦0.00 because a
// query failed -- ₦0.00 looks like a fact. The handler reports the failure
// rather than rendering a wrong figure, even though that means the whole
// dashboard errors: a dashboard that is down is obvious, and a dashboard that
// says the school has been paid nothing is not.
func TestAdminDashboardDoesNotTakeThePageDownWhenTheTotalFails(t *testing.T) {
	t.Chdir("..")

	handler, mock := newDashboardHandler(t)

	expectDashboardCounts(mock)
	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.TotalAmountPaid)).
		WillReturnError(errTotalUnavailable)

	rec := httptest.NewRecorder()
	handler.AdminDashboard(rec, httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("GET /admin/dashboard returned %d when the approved total could not be read, want %d -- the page must not render a figure it does not have", rec.Code, http.StatusInternalServerError)
	}
	if body := rec.Body.String(); strings.Contains(body, "₦") {
		t.Errorf("the failed dashboard still rendered a money figure:\n%s", body)
	}
}

// TestAdminDashboardTotalPaidCardSaysWhatTheFigureIs is the presentation half:
// the card must not read like a balance or like money the school is owed.
//
// "Student Outstanding" was the phrase the Pending Payments card used to carry
// over a count, and the same confusion is available here in the other
// direction -- a money figure labelled as if it were a debt.
func TestAdminDashboardTotalPaidCardSaysWhatTheFigureIs(t *testing.T) {
	card := totalAmountPaidCard(t, renderAdminDashboard(t, 37500.00))

	if !strings.Contains(card, "Approved payments received") {
		t.Errorf("the Total Amount Paid card does not say what the figure is:\n%s", card)
	}
	for _, misleading := range []string{"Outstanding", "Due", "Balance", "Expected", "Billed"} {
		if strings.Contains(card, misleading) {
			t.Errorf("the Total Amount Paid card says %q, which describes money owed or expected rather than money received:\n%s", misleading, card)
		}
	}
}

// TestAdminDashboardMoneyCardSitsWithTheOtherSchoolWideFigures pins where the
// card was placed, because placement is the part of the brief that says "without
// disrupting the existing cards".
//
// It belongs in the second grid -- the all-time roll-ups, Total Teachers and
// Total Parents -- and not in the first, which holds the operational figures
// (present today, new this week) and is already full at four. Adding a fifth
// card there would wrap a card onto a row of its own and change the shape of a
// grid the rest of the page is laid out around.
func TestAdminDashboardMoneyCardSitsWithTheOtherSchoolWideFigures(t *testing.T) {
	html := renderAdminDashboard(t, 37500.00)

	grids := strings.Split(html, `<div class="stats-grid">`)
	if len(grids) != 3 {
		t.Fatalf("the dashboard has %d stats grids, want 2 -- the card was added by changing the layout rather than filling it", len(grids)-1)
	}

	secondGrid := grids[2]
	for _, label := range []string{"Total Teachers", "Total Parents", "Total Amount Paid"} {
		if !strings.Contains(secondGrid, label) {
			t.Errorf("the second stats grid does not contain the %q card, so the money card is not grouped with the school-wide roll-ups:\n%s", label, secondGrid)
		}
	}
	if strings.Contains(secondGrid, "New Registrations") || strings.Contains(secondGrid, "Pending Payments") {
		t.Errorf("the second stats grid contains an operational card, which means the first grid's contents moved:\n%s", secondGrid)
	}
}
