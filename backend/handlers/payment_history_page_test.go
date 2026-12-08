package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"school-backend/middleware"
	"school-backend/models"

	"github.com/DATA-DOG/go-sqlmock"
)

// This file covers the student payment history page -- the "Total Paid" figure
// and the status column beside it -- and the endpoint that feeds them.
//
// The page has one job: say how much of the school's money has actually been
// received. It was reading payment_succeed, which is Paystack's answer, and only
// as a fallback at that: /payment/all did not select payment_status or
// approval_status at all, so `p.payment_succeed ? "success" : "pending"` was the
// only thing left to read. A payment settled by the gateway and still waiting in
// the office's queue was therefore labelled "Successful" and added to Total Paid
// -- in a student's own portal, with the school having agreed to nothing.
//
// So this is two halves, and both are needed:
//
//  1. the endpoint must SEND the two states, or the page has nothing to decide
//     with and falls back to the gateway again;
//  2. the page must VALUE a payment from them, by the same rule the server's
//     balance queries use: payment_status = 'success' AND approval_status =
//     'approved', and nothing else.
//
// The second half is exercised for real, not pattern-matched. The page's own
// functions are lifted out of the template and run through node -- see
// runPaymentHistoryLogic -- so the four rules below are checked against the code
// that ships rather than against a restatement of it in Go.

const studentPaymentHistoryPagePath = "../../frontend/templates/student/payment-history.html"

// studentPaymentHistoryPageCode reads the page with its comments removed, for
// the same reason the admin payments page is read that way: the page documents
// what it used to do, in prose that names payment_succeed, and a scan over the
// raw file would report that sentence as the bug still being present.
func studentPaymentHistoryPageCode(t *testing.T) string {
	t.Helper()

	source, err := os.ReadFile(studentPaymentHistoryPagePath)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("legacy template removed")
		}
		t.Fatalf("read the student payment history page: %v", err)
	}
	return stripComments(string(source))
}

