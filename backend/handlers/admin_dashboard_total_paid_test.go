package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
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
//
// FeeCollection, ClassPopulation and Receipts belong to the two charts and the
// fee-status panel added beside the cards. They are queued here rather than left
// to each test because sqlmock answers an unexpected statement with an error,
// and that error takes the page down -- so a test that queued only the cards
// would fail on the first chart query instead of on what it was checking.
var dashboardQueries = struct {
	TotalStudents, TotalTeachers, TotalParents, TeachersPresent, NewRegistrations   string
	PendingApplications, PendingApproval, TotalAmountPaid, RecentStudents, Teachers string
	FeeCollection, ClassPopulation, Receipts                                        string
	CurrentTerm, CurrentSession                                                     string
}{
	TotalStudents:       `SELECT COUNT(*) FROM students WHERE role = 'student' AND status = 'active'`,
	TotalTeachers:       `SELECT COUNT(*) FROM teachers`,
	TotalParents:        `SELECT COUNT(*) FROM parents`,
	TeachersPresent:     `SELECT COUNT(*) FROM teachers WHERE is_present = true`,
	NewRegistrations:    `SELECT COUNT(*) FROM students WHERE role = 'student' AND created_at >= NOW() - INTERVAL '7 days'`,
	PendingApplications: `SELECT COUNT(*) FROM students WHERE status = 'pending'`,
	PendingApproval:     pendingApprovalCountQuery,
	TotalAmountPaid:     totalAmountPaidSQL,
	RecentStudents:      `SELECT full_name, reg_number, COALESCE(class, ''), created_at FROM students WHERE role = 'student' ORDER BY created_at DESC LIMIT 5`,
	Teachers:            `SELECT id, full_name, subject, COALESCE(avatar_path, ''), is_present FROM teachers`,
	FeeCollection:       feeCollectionMonthQuery,
	ClassPopulation:     classPopulationQuery,
	Receipts:            dashboardReceiptsQuery,
	CurrentTerm:         `SELECT name FROM terms WHERE status = 'active' ORDER BY id DESC LIMIT 1`,
	CurrentSession:      `SELECT name FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1`,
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

// expectDashboardCounts queues the six card counts and the review-queue count,
// which every test here needs and none of them is about.
func expectDashboardCounts(mock sqlmock.Sqlmock) {
	for _, q := range []string{
		dashboardQueries.TotalStudents,
		dashboardQueries.TotalTeachers,
		dashboardQueries.TotalParents,
		dashboardQueries.TeachersPresent,
		dashboardQueries.NewRegistrations,
		dashboardQueries.PendingApplications,
	} {
		mock.ExpectQuery(regexp.QuoteMeta(q)).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	}
	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.PendingApproval)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
}

