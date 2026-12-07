package handlers

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"school-backend/middleware"
	"school-backend/models"

	"github.com/DATA-DOG/go-sqlmock"
)

// The "Pay Now" button.
//
// The defect was a DOUBLE INITIALIZATION, and it is worth stating precisely
// because the symptom pointed somewhere else entirely. The handler below
// initialized the transaction server-side and inserted a pending payment row
// under a reference of its own making. The payment page then loaded Paystack's
// inline checkout script and called PaystackPop.setup with THAT SAME reference,
// which made the browser try to open a SECOND transaction under a reference
// Paystack had already seen. Paystack rejects that with "Duplicate Transaction
// Reference", which is what the student saw -- or, when the script failed to load
// at all, saw as nothing happening. Both keys were configured correctly the whole
// time, and neither the API host nor the API key was ever at fault.
//
// The fix is that the browser no longer initializes anything: the server's
// authorization_url is the checkout, and the page navigates to it. These tests
// cover the server half -- that the initialization happens once, that what comes
// back is the hosted checkout URL, and that the secret key never appears in the
// response. The client half is covered in frontend_conventions_test.go.

// testPaystackSecret is the value every leak assertion below searches for. It is
// not a real key and has never been valid.
const testPaystackSecret = "sk_test_not_a_real_key_do_not_leak_me"

// newInitializePaymentHandler wires a payment handler to a mocked database, a
// stubbed Paystack, and a secret key that is present in the environment.
//
// The secret is set deliberately: an endpoint can only be shown not to leak a
// value that is actually there to be leaked.
func newInitializePaymentHandler(t *testing.T, paystack paystackClient) (*PaymentHandler, sqlmock.Sqlmock) {
	t.Helper()

	t.Setenv("PAYSTACK_SECRET_KEY", testPaystackSecret)
	t.Setenv("PAYSTACK_PUBLIC_KEY", "pk_test_not_a_real_key")
	t.Setenv("APP_BASE_URL", "https://richsteve.example")

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("could not create the mock database: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		db.Close()
	})

	return &PaymentHandler{DB: db, PaystackService: paystack}, mock
}

// expectInitializeLookups queues the reads InitializePayment makes before it
// reaches Paystack: the student, the active session and term, the fee for the
// student's class, what they have already paid, and what is already sitting
// with the office awaiting approval.
//
// alreadyPaid is what counts toward the fee -- payments that are both
// payment_status = 'success' and approval_status = 'approved'. pendingApproval
// is money Paystack has confirmed that the school has not decided about; it is
// a separate figure on purpose, and a non-zero one makes Pay Now refuse.
func expectInitializeLookups(mock sqlmock.Sqlmock, studentID string, amountDue, alreadyPaid float64) {
	expectInitializeLookupsWithPending(mock, studentID, amountDue, alreadyPaid, 0)
}

func expectInitializeLookupsWithPending(mock sqlmock.Sqlmock, studentID string, amountDue, alreadyPaid, pendingApproval float64) {
	mock.ExpectQuery(`FROM students WHERE id = \$1 AND status = 'active'`).
		WithArgs(studentID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "email", "class", "reg_number"}).
			AddRow(11, "Ada Okoro", "ada@example.com", "JSS 1", "RC-011"))
	mock.ExpectQuery(`FROM academic_sessions WHERE status = 'active'`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(1, "2025/2026"))
	mock.ExpectQuery(`FROM terms WHERE session_id = \$1 AND status = 'active'`).
		WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(2, "First Term"))
	mock.ExpectQuery(`FROM fee_structures fs`).
		WithArgs("JSS 1", 1, 2, "tuition").
		WillReturnRows(sqlmock.NewRows([]string{"amount"}).AddRow(amountDue))
	// What counts toward the fee. Note the approval_status condition: this is
	// the query that decides the amount a student is asked for, so it is also
	// the query that would let an unapproved payment reduce what they owe.
	mock.ExpectQuery(`SELECT COALESCE\(SUM\(fee_amount\), 0\) FROM payments .*approval_status = 'approved'`).
		WithArgs(11, 1, 2, "tuition").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(alreadyPaid))
	// What is already with the office, awaiting a decision. Queued second
	// because that is the order the handler asks in; a non-zero answer here is
	// what makes the handler refuse to start a second transaction.
	mock.ExpectQuery(`SELECT COALESCE\(SUM\(fee_amount\), 0\) FROM payments .*approval_status = 'pending'`).
		WithArgs(11, 1, 2, "tuition").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(pendingApproval))
}