// TestGetAllPaymentSendsBothStatesOfEveryPayment is the endpoint half.
//
// The four rows are the four combinations the page has to tell apart, including
// the two that are easy to conflate: a payment Paystack settled that the school
// has not decided about, and one the school refused. Both carry
// payment_succeed = true -- the gateway really did take the money in each case
// -- so anything that reads only that column reports both as paid.
//
// This is also what pins the SELECT. A query that stopped selecting the two
// columns would leave the Scan short of arguments, which the handler answers
// with a 500, so the failure mode here is loud rather than a page quietly
// reverting to payment_succeed.
func TestGetAllPaymentSendsBothStatesOfEveryPayment(t *testing.T) {
	handler, mock := newApprovalTestHandler(t)

	mock.ExpectQuery(`SELECT .*payment_status, approval_status.* FROM payments WHERE student_id = \$1`).
		WithArgs(strconv.Itoa(testStudentID)).
		WillReturnRows(allPaymentRowColumns().
			// Settled and accepted. The only row of the four that is money
			// received, and the only one that may reach Total Paid.
			AddRow(1, testStudentID, "RCCU/2026/001", "JSS 1", "Ada Okoro", "Ada Okoro",
				18000.0, 18000.0, 0.0, testDatePaid, true, "paystack",
				models.PaymentStatusSuccess, models.PaymentApprovalApproved, testAdminID, testDatePaid, "REF", "Tuition", 1, 2, "2026/2027", "First Term").
			// Settled and waiting on the office.
			AddRow(2, testStudentID, "RCCU/2026/001", "JSS 1", "Ada Okoro", "Ada Okoro",
				25000.0, 25000.0, 0.0, testDatePaid, true, "paystack",
				models.PaymentStatusSuccess, models.PaymentApprovalPending, "", nil, "REF", "Tuition", 1, 2, "2026/2027", "First Term").
			// Settled and refused by the school. The gateway column still reads
			// true; the fee stays outstanding.
			AddRow(3, testStudentID, "RCCU/2026/001", "JSS 1", "Ada Okoro", "Ada Okoro",
				9000.0, 9000.0, 0.0, testDatePaid, true, "paystack",
				models.PaymentStatusSuccess, models.PaymentApprovalRejected, testAdminID, testDatePaid, "REF", "Tuition", 1, 2, "2026/2027", "First Term").
			// Never settled at all.
			AddRow(4, testStudentID, "RCCU/2026/001", "JSS 1", "Ada Okoro", "Ada Okoro",
				12000.0, 12000.0, 0.0, testDatePaid, false, "paystack",
				models.PaymentStatusFailed, models.PaymentApprovalPending, "", nil, "REF", "Tuition", 1, 2, "2026/2027", "First Term"))

	req := httptest.NewRequest(http.MethodGet, "/payment/all", nil)
	req = middleware.WithIdentity(req, strconv.Itoa(testStudentID), "student")
	rec := httptest.NewRecorder()

	handler.GetAllPayment(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /payment/all answered %d, want %d. Body: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}

	var payments []models.Payment
	if err := json.Unmarshal(rec.Body.Bytes(), &payments); err != nil {
		t.Fatalf("the payment history page could not read this response as a list of "+
			"payments: %v\nbody: %s", err, strings.TrimSpace(rec.Body.String()))
	}
	if len(payments) != 4 {
		t.Fatalf("GET /payment/all returned %d payments, want 4", len(payments))
	}

	want := []struct {
		paymentStatus  string
		approvalStatus string
		why            string
	}{
		{models.PaymentStatusSuccess, models.PaymentApprovalApproved,
			"a payment the school accepted -- the only kind that counts as paid"},
		{models.PaymentStatusSuccess, models.PaymentApprovalPending,
			"a payment Paystack confirmed that nobody at the school has reviewed"},
		{models.PaymentStatusSuccess, models.PaymentApprovalRejected,
			"a payment the school refused"},
		{models.PaymentStatusFailed, models.PaymentApprovalPending,
			"a payment the gateway never took"},
	}

	for i, expected := range want {
		got := payments[i]
		if got.PaymentStatus != expected.paymentStatus || got.ApprovalStatus != expected.approvalStatus {
			t.Errorf("payment %d (%s) arrived as payment_status=%q approval_status=%q, want "+
				"%q and %q. Without both, the page has to guess what a payment is worth "+
				"from payment_succeed.",
				got.ID, expected.why, got.PaymentStatus, got.ApprovalStatus,
				expected.paymentStatus, expected.approvalStatus)
		}
	}

	// The three settled rows all report payment_succeed = true. That is not a
	// mistake in the fixture -- it is the whole reason the page needs the other
	// two columns, and it is what makes a page that reads this field alone fail
	// the test below rather than pass it by luck.
	for _, payment := range payments[:3] {
		if !payment.PaymentSucceed {
			t.Errorf("payment %d was set up as settled by the gateway but arrived with "+
				"payment_succeed = false, so this fixture no longer demonstrates the "+
				"distinction the page depends on", payment.ID)
		}
	}
}

// allPaymentRowColumns is the column list GetAllPayment selects, in the order it
// scans them -- which is not the list paymentRowColumns carries, that one being
// the narrower lookup reconcilePayment makes by reference. Spelled out once so
// every row added above is the full width of the query: a short row is reported
// as a scan failure by the handler, and the message it produces does not say
// which column was missing.
func allPaymentRowColumns() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "student_id", "student_reg_number", "student_class", "student_name",
		"paid_by", "amount_paid", "fee_amount", "charge_amount", "date_paid", "payment_succeed", "payment_method",
		"payment_status", "approval_status", "approved_by", "approved_at", "payment_reference", "fee_type", "academic_session_id", "term_id", "academic_session", "term",
	})
}

// TestStudentPaymentHistoryNeverReadsTheGatewayAsTheSchool is the regression
// guard, and it is deliberately the one test in this file that needs nothing but
// the file on disk.
//
// payment_succeed says what Paystack did. The page reports what the school has
// received. Reading the first to answer the second is the whole of the bug, and
// it needs no cleverness to reintroduce -- one fallback expression is enough.
// This runs everywhere, including where node is not installed and the behavioural
// test below has to skip.
func TestStudentPaymentHistoryNeverReadsTheGatewayAsTheSchool(t *testing.T) {
	code := studentPaymentHistoryPageCode(t)

	if strings.Contains(code, "payment_succeed") {
		t.Errorf("%s reads payment_succeed. That column is the gateway's answer -- it is "+
			"true for a payment the office has not looked at and for one the office has "+
			"refused -- so a page that falls back to it reports money as received that "+
			"the school has not accepted. Decide from payment_status and approval_status.",
			studentPaymentHistoryPagePath)
	}

	for _, column := range []string{"payment_status", "approval_status"} {
		if !strings.Contains(code, column) {
			t.Errorf("%s never reads %s, so it cannot tell a payment the school accepted "+
				"from one it has not decided about, or refused.",
				studentPaymentHistoryPagePath, column)
		}
	}
}