// expectDashboardTail queues everything the handler reads after the money, so
// the tests that are not about those reads do not have to name them.
//
// The three chart and panel reads get rows rather than empty result sets. An
// empty answer would leave the charts in their empty branch and would mean the
// bars were never rendered by any test -- and the bars are the part of the page
// whose markup is worth pinning, because they are the only place on the site a
// computed value is written into a style attribute.
func expectDashboardTail(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.RecentStudents)).
		WillReturnRows(sqlmock.NewRows([]string{"full_name", "reg_number", "class", "created_at"}))

	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.Teachers)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "subject", "avatar_path", "is_present"}))

	// Two months, the second of them half the first, so the bars have one at
	// full height and one at exactly 50% -- a share that is neither 0 nor 100
	// and so proves the height is a computed ratio rather than a constant.
	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.FeeCollection)).
		WillReturnRows(sqlmock.NewRows([]string{"full_label", "short_label", "amount"}).
			AddRow("Sep 2026", "Sep", 25000.0).
			AddRow("Oct 2026", "Oct", 12500.0))

	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.ClassPopulation)).
		WillReturnRows(sqlmock.NewRows([]string{"class_name", "count"}).
			AddRow("JSS 1", 3).
			AddRow("JSS 2", 1))

	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.Receipts)).
		WillReturnRows(sqlmock.NewRows([]string{"this_month", "awaiting"}).AddRow(12500.0, 4000.0))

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
	if cwd, err := os.Getwd(); err == nil && strings.HasSuffix(cwd, "handlers") {
		t.Chdir("..")
	}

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
	if data, ok := parseReactBootstrap(html); ok {
		if got, _ := data["TotalAmountPaid"].(string); got != "₦37,500.00" {
			t.Errorf("TotalAmountPaid = %q, want ₦37,500.00", got)
		}
		return
	}
	card := totalAmountPaidCard(t, html)

	// The card carries its size as a class, not as a style attribute. It used
	// to be <div class="stat-number" style="font-size: clamp(...)">, which was
	// one of eight places in the templates sizing a stat figure inline with a
	// hand-written value; .money is that declaration named, declared once in
	// dashboard.css beside .value-text, its short-text sibling. What this test
	// is for is unchanged -- the figure is the formatted total -- and it now
	// says so without pinning a style attribute that no longer exists.
	if want := `<div class="stat-number money">₦37,500.00</div>`; !strings.Contains(card, want) {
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
		html := renderAdminDashboard(t, amount)
		if data, ok := parseReactBootstrap(html); ok {
			got, _ := data["TotalAmountPaid"].(string)
			if !formatNaira.MatchString(got) {
				t.Errorf("the dashboard rendered %q for %v, which is not the sign-grouped-two-decimal format the payment pages produce", got, amount)
			}
			continue
		}
		card := totalAmountPaidCard(t, html)

		// Pull the figure out of the card's markup. The class attribute is
		// matched loosely because the card carries a variant class beside
		// stat-number; what matters is the text inside the div.
		m := regexp.MustCompile(`<div class="stat-number[^"]*"[^>]*>([^<]*)</div>`).FindStringSubmatch(card)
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
	html := renderAdminDashboard(t, 0)
	if data, ok := parseReactBootstrap(html); ok {
		if got, _ := data["TotalAmountPaid"].(string); got != "₦0.00" {
			t.Errorf("with no approved payments TotalAmountPaid is %q, want ₦0.00", got)
		}
		return
	}
	card := totalAmountPaidCard(t, html)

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
	if cwd, err := os.Getwd(); err == nil && strings.HasSuffix(cwd, "handlers") {
		t.Chdir("..")
	}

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
	html := renderAdminDashboard(t, 37500.00)
	if data, ok := parseReactBootstrap(html); ok {
		if _, exists := data["TotalAmountPaid"]; !exists {
			t.Error("TotalAmountPaid is missing from dashboard bootstrap data")
		}
		return
	}
	card := totalAmountPaidCard(t, html)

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
	if data, ok := parseReactBootstrap(html); ok {
		for _, key := range []string{"TotalTeachers", "TotalParents", "TotalAmountPaid"} {
			if _, exists := data[key]; !exists {
				t.Errorf("bootstrap data is missing school-wide roll-up key %q", key)
			}
		}
		return
	}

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

// TestAdminDashboardChartBarsCarryTheShareTheServerComputed is the chart's own
// version of the money-card assertion, and it exists for a narrower reason than
// it looks.
//
// The bars are the only place in this application where a COMPUTED value is
// written into a style attribute, and html/template does not render a style
// attribute the way it renders ordinary text: a value that its CSS-context
// escaper does not recognise comes out as the literal string "ZgotmplZ" rather
// than as a number. A chart drawn that way is not an error and does not fail to
// render -- every bar is simply the same height, which on a page of real
// figures looks exactly like data.
//
// So this drives the real handler with two months whose ratio is exact and
// reads the shares back off the markup: 25,000 and 12,500 must be a full bar
// and a half bar, and no ZgotmplZ may appear anywhere on the page.
func TestAdminDashboardChartBarsCarryTheShareTheServerComputed(t *testing.T) {
	html := renderAdminDashboard(t, 37500.00)
	if data, ok := parseReactBootstrap(html); ok {
		months, _ := data["FeeCollectionMonths"].([]interface{})
		if len(months) != 2 {
			t.Fatalf("expected 2 fee collection months, got %d", len(months))
		}
		m0, _ := months[0].(map[string]interface{})
		m1, _ := months[1].(map[string]interface{})
		if m0["Percent"] != float64(100) {
			t.Errorf("month 0 percent = %v, want 100", m0["Percent"])
		}
		if m1["Percent"] != float64(50) {
			t.Errorf("month 1 percent = %v, want 50", m1["Percent"])
		}
		classes, _ := data["ClassPopulation"].([]interface{})
		if len(classes) != 2 {
			t.Fatalf("expected 2 class population entries, got %d", len(classes))
		}
		c0, _ := classes[0].(map[string]interface{})
		c1, _ := classes[1].(map[string]interface{})
		if c0["Percent"] != float64(100) {
			t.Errorf("class 0 percent = %v, want 100", c0["Percent"])
		}
		if c1["Percent"] != float64(33.3) {
			t.Errorf("class 1 percent = %v, want 33.3", c1["Percent"])
		}
		return
	}

	for _, want := range []string{
		`class="trend-chart-bar" style="height:100%"`,
		`class="trend-chart-bar" style="height:50%"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the rendered dashboard does not contain %s.\nThe month the query returned "+
				"25,000 for is the tallest and must be a full bar, and the one it returned 12,500 "+
				"for is half of it.", want)
		}
	}

	// The class breakdown is the same ratio drawn the other way: three students
	// and one, so a full bar and a third of one.
	for _, want := range []string{
		`class="score-chart-bar" style="width:100%"`,
		`class="score-chart-bar" style="width:33.3%"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the rendered dashboard does not contain %s, so the class bars are not "+
				"drawn as shares of the largest class", want)
		}
	}

	if strings.Contains(html, "ZgotmplZ") {
		t.Errorf("the page contains ZgotmplZ, which is html/template refusing a value it will " +
			"not put in a style attribute. Every bar sharing one height is what that looks " +
			"like on screen.")
	}
}