// expectPendingAttemptRetired queues the UPDATE that retires any earlier pending
// attempt for this fee.
//
// It is expected on EVERY initialize, not only on a retry: the handler no longer
// asks whether one exists first -- it cannot, because the answer must not change
// what it does. Every attempt retires whatever came before it and then mints a
// reference of its own.
func expectPendingAttemptRetired(mock sqlmock.Sqlmock, studentID int) {
	mock.ExpectExec(`UPDATE payments SET payment_status = 'abandoned'`).
		WithArgs(studentID, 1, 2, "tuition").
		WillReturnResult(sqlmock.NewResult(0, 0))
}

// expectPendingAttemptInserted queues the INSERT of the new pending row, and
// returns a pointer to the reference argument so a test can read back what the
// handler actually minted.
//
// The reference is captured rather than matched because it is generated, not
// chosen: what matters is that it is new every time, which is a property of the
// sequence of attempts rather than of any single one.
func expectPendingAttemptInserted(mock sqlmock.Sqlmock, studentID int, amount, feeAmount, chargeAmount float64) *string {
	captured := new(string)
	mock.ExpectExec(`INSERT INTO payments`).
		WithArgs(studentID, "RC-011", "JSS 1", "Ada Okoro", "Ada Okoro", amount,
			captureString{into: captured}, "tuition", 1, 2, feeAmount, chargeAmount).
		WillReturnResult(sqlmock.NewResult(1, 1))
	return captured
}

// captureString is a sqlmock.Argument that records the string it was matched
// against, so a generated value (a payment reference) can be asserted about.
type captureString struct{ into *string }

func (c captureString) Match(v driver.Value) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	*c.into = s
	return true
}

// payNowRequest is the POST the payment page's button makes.
func payNowRequest(t *testing.T, studentID string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/payment/initialize",
		strings.NewReader(`{"fee_type":"tuition"}`))
	req.Header.Set("Content-Type", "application/json")
	// The student id arrives as text from the verified token.
	return middleware.WithIdentity(req, studentID, "student")
}