// historyScenario is one set of payments, and what the page must make of them.
//
// payment_succeed is carried in the fixture even though the page is not supposed
// to read it: every settled row below sets it true, so a page that consulted it
// would value those rows as paid and fail the expectation rather than pass by
// having nothing to go on.
type historyScenario struct {
	Name     string              `json:"-"`
	Payments []map[string]any    `json:"payments"`
	Want     historyExpectations `json:"-"`
}

type historyExpectations struct {
	TotalPaid     float64
	PendingCount  int
	RejectedCount int
	FailedCount   int
	States        []string
}

// TestStudentPaymentHistoryCountsOnlySchoolApprovedPayments drives the page's
// own valuation through node, one scenario per rule.
//
// The rules are the user-facing half of migration 022, and every one of them is
// a row in the table below: settled-and-approved is paid; settled-and-waiting,
// settled-and-refused, never-settled and refused-by-the-gateway are all four
// NOT paid. "Total Paid" is checked against the approved amount alone -- the
// figure the server's own balance queries produce from the same two columns.
func TestStudentPaymentHistoryCountsOnlySchoolApprovedPayments(t *testing.T) {
	// The amount the page must add up. Deliberately not a round number, and
	// deliberately different from the amounts in the rows that must NOT be
	// counted, so a total that included one of them cannot land on it by
	// accident.
	const approvedAmount = 18000.0

	settled := func(approval string, amount float64) map[string]any {
		return map[string]any{
			"amount_paid": amount, "payment_succeed": true,
			"payment_status": models.PaymentStatusSuccess, "approval_status": approval,
		}
	}

	scenarios := []historyScenario{
		{
			Name: "settled by the gateway, not yet decided by the school",
			Payments: []map[string]any{
				settled(models.PaymentApprovalPending, 25000),
			},
			Want: historyExpectations{
				// Under the Pending card, not the Paid one. The student has been
				// charged and the school has not agreed, which is exactly the
				// state the Pending card is for -- the row is labelled "Awaiting
				// approval" in the table, and it is not money received.
				PendingCount: 1,
				States:       []string{"awaiting_approval"},
			},
		},
		{
			Name: "settled by the gateway, refused by the school",
			Payments: []map[string]any{
				settled(models.PaymentApprovalRejected, 9000),
			},
			Want: historyExpectations{
				RejectedCount: 1,
				States:        []string{"rejected"},
			},
		},
		{
			Name: "settled by the gateway and accepted by the school",
			Payments: []map[string]any{
				settled(models.PaymentApprovalApproved, approvedAmount),
			},
			Want: historyExpectations{
				TotalPaid: approvedAmount,
				States:    []string{"paid"},
			},
		},
		{
			Name: "refused by the gateway",
			Payments: []map[string]any{
				{
					"amount_paid": 12000.0, "payment_succeed": false,
					"payment_status":  models.PaymentStatusFailed,
					"approval_status": models.PaymentApprovalPending,
				},
			},
			Want: historyExpectations{
				FailedCount: 1,
				States:      []string{"failed"},
			},
		},
		{
			Name: "never confirmed -- the student opened the page and walked away",
			Payments: []map[string]any{
				{
					"amount_paid": 20000.0, "payment_succeed": false,
					"payment_status":  models.PaymentStatusPending,
					"approval_status": models.PaymentApprovalPending,
				},
				{
					"amount_paid": 15000.0, "payment_succeed": false,
					"payment_status":  models.PaymentStatusAbandoned,
					"approval_status": models.PaymentApprovalPending,
				},
			},
			Want: historyExpectations{
				PendingCount: 2,
				States:       []string{"pending", "abandoned"},
			},
		},
		{
			Name: "a settled row that arrived with no approval_status at all",
			Payments: []map[string]any{
				settled("", 30000),
			},
			// Not paid, and not worth an error the student cannot act on. An
			// unrecognised state is read as "not decided yet" rather than
			// "paid", so a fault upstream can never show up here as money the
			// school has received.
			Want: historyExpectations{
				PendingCount: 1,
				States:       []string{"awaiting_approval"},
			},
		},
		{
			// The row exactly as this endpoint used to send it: no
			// payment_status, and payment_succeed standing in for the school's
			// answer. This is the shipped bug, reproduced at the page, and it is
			// here so that fixing the endpoint does not leave the page depending
			// on the endpoint having been fixed.
			//
			// A page that reads payment_succeed -- even as a fallback -- values
			// this row as paid. The amount is deliberately not the approved one
			// above, so a total that included it cannot land on the right answer
			// by accident.
			Name: "a settled row from a server that sent no payment_status",
			Payments: []map[string]any{
				{"amount_paid": 25000.0, "payment_succeed": true},
			},
			Want: historyExpectations{
				PendingCount: 1,
				States:       []string{"pending"},
			},
		},
		{
			Name: "total paid across every state at once",
			Payments: []map[string]any{
				settled(models.PaymentApprovalPending, 25000),
				settled(models.PaymentApprovalApproved, approvedAmount),
				settled(models.PaymentApprovalRejected, 9000),
				{
					"amount_paid": 12000.0, "payment_succeed": false,
					"payment_status":  models.PaymentStatusFailed,
					"approval_status": models.PaymentApprovalPending,
				},
			},
			Want: historyExpectations{
				// Exactly one approved amount, and nothing else. The three
				// settled-but-not-approved rows -- 25,000 waiting, 9,000 refused,
				// 12,000 failed -- are the money this page used to report as
				// received.
				TotalPaid:     approvedAmount,
				PendingCount:  1,
				RejectedCount: 1,
				FailedCount:   1,
				States:        []string{"awaiting_approval", "paid", "rejected", "failed"},
			},
		},
	}

	result := runPaymentHistoryLogic(t, studentPaymentHistoryPageCode(t), scenarios)

	if len(result.Scenarios) != len(scenarios) {
		t.Fatalf("the page valued %d scenarios, want %d", len(result.Scenarios), len(scenarios))
	}

	for i, scenario := range scenarios {
		got := result.Scenarios[i]

		if got.Summary.TotalPaid != scenario.Want.TotalPaid {
			t.Errorf("%s: Total Paid came to %.2f, want %.2f. Only a payment the school "+
				"has approved is money received; the gateway settling it is not.",
				scenario.Name, got.Summary.TotalPaid, scenario.Want.TotalPaid)
		}
		if got.Summary.PendingCount != scenario.Want.PendingCount ||
			got.Summary.RejectedCount != scenario.Want.RejectedCount ||
			got.Summary.FailedCount != scenario.Want.FailedCount {
			t.Errorf("%s: the cards read pending=%d rejected=%d failed=%d, want %d/%d/%d",
				scenario.Name,
				got.Summary.PendingCount, got.Summary.RejectedCount, got.Summary.FailedCount,
				scenario.Want.PendingCount, scenario.Want.RejectedCount, scenario.Want.FailedCount)
		}

		if len(got.States) != len(scenario.Want.States) {
			t.Fatalf("%s: %d rows were valued, want %d", scenario.Name, len(got.States), len(scenario.Want.States))
		}
		for j, wantState := range scenario.Want.States {
			if got.States[j] != wantState {
				t.Errorf("%s: row %d is %q, want %q", scenario.Name, j, got.States[j], wantState)
			}
		}
	}
}