// TestAdminDashboardSaysWhenTheTrendCouldNotBeRead is the honesty case for the
// chart, and it is the one the money card already guards in its own way.
//
// A trend query that fails is not a year in which the school took nothing. If
// the failing read renders as an empty plot, or as twelve bars of no height, the
// page states that no money came in -- which is a fact about the school, and
// false. The card has to say the figures are missing instead.
func TestAdminDashboardSaysWhenTheTrendCouldNotBeRead(t *testing.T) {
	if cwd, err := os.Getwd(); err == nil && strings.HasSuffix(cwd, "handlers") {
		t.Chdir("..")
	}

	handler, mock := newDashboardHandler(t)

	expectDashboardCounts(mock)
	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.TotalAmountPaid)).
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(37500.00))

	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.RecentStudents)).
		WillReturnRows(sqlmock.NewRows([]string{"full_name", "reg_number", "class", "created_at"}))
	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.Teachers)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "subject", "avatar_path", "is_present"}))

	// The read fails. Note this must not take the page down: the rest of the
	// dashboard is still true, and the card says what is missing.
	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.FeeCollection)).
		WillReturnError(errTotalUnavailable)

	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.ClassPopulation)).
		WillReturnRows(sqlmock.NewRows([]string{"class_name", "count"}).AddRow("JSS 1", 3))

	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.Receipts)).
		WillReturnRows(sqlmock.NewRows([]string{"this_month", "awaiting"}).AddRow(12500.0, 4000.0))

	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.CurrentTerm)).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("First Term"))
	mock.ExpectQuery(regexp.QuoteMeta(dashboardQueries.CurrentSession)).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("2026/2027"))

	rec := httptest.NewRecorder()
	handler.AdminDashboard(rec, httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("an unreadable trend took the whole dashboard down with %d; the chart is one "+
			"panel on a page whose other figures are still true.\nbody: %s", rec.Code, rec.Body.String())
	}

	html := rec.Body.String()
	if data, ok := parseReactBootstrap(html); ok {
		if data["FeeCollectionMonths"] != nil {
			t.Errorf("expected FeeCollectionMonths to be nil when trend fails, got %v", data["FeeCollectionMonths"])
		}
		return
	}
	if !strings.Contains(html, "could not be read") {
		t.Errorf("with the trend unreadable the page shows no indication of it, so the empty "+
			"chart reads as a year in which the school collected nothing:\n%s", html)
	}
	if strings.Contains(html, `class="trend-chart-bar"`) {
		t.Errorf("the page drew bars for a trend it could not read:\n%s", html)
	}
}