// TestPayNowInitializesOnTheServerAndReturnsTheHostedCheckout is the regression
// for the server half of the defect: the student's click must produce exactly
// ONE Paystack transaction, initialized by this server, and the browser must be
// handed the hosted checkout URL Paystack returned for it.
func TestPayNowInitializesOnTheServerAndReturnsTheHostedCheckout(t *testing.T) {
	const hostedCheckout = "https://checkout.paystack.com/8x1yzq4m0p"

	paystack := &stubPaystack{authorizationURL: hostedCheckout}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	reference := expectPendingAttemptInserted(mock, 11, 25000, 25000, 0)

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusOK {
		t.Fatalf("Pay Now was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}

	var response struct {
		AuthorizationURL string  `json:"authorization_url"`
		Reference        string  `json:"reference"`
		Amount           float64 `json:"amount"`
		PublicKey        string  `json:"public_key"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("the initialize response is not valid JSON: %v (%s)", err, rec.Body.String())
	}

	// The reference the pending payment row was written under is the reference
	// Paystack was asked to initialize, which is what ties the row to the
	// transaction that will be verified against it.
	if paystack.initCalls != 1 {
		t.Fatalf("Paystack was asked to initialize %d transactions, want exactly 1 -- "+
			"a second initialization against the same reference is what Paystack "+
			"rejects as a duplicate", paystack.initCalls)
	}
	if paystack.initEmail != "ada@example.com" {
		t.Errorf("initialized for %q, want the student's own email", paystack.initEmail)
	}
	// 25,000 naira, in kobo, and the same figure the row recorded.
	if paystack.initAmountKobo != 2500000 {
		t.Errorf("initialized for %d kobo, want 2500000 (25,000 naira)", paystack.initAmountKobo)
	}
	if !strings.HasSuffix(paystack.initCallbackURL, "/student/payment") {
		t.Errorf("callback URL %q does not return the student to the payment page",
			paystack.initCallbackURL)
	}

	if response.AuthorizationURL != hostedCheckout {
		t.Errorf("authorization_url = %q, want the hosted checkout %q -- the page has "+
			"nothing else to navigate to", response.AuthorizationURL, hostedCheckout)
	}
	if response.Reference == "" || response.Reference != paystack.initReference {
		t.Errorf("the response reference %q is not the one Paystack was initialized with (%q)",
			response.Reference, paystack.initReference)
	}
	if response.Amount != 25000 {
		t.Errorf("amount = %v, want the 25000 outstanding", response.Amount)
	}

	// The reference the pending row was written under is the one Paystack was
	// asked to initialize. If those two ever drifted apart the row could not be
	// matched to the transaction that pays it, and the student's money would
	// arrive against a reference nothing in this database knows about.
	if *reference == "" || *reference != paystack.initReference {
		t.Errorf("the pending row was written under reference %q but Paystack was asked "+
			"to initialize %q", *reference, paystack.initReference)
	}
	if response.Reference != *reference {
		t.Errorf("the response told the browser the reference is %q, but the row was "+
			"written under %q", response.Reference, *reference)
	}
}

// TestPayNowInitializesOnlyWhatIsStillOwed pins the amount the student is asked
// for. A part payment must not re-charge the whole term's fee.
func TestPayNowInitializesOnlyWhatIsStillOwed(t *testing.T) {
	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/part"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 25000, 10000)
	expectPendingAttemptRetired(mock, 11)
	expectPendingAttemptInserted(mock, 11, 15000, 15000, 0)

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code != http.StatusOK {
		t.Fatalf("Pay Now after a part payment was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}
	if paystack.initAmountKobo != 1500000 {
		t.Errorf("a student who has paid 10,000 of a 25,000 fee was asked for %d kobo, want "+
			"1500000 -- the outstanding balance", paystack.initAmountKobo)
	}
}

// TestInitializePaymentNeverReturnsTheSecretKey is the disclosure rule, asserted
// against the real response body with the secret actually present in the
// environment. The public key is allowed on the frontend; the secret is not, and
// must not reach HTML, JavaScript, localStorage or an API response.
func TestInitializePaymentNeverReturnsTheSecretKey(t *testing.T) {
	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/secret-check"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingAttemptInserted(mock, 11, 25000, 25000, 0)

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	body := rec.Body.String()
	if strings.Contains(body, testPaystackSecret) {
		t.Errorf("the initialize response carries the Paystack SECRET key:\n%s", body)
	}
	// A prefix check as well as the exact value, because a key that is rotated
	// (or one read from a different variable) must not slip through.
	if strings.Contains(body, "sk_test_") || strings.Contains(body, "sk_live_") {
		t.Errorf("the initialize response carries what looks like a Paystack secret key:\n%s", body)
	}
	// The public key IS allowed here -- it is designed to be published -- so this
	// asserts the response is not simply empty of all keys.
	if !strings.Contains(body, "pk_test_") {
		t.Errorf("the initialize response carries no public key, so the leak assertion "+
			"above proves nothing:\n%s", body)
	}
}

// TestPayNowReportsAFailedInitializationAsAFailure guards the other direction:
// when Paystack refuses, the student must not be sent to a checkout that does not
// exist, and the failure must not be reported as a success.
func TestPayNowReportsAFailedInitializationAsAFailure(t *testing.T) {
	paystack := &stubPaystack{initErr: errPaystackRefused}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingAttemptInserted(mock, 11, 25000, 25000, 0)

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))

	if rec.Code == http.StatusOK {
		t.Fatalf("a refused initialization was reported as success: %s", rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "authorization_url") {
		t.Errorf("a failed initialization still returned a checkout URL to follow:\n%s", body)
	}
	if strings.Contains(body, testPaystackSecret) || strings.Contains(body, "sk_test_") {
		t.Errorf("the failure response carries the secret key:\n%s", body)
	}
	// Paystack's own error text is not reflected back to the student.
	if strings.Contains(body, errPaystackRefused.Error()) {
		t.Errorf("the failure response repeats Paystack's internal error:\n%s", body)
	}
}

// errPaystackRefused stands in for whatever Paystack says when it declines. It
// carries Paystack's real wording for the duplicate-reference failure, so the
// assertion that the message is not reflected back to the student is asking about
// the text that actually arrived in production.
var errPaystackRefused = errors.New("Paystack initialize failed: Duplicate Transaction Reference")

// TestEveryPayNowAttemptGetsItsOwnUniqueReference is the regression for the
// server half of the duplicate-reference defect.
//
// The bug. A second attempt for the same fee reused the reference of the first
// and handed it to Paystack again, because the handler looked for a pending
// attempt from the last thirty minutes and adopted its reference rather than
// minting one. Paystack refuses a reference it has already been given -- its
// documented answer is "Duplicate charge request for reference", and its
// documented remedy is to create the transaction with a new reference. So the
// initialize call failed, this handler answered 502, and the page showed the
// failure instead of opening the checkout. Pay Now did nothing, and it kept
// doing nothing after the browser-side duplicate was removed, because this half
// was still here.
//
// The property is about the SEQUENCE, not about either request, so the test has
// to drive two attempts and compare them. That is the only shape that can
// observe "the same reference was used twice".
func TestEveryPayNowAttemptGetsItsOwnUniqueReference(t *testing.T) {
	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/attempt"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	// Attempt one.
	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	first := expectPendingAttemptInserted(mock, 11, 25000, 25000, 0)

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))
	if rec.Code != http.StatusOK {
		t.Fatalf("the first Pay Now was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}

	// Attempt two: the same student, the same fee, the same outstanding balance.
	// Nothing has changed except that an attempt has already been made, which is
	// precisely the situation the old reuse branch reacted to.
	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	second := expectPendingAttemptInserted(mock, 11, 25000, 25000, 0)

	rec = httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))
	if rec.Code != http.StatusOK {
		t.Fatalf("the second Pay Now was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}

	if *first == "" || *second == "" {
		t.Fatalf("a payment reference was empty (first %q, second %q)", *first, *second)
	}
	if *first == *second {
		t.Errorf("both Pay Now attempts were written under the reference %q. Paystack "+
			"refuses a reference it has already been given, so the second attempt "+
			"could not start a payment at all.", *first)
	}

	// The same fact stated against what Paystack actually saw, rather than
	// against the rows: every reference this server sent must have been new.
	seen := make(map[string]int, len(paystack.initReferences))
	for _, ref := range paystack.initReferences {
		seen[ref]++
	}
	for ref, count := range seen {
		if count > 1 {
			t.Errorf("Paystack was asked to initialize the reference %q %d times",
				ref, count)
		}
	}
	if len(seen) != 2 {
		t.Errorf("Paystack saw %d distinct references across two attempts, want 2 -- "+
			"one per attempt", len(seen))
	}
}

// TestASecondPayNowRetiresTheAttemptItSupersedes pins what replaced the reuse
// branch.
//
// Retiring rather than reusing is the whole point: the previous attempt must
// stop being 'pending' (so it is not mistaken for the live one, and the admin
// pending-payment count stays honest) without becoming terminal (so that if the
// student did in fact pay it, Paystack's webhook can still settle it).
//
// 'failed' would satisfy the first half and break the second, which is why this
// asserts the exact status.
func TestASecondPayNowRetiresTheAttemptItSupersedes(t *testing.T) {
	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/supersede"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 25000, 0)
	mock.ExpectExec(`UPDATE payments SET payment_status = 'abandoned'`).
		WithArgs(11, 1, 2, "tuition").
		WillReturnResult(sqlmock.NewResult(0, 1))
	expectPendingAttemptInserted(mock, 11, 25000, 25000, 0)

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))
	if rec.Code != http.StatusOK {
		t.Fatalf("Pay Now was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}
}

// TestARetiredAttemptStillSettlesIfTheStudentActuallyPaid is the other half of
// retiring rather than reusing, and it is the reason the retired status is
// 'abandoned' and not 'failed'.
//
// A student can pay on the checkout and close the browser before anything comes
// back through it. Their next click retires that attempt. If retiring it also
// made it terminal, the webhook that arrives a minute later -- the only thing
// that will ever tell the school the money arrived -- would be refused, and the
// payment would be lost. So a retired attempt must remain reconcilable, and this
// drives the real reconciliation path to prove it does rather than asserting
// that two string constants differ.
//
// What reconciliation establishes here is that PAYSTACK took the money, and the
// row moves to success+pending accordingly. It does not approve the payment and
// it sends no receipt: a retired attempt that turns out to have been paid lands
// in the same place as any other verified payment -- in front of the Main Admin.
func TestARetiredAttemptStillSettlesIfTheStudentActuallyPaid(t *testing.T) {
	sent := sealTestMail(t)
	paystack := &stubPaystack{status: "success", amount: 1500000, currency: "NGN", raw: `{"status":"success"}`}
	handler, mock := newWebhookTestHandler(t, paystack)

	// The row as the retry left it: same reference, same amount, no longer
	// pending -- retired by the student's second click.
	mock.ExpectQuery(`FROM payments WHERE payment_reference = \$1`).
		WithArgs(testReference).
		WillReturnRows(paymentRowColumns().AddRow(
			testPaymentID, testStudentID, "RCCU/2026/001", "JSS 1A", "Ada Okoro",
			"Ada Okoro", testAmountNaira, time.Now(), false, "paystack",
			testReference, models.PaymentStatusAbandoned, "Tuition",
		))
	// The reconcile UPDATE leaves approval_status alone for a non-'success'
	// input and moves it to 'pending' for a success, which is what the CASE in
	// reconcilePayment is for. No student lookup is queued: the receipt it used
	// to address from here is now sent at approval, and an unexpected query
	// would fail this test.
	expectReconcileUpdate(mock, "success", true, `{"status":"success"}`)

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload("charge.success", testReference)))

	if rec.Code != http.StatusOK {
		t.Fatalf("the webhook for a retired attempt returned %d, want %d -- a payment "+
			"the student really made would be lost.\nbody: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
	expectNoReceipt(t, sent, "a payment on a retired attempt that Paystack confirmed")
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the retired attempt was not settled as expected: %v", err)
	}
}

// TestPayNowRetriesOnceWhenAnotherAttemptWinsTheRace pins the one-pending-
// attempt index (migration 039) handling: a double click in two tabs can
// both pass the retire step, and the loser's INSERT is refused with SQLSTATE
// 23505. The handler must retire the winner and retry its own insert once --
// not answer 500 for a payment the student is actively trying to make. The
// winner's row becomes 'abandoned', which reconcilePayment can still revive
// if Paystack confirms that money moved, so no payment is lost by the retry.
func TestPayNowRetriesOnceWhenAnotherAttemptWinsTheRace(t *testing.T) {
	paystack := &stubPaystack{authorizationURL: "https://checkout.paystack.com/race"}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	// The losing insert: refused by idx_payments_one_pending_attempt.
	captured := new(string)
	mock.ExpectExec(`INSERT INTO payments`).
		WithArgs(11, "RC-011", "JSS 1", "Ada Okoro", "Ada Okoro", 25000.0,
			captureString{into: captured}, "tuition", 1, 2, 25000.0, 0.0).
		WillReturnError(errors.New("pgx: duplicate key value violates unique constraint \"idx_payments_one_pending_attempt\" (SQLSTATE 23505)"))
	// The retry: retire the winner, insert ours.
	expectPendingAttemptRetired(mock, 11)
	expectPendingAttemptInserted(mock, 11, 25000, 25000, 0)

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))
	if rec.Code != http.StatusOK {
		t.Fatalf("Pay Now after a lost race was answered %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if paystack.initCalls != 1 {
		t.Errorf("Paystack was initialized %d times, want exactly 1 (only the surviving attempt reaches checkout)", paystack.initCalls)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the database was not touched as expected: %v", err)
	}
}