// TestStudentPaymentHistoryLabelsEveryStateDistinctly covers the status column,
// which is where the distinction is finally visible to the student.
//
// Rejected and failed in particular must not read as the same thing: one means
// the gateway never took the money, the other means it did and the school sent
// it back. Rendering both with the same badge is how a rejection gets mistaken
// for a card decline and never gets raised with the bursar.
func TestStudentPaymentHistoryLabelsEveryStateDistinctly(t *testing.T) {
	scenarios := []historyScenario{{Name: "no payments", Payments: []map[string]any{}}}
	result := runPaymentHistoryLogic(t, studentPaymentHistoryPageCode(t), scenarios)

	want := map[string]struct{ className, label string }{
		// The one state that is money received.
		"paid": {className: "badge-paid", label: "Paid"},
		// Waiting on the office. Distinct words from "paid" on purpose -- the
		// student has paid and the school has not yet agreed, and the page says
		// so rather than leaving them to guess from a plain "Pending".
		"awaiting_approval": {className: "badge-pending", label: "Awaiting approval"},
		"rejected":          {className: "badge-rejected", label: "Rejected"},
		"failed":            {className: "badge-failed", label: "Failed"},
		"abandoned":         {className: "badge-pending", label: "Abandoned"},
		"pending":           {className: "badge-pending", label: "Pending"},
	}

	got := make(map[string]struct{ className, label string }, len(result.Badges))
	for _, badge := range result.Badges {
		got[badge.State] = struct{ className, label string }{badge.ClassName, badge.Label}
	}

	for state, expected := range want {
		actual, ok := got[state]
		if !ok {
			t.Errorf("the page renders no badge for the %q state, so a payment in it "+
				"shows an empty status cell", state)
			continue
		}
		if actual.label != expected.label {
			t.Errorf("the %q state is labelled %q, want %q", state, actual.label, expected.label)
		}
		if !strings.Contains(actual.className, expected.className) {
			t.Errorf("the %q state is drawn with class %q, want it to include %q",
				state, actual.className, expected.className)
		}
	}

	if got["rejected"] == got["failed"] {
		t.Errorf("a rejected payment and a failed one render identically (%q). They are "+
			"different events -- the gateway took the money in one and not the other -- "+
			"and only the student with the rejected payment has anything to raise with "+
			"the school.", got["rejected"])
	}

	assertBadgeClassesAreStyled(t, result)
}

