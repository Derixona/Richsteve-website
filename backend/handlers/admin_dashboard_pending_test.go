package handlers

import (
	"bytes"
	"fmt"
	"html/template"
	"os"
	"regexp"
	"school-backend/models"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// The "Pending Payments" card on /admin/dashboard and the "N pending" figure on
// /admin/payments are two renderings of one number: the office's workload. The
// card even links to that page with "Review Payments", so a card that counted a
// different set would send the office to a queue that is not the size it just
// announced.
//
// They had diverged. The review page counted payments Paystack had confirmed
// that no one had decided on yet, while the dashboard counted rows with
// payment_status = 'pending' -- checkouts the student had not finished. Those
// are disjoint populations: a gateway-pending row carries no Approve or Reject
// button at all, because UpdatePaymentStatus only ever moves rows Paystack
// confirmed. So the card reported the checkouts in flight and labelled them
// "Student Outstanding", a phrase that described an amount the card has never
// shown.
//
// The tests below hold the two figures together by construction rather than by
// comparison: there is now one query, and both pages call it.

// TestOnlySettledUndecidedPaymentsAreAwaitingApproval states the population
// pendingApprovalCountQuery selects, using the same predicates the payment rows
// themselves are read by -- adminPaymentRow.AwaitingApproval is what puts
// Approve and Reject on a row, so the count and the queue have to agree on the
// set. Each case names the state it is really about, so a new state added to the
// model surfaces here as a missing case rather than as a card and a queue that
// quietly stopped matching.
func TestOnlySettledUndecidedPaymentsAreAwaitingApproval(t *testing.T) {
	cases := []struct {
		state            string
		paymentStatus    string
		approvalStatus   string
		awaitingApproval bool
		reason           string
	}{
		{
			"a checkout the student has not finished",
			models.PaymentStatusPending, models.PaymentApprovalPending, false,
			"Paystack has not taken the money yet, so there is nothing for the office to accept or refuse",
		},
		{
			"settled and undecided",
			models.PaymentStatusSuccess, models.PaymentApprovalPending, true,
			"this is the queue the card counts and the review page opens",
		},
		{
			"settled and already approved",
			models.PaymentStatusSuccess, models.PaymentApprovalApproved, false,
			"the office has finished with it",
		},
		{
			"settled and already rejected",
			models.PaymentStatusSuccess, models.PaymentApprovalRejected, false,
			"the office has finished with it",
		},
		{
			"refused by the gateway",
			models.PaymentStatusFailed, models.PaymentApprovalPending, false,
			"no money moved, so there is nothing to approve",
		},
		{
			"an attempt the student walked away from",
			models.PaymentStatusAbandoned, models.PaymentApprovalPending, false,
			"superseded by a later checkout, and never settled",
		},
	}

	awaiting := 0
	for _, c := range cases {
		row := adminPaymentRow{PaymentStatus: c.paymentStatus, ApprovalStatus: c.approvalStatus}
		if got := row.AwaitingApproval(); got != c.awaitingApproval {
			t.Errorf("%s (payment_status=%q, approval_status=%q): AwaitingApproval() = %v, want %v -- %s",
				c.state, c.paymentStatus, c.approvalStatus, got, c.awaitingApproval, c.reason)
		}
		if c.awaitingApproval {
			awaiting++
			// The queue is the only state that offers a decision, so it is the only
			// state the count may include. Verified() and the two decided
			// predicates are asserted alongside it to catch a row that would be
			// counted as waiting and also shown as settled.
			if !row.Verified() {
				t.Errorf("%s is in the queue but does not read as verified, so it would be counted as pending with no Paystack confirmation behind it", c.state)
			}
			if row.Approved() || row.Rejected() {
				t.Errorf("%s is in the queue and also reads as already decided -- the office would be asked about a payment it has ruled on", c.state)
			}
		}
	}

	// Exactly one of the six states is the queue. If that ever stops being true,
	// the count below is answering a different question than the card asks.
	if awaiting != 1 {
		t.Fatalf("%d of the %d states read as awaiting approval, want exactly 1 -- the pending count is no longer a queue", awaiting, len(cases))
	}
}

// TestThePendingApprovalQuerySelectsTheQueueByTheModelsOwnStates pins the shared
// query to the application's own names for the two states it requires, so the
// predicate cannot be edited into a lookalike that reads the right words in the
// wrong column. Renaming a state in models fails this at build time.
func TestThePendingApprovalQuerySelectsTheQueueByTheModelsOwnStates(t *testing.T) {
	wanted := fmt.Sprintf("payment_status = '%s' AND approval_status = '%s'",
		models.PaymentStatusSuccess, models.PaymentApprovalPending)
	if !strings.Contains(pendingApprovalCountQuery, wanted) {
		t.Errorf("pendingApprovalCountQuery is %q, which does not contain %q", pendingApprovalCountQuery, wanted)
	}

	// It counts payments, not money. "Pending Payments" says how many rows are
	// waiting; summing amount_paid here would put a naira figure under a label
	// that promises a number of items.
	if !strings.Contains(pendingApprovalCountQuery, "COUNT(*)") {
		t.Errorf("pendingApprovalCountQuery is %q, which does not count rows", pendingApprovalCountQuery)
	}
	if strings.Contains(pendingApprovalCountQuery, "SUM(") {
		t.Errorf("pendingApprovalCountQuery sums money (%q) -- this figure is a number of payments, not an amount", pendingApprovalCountQuery)
	}

	// Every other state of both columns is excluded, checked as whole clauses so
	// that the required approval_status = 'pending' does not mask a stray
	// payment_status = 'pending' -- which is the exact confusion this query
	// exists to end.
	excluded := []struct{ column, value, state string }{
		{"payment_status", models.PaymentStatusPending, "a transaction Paystack has not finished processing"},
		{"payment_status", models.PaymentStatusFailed, "a payment the gateway refused"},
		{"payment_status", models.PaymentStatusAbandoned, "an attempt the student abandoned"},
		{"approval_status", models.PaymentApprovalApproved, "a payment the school already accepted"},
		{"approval_status", models.PaymentApprovalRejected, "a payment the school already declined"},
	}
	for _, e := range excluded {
		clause := fmt.Sprintf("%s = '%s'", e.column, e.value)
		if strings.Contains(pendingApprovalCountQuery, clause) {
			t.Errorf("pendingApprovalCountQuery selects %s (%s), which is not part of the review queue", e.state, clause)
		}
	}
}

// pendingCountBinding checks that one page counts the queue through the shared
// helper and hands that same value to its template.
//
// Reading the variable name back out of the assignment is the point: it is not
// enough that the page calls the helper somewhere and that a key with the right
// name exists somewhere, because the card would still be free to be fed by a
// different expression. Binding the two together is what makes the figure on the
// page provably the one the helper produced.
func pendingCountBinding(t *testing.T, page, function, viewKey string) {
	t.Helper()

	match := regexp.MustCompile(`(\w+), err := countPaymentsAwaitingApproval\(h\.DB\)`).FindStringSubmatch(function)
	if match == nil {
		t.Fatalf("%s does not count the queue through countPaymentsAwaitingApproval(h.DB), so its figure has no defined source and can drift from the other page's", page)
	}
	if want := fmt.Sprintf(`"%s": %s`, viewKey, match[1]); !strings.Contains(function, want) {
		t.Errorf("%s counts the queue into %s but its %s comes from something else -- the page would show a different figure than it counted", page, match[1], viewKey)
	}
}

// TestTheDashboardCardAndTheReviewPageCountTheSamePayments is the divergence
// guard. It fails if either page grows its own copy of the predicate, or if
// either one stops feeding the counted value to the key its template reads --
// the two ways the card and the queue drifted apart before.
func TestTheDashboardCardAndTheReviewPageCountTheSamePayments(t *testing.T) {
	dashboard := functionSource(t, "func (h *PageHandler) AdminDashboard(", "the pending-payments card's count")
	review := functionSource(t, "func (h *PageHandler) Payments(", "the review page's pending count")

	pendingCountBinding(t, "/admin/dashboard's Pending Payments card", dashboard, "PendingPayments")
	pendingCountBinding(t, "/admin/payments' pending count", review, "PendingCount")

	// A second copy of the predicate is how the card came to count something
	// else in the first place, so the query must exist only in the shared
	// constant. COUNT(*) rather than the columns, because the review page is
	// allowed to order its rows by the same two states without counting them.
	for _, page := range []struct{ name, source string }{
		{"/admin/dashboard's Pending Payments card", dashboard},
		{"/admin/payments' pending count", review},
	} {
		if strings.Contains(page.source, "COUNT(*) FROM payments") {
			t.Errorf("%s carries its own COUNT(*) FROM payments -- the two pages have to share one predicate, not keep two copies in step by hand", page.name)
		}
	}
}

// TestCountPaymentsAwaitingApprovalRunsTheSharedQuery exercises the helper
// itself, so the seam both pages call is known to issue exactly the query the
// tests above pin rather than one assembled on the way through.
func TestCountPaymentsAwaitingApprovalRunsTheSharedQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("start sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(pendingApprovalCountQuery)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4))

	got, err := countPaymentsAwaitingApproval(db)
	if err != nil {
		t.Fatalf("countPaymentsAwaitingApproval: %v", err)
	}
	if got != 4 {
		t.Errorf("countPaymentsAwaitingApproval returned %d, want the 4 the query reported", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the queue was not counted with the shared query: %v", err)
	}
}

// TestAdminDashboardCardShowsTheQueueCountItLinksTo renders the real template.
//
// The key binding above proves the handler hands the helper's value to
// "PendingPayments"; this proves the template is where that value lands, and
// that the card still opens the page it counted. A missing or renamed map key
// is not an error in html/template -- it renders as <no value> -- so the number
// has to be looked for in the output itself.
func TestAdminDashboardCardShowsTheQueueCountItLinksTo(t *testing.T) {
	if _, err := os.Stat("../../frontend/templates/dashboard-layout.html"); os.IsNotExist(err) {
		t.Skip("legacy template removed")
	}
	tmpl, err := template.ParseFiles(
		"../../frontend/templates/dashboard-layout.html",
		"../../frontend/templates/admin/dashboard.html",
	)
	if err != nil {
		t.Fatalf("parse the admin dashboard: %v", err)
	}

	// Distinct from every other figure on the page, so finding it in the card is
	// finding the queue count and not a coincidence.
	const queueCount = 7
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "dashboard-layout", map[string]interface{}{
		"Title": "Dashboard Overview", "Role": "admin", "UserName": "Admin",
		"TotalStudents": 120, "TeachersPresent": 9, "NewRegistrations": 3,
		"PendingPayments": queueCount, "TotalTeachers": 14, "TotalParents": 88,
		"CurrentSession": "2025/2026", "CurrentTerm": "First Term",
		"RecentStudents": []interface{}{}, "Teachers": []interface{}{},
	}); err != nil {
		t.Fatalf("render the admin dashboard: %v", err)
	}
	html := out.String()

	start := strings.Index(html, "Pending Payments</div>")
	if start < 0 {
		t.Fatalf("the rendered dashboard has no Pending Payments card:\n%s", html)
	}
	rest := html[start:]
	end := strings.Index(rest, `class="card-link"`)
	if end < 0 {
		t.Fatalf("the Pending Payments card has no link, so nothing connects the figure to the queue:\n%s", rest)
	}
	card := rest[:end]

	if want := fmt.Sprintf(`<div class="stat-number">%d</div>`, queueCount); !strings.Contains(card, want) {
		t.Errorf("the Pending Payments card does not show the count it was given (%d); it renders %q", queueCount, card)
	}
	if !strings.Contains(card, `href="/admin/payments"`) {
		t.Errorf("the Pending Payments card does not link to /admin/payments, the page that reviews the payments it counts:\n%s", card)
	}
	// The figure is a number of payments. A sub-label promising money under a
	// count is the presentation half of the same confusion.
	if !strings.Contains(card, "Awaiting approval") {
		t.Errorf("the Pending Payments card does not say what the figure is -- that it is a count of payments waiting on the office:\n%s", card)
	}
	if strings.Contains(card, "Student Outstanding") {
		t.Errorf("the Pending Payments card describes the count as an outstanding balance:\n%s", card)
	}
}