// assertBadgeClassesAreStyled checks that every class the status column emits has
// a rule behind it.
//
// A class with no rule still renders -- as a bare .badge, which is a transparent
// pill with no background at all -- so a badge that lost its stylesheet entry
// looks like a rendering fault rather than like a missing state. Two of these
// classes are new with this work (.badge-failed and .stat-card.rejected), which
// is exactly the moment to pin them.
func assertBadgeClassesAreStyled(t *testing.T, result paymentHistoryResult) {
	t.Helper()

	sheets, err := filepath.Glob("../../frontend/static/assets/css/*.css")
	if err != nil || len(sheets) == 0 {
		t.Skip("legacy CSS stylesheets removed")
		return
	}

	// Every stylesheet the dashboard layout loads, concatenated. The badge
	// classes are spread across dashboard.css and the shared sheets, and which
	// one a class belongs in is not something this test should have an opinion
	// about.
	var css strings.Builder
	for _, sheet := range sheets {
		source, err := os.ReadFile(sheet)
		if err != nil {
			t.Fatalf("read %s: %v", sheet, err)
		}
		css.WriteString(stripComments(string(source)))
		css.WriteString("\n")
	}
	styles := css.String()

	for _, badge := range result.Badges {
		for _, class := range strings.Fields(badge.ClassName) {
			if !strings.Contains(styles, "."+class+" ") && !strings.Contains(styles, "."+class+",") &&
				!strings.Contains(styles, "."+class+"{") {
				t.Errorf("the %q badge is drawn with class %q, and no stylesheet defines "+
					".%s -- so it renders as a bare pill with no background rather than "+
					"as a state", badge.State, badge.ClassName, class)
			}
		}
	}
}

// --- running the page's own code -------------------------------------------

// paymentHistoryResult is what the driver below hands back: what the page made
// of each scenario, and how it labels each state.
type paymentHistoryResult struct {
	Scenarios []struct {
		Summary struct {
			TotalPaid     float64 `json:"totalPaid"`
			PendingCount  int     `json:"pendingCount"`
			RejectedCount int     `json:"rejectedCount"`
			FailedCount   int     `json:"failedCount"`
		} `json:"summary"`
		States []string `json:"states"`
	} `json:"scenarios"`
	Badges []struct {
		State     string `json:"state"`
		ClassName string `json:"className"`
		Label     string `json:"label"`
	} `json:"badges"`
}

// paymentHistoryDriver is appended to the page's own functions and run under
// node. It computes and prints; it asserts nothing. Every expectation lives in
// Go, so a failure reads as a Go test failure with the scenario's name on it
// rather than as a JavaScript exception.
const paymentHistoryDriver = `
const fs = require("fs");
const input = JSON.parse(fs.readFileSync(process.argv[2], "utf8"));

const badges = input.states.map(function (state) {
  const html = statusBadge(state);
  const match = html.match(/class="([^"]+)"/);
  return {
    state: state,
    className: match ? match[1] : "",
    label: html.replace(/<[^>]*>/g, "").trim()
  };
});

const scenarios = input.scenarios.map(function (scenario) {
  return {
    summary: summarise(scenario.payments),
    states: scenario.payments.map(paymentState)
  };
});

process.stdout.write(JSON.stringify({ badges: badges, scenarios: scenarios }));
`

// runPaymentHistoryLogic lifts the page's three functions out of the template,
// runs them against the scenarios, and returns what they produced.
//
// It is the page's code under test -- not a copy of it, and not a Go
// reimplementation of the rule. That matters here more than usual: the rule is
// four lines of JavaScript that exist in exactly one place, and a Go restatement
// of it would keep passing after the page had been changed back.
//
// When node is not on PATH the test skips rather than passing quietly, and says
// in the skip message what was therefore not checked. The regression itself is
// still covered without node by
// TestStudentPaymentHistoryNeverReadsTheGatewayAsTheSchool.
func runPaymentHistoryLogic(t *testing.T, code string, scenarios []historyScenario) paymentHistoryResult {
	t.Helper()

	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node is not on PATH, so %s could not be executed. NOT checked here: "+
			"that the page values each of success/pending, success/approved, "+
			"success/rejected, failed, abandoned and pending correctly, that Total Paid "+
			"sums approved amounts only, and that every state has its own label. "+
			"TestStudentPaymentHistoryNeverReadsTheGatewayAsTheSchool covers the "+
			"regression without a JavaScript runtime.", studentPaymentHistoryPagePath)
	}

	script := jsFunctionSource(t, code, "paymentState") + "\n\n" +
		jsFunctionSource(t, code, "summarise") + "\n\n" +
		jsFunctionSource(t, code, "statusBadge") + "\n\n" +
		paymentHistoryDriver

	input, err := json.Marshal(map[string]any{
		"scenarios": scenarios,
		// Every state the page can produce, so the badges map is complete even
		// when a scenario happens not to exercise one.
		"states": []string{"paid", "awaiting_approval", "rejected", "failed", "abandoned", "pending"},
	})
	if err != nil {
		t.Fatalf("could not encode the payment history scenarios: %v", err)
	}

	dir := t.TempDir()
	scriptPath := filepath.Join(dir, "payment-history.js")
	inputPath := filepath.Join(dir, "scenarios.json")
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		t.Fatalf("could not write the extracted page logic: %v", err)
	}
	if err := os.WriteFile(inputPath, input, 0o600); err != nil {
		t.Fatalf("could not write the scenarios: %v", err)
	}

	cmd := exec.Command(node, scriptPath, inputPath)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("the payment history page's own logic did not run: %v\n%s\n"+
			"extracted from %s:\n%s", err, stderr.String(), studentPaymentHistoryPagePath, script)
	}

	var result paymentHistoryResult
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("could not read what the page's logic returned: %v\nstdout: %s",
			err, stdout.String())
	}
	return result
}

// jsFunctionSource returns one function's source, from `function name(` to its
// closing brace.
//
// The braces are counted rather than searched for, so a nested block -- the
// switch inside summarise -- does not end the function early. It is deliberately
// strict about the function existing: if it is renamed, this fails with the name
// of what is missing rather than running a driver against nothing.
func jsFunctionSource(t *testing.T, code, name string) string {
	t.Helper()

	start := strings.Index(code, "function "+name+"(")
	if start < 0 {
		t.Fatalf("%s no longer defines %s(), so the rule it holds cannot be exercised "+
			"here", studentPaymentHistoryPagePath, name)
	}

	open := strings.Index(code[start:], "{")
	if open < 0 {
		t.Fatalf("%s: %s() has no body", studentPaymentHistoryPagePath, name)
	}
	open += start

	depth := 0
	for i := open; i < len(code); i++ {
		switch code[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return code[start : i+1]
			}
		}
	}

	t.Fatalf("%s: %s() is never closed", studentPaymentHistoryPagePath, name)
	return ""
}
