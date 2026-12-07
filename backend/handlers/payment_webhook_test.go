package handlers

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

// errStubVerifyUnavailable stands in for api.paystack.co being unreachable.
var errStubVerifyUnavailable = errors.New("paystack: dial tcp: connection refused")

// These tests cover the payment webhook: the path that records a payment when
// the student's browser never comes back.
//
// WHAT IS TESTED HERE, AND WHAT IS NOT. Everything below runs locally against a
// stubbed Paystack client and a mocked database. It proves the decisions this
// code makes -- signature handling, idempotency, amount and currency checks,
// what happens to a duplicate or an unknown reference -- and it proves them
// exhaustively, including the races, which is the part a live test-mode
// transaction cannot reliably produce on demand.
//
// It does NOT prove that the request format, the event names or the signature
// header are what Paystack actually sends, because that can only be confirmed
// by Paystack. See the report's "what still needs a real transaction" section.

const testWebhookSecret = "sk_test_this_is_not_a_real_key"

// stubPaystack stands in for the Paystack API.
//
// The reconciliation path asks Paystack what a transaction actually settled as,
// and that answer is the input every one of these tests varies. Reaching the
// real api.paystack.co from a unit test would make the suite depend on the
// network and on credentials, and would make "what if Paystack reports a
// different amount" impossible to ask at all.
type stubPaystack struct {
	status   string
	amount   int64
	currency string
	raw      string
	err      error

	verifyCalls   int
	lastReference string

	// What the INITIALIZE path asked for, and what it was told to hand back.
	//
	// Initialization is recorded rather than performed, for the same reason the
	// verify path is stubbed: the "Pay Now" regression is about what this server
	// asks Paystack for and what it returns to the browser, and neither needs a
	// live account to observe.
	authorizationURL string
	initErr          error
	initCalls        int
	initEmail        string
	initAmountKobo   int64
	initReference    string
	initCallbackURL  string

	// accessCode is what Paystack issues for the transaction the server created.
	// Settable so a test can prove the handler hands back the code Paystack
	// actually issued rather than something it made up; defaults to a fixed
	// value so the tests that do not care need not set it.
	accessCode string

	// Every reference this server has asked Paystack to initialize, in order.
	initReferences []string

	lastSubaccount        string
	lastTransactionCharge int64
	lastBearer            string
	splitCalls            int
}

func (s *stubPaystack) InitializeTransaction(email string, amountKobo int64, reference string, callbackURL string, metadata map[string]interface{}) (string, string, error) {
	s.initCalls++
	s.initEmail = email
	s.initAmountKobo = amountKobo
	s.initReference = reference
	s.initCallbackURL = callbackURL
	s.initReferences = append(s.initReferences, reference)
	code := s.accessCode
	if code == "" {
		code = "test-access-code"
	}
	return s.authorizationURL, code, s.initErr
}

func (s *stubPaystack) InitializeSplitTransaction(email string, amountKobo int64, reference string, callbackURL string, subaccount string, transactionChargeKobo int64, bearer string, metadata map[string]interface{}) (string, string, error) {
	s.splitCalls++
	s.lastSubaccount = subaccount
	s.lastTransactionCharge = transactionChargeKobo
	s.lastBearer = bearer
	return s.InitializeTransaction(email, amountKobo, reference, callbackURL, metadata)
}

func (s *stubPaystack) VerifyTransaction(reference string) (string, int64, string, string, error) {
	s.verifyCalls++
	s.lastReference = reference
	return s.status, s.amount, s.currency, s.raw, s.err
}

// newWebhookTestHandler wires a handler to a mocked database and a stubbed
// Paystack, and pins the secret the signature is computed with.
func newWebhookTestHandler(t *testing.T, paystack *stubPaystack) (*PaymentHandler, sqlmock.Sqlmock) {
	t.Helper()

	t.Setenv("PAYSTACK_SECRET_KEY", testWebhookSecret)

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("could not create the mock database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	return &PaymentHandler{DB: db, PaystackService: paystack}, mock
}

// signedWebhook builds a request whose signature is correct, exactly as
// Paystack would send it: HMAC-SHA512 over the raw body, hex encoded.
func signedWebhook(t *testing.T, payload string) *http.Request {
	t.Helper()
	return webhookWithSignature(t, payload, signBody(payload, testWebhookSecret))
}

// webhookWithSignature builds a request carrying whatever signature the test
// wants to present.
func webhookWithSignature(t *testing.T, payload, signature string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/payment/webhook", bytes.NewReader([]byte(payload)))
	if signature != "" {
		req.Header.Set(paystackSignatureHeader, signature)
	}
	return req
}

func signBody(body, secret string) string {
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

// webhookPayload is the envelope Paystack posts for a settled charge.
func webhookPayload(event, reference string) string {
	return `{"event":"` + event + `","data":{"reference":"` + reference + `","status":"success","amount":1500000,"currency":"NGN"}}`
}

// paymentRowColumns is the column list the handler's payment lookup expects.
func paymentRowColumns() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "student_id", "student_reg_number", "student_class", "student_name",
		"paid_by", "amount_paid", "date_paid", "payment_succeed", "payment_method",
		"payment_reference", "payment_status", "fee_type",
	})
}

// expectReconcileUpdate queues the one UPDATE reconcilePayment makes when it
// records what Paystack said about a transaction.
//
// It is a helper rather than a literal repeated in each test because the
// ARGUMENTS are the part that changed and the part worth asserting, and they
// changed in a way that is easy to get wrong in nine places at once. The
// statement used to be handed approved_by and approved_at alongside the status,
// which is how Paystack's confirmation came to be recorded as the school's
// approval of it. Those two arguments are gone: reconciliation establishes
// whether the gateway was paid, and nothing else. A test that spelled the
// statement out again would be quietly asserting the old shape back into place.
//
// The expected SQL deliberately names approval_status, so a rewrite that
// dropped the approval half of the statement fails here rather than silently
// passing. That the statement does NOT mention approved_by or approved_at is
// asserted in payment_approval_test.go, against the source, because "an
// argument is absent" is not something a call expectation can express.
//
// It also pins the ::varchar cast, and that is the fix for a production outage
// rather than a style preference. "$1" is used twice in this statement and the
// two uses deduce different types -- character varying from the SET target
// (payments.payment_status is VARCHAR(20)) and text from "WHEN $1 = 'success'"
// (unknown = unknown resolves through the text operator). PostgreSQL rejects a
// parameter with two deduced types outright:
//
//	ERROR: inconsistent types deduced for parameter $1 (SQLSTATE 42P08)
//
// Every test below that reconciles a payment therefore fails if the cast is
// removed, which is the only way to catch this without a live server: sqlmock
// never talks to PostgreSQL, so it cannot produce a 42P08 itself, and a test
// that only checked the arguments would keep passing while the statement could
// not be prepared at all. See TestTheReconcileStatementTypesItsParameters for
// the assertion on the cast itself.
func expectReconcileUpdate(mock sqlmock.Sqlmock, status string, succeeded bool, raw string) {
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1,.*`+
		`approval_status = CASE\s+WHEN approval_status = 'approved' THEN 'approved'\s+`+
		`WHEN \$1::varchar = 'success' THEN 'pending'`).
		WithArgs(status, succeeded, raw, testPaymentID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
}

// expectNoReceipt guards the rule that moved the receipt to the approval step.
//
// Nothing on the Paystack path is allowed to notify anyone. The student and
// their parent are told the payment was approved when the school approves it,
// and this is what makes "the webhook sent an email" a test failure rather than
// something noticed by a family being told twice about one payment.
func expectNoReceipt(t *testing.T, sent *[]capturedMail, when string) {
	t.Helper()
	if len(*sent) != 0 {
		t.Errorf("%s produced %d notification(s), want none.\n"+
			"Paystack confirming that a card was charged is not the school accepting "+
			"the payment. The receipt is sent when the Main Admin approves it, and "+
			"sending one here tells a family their fee is settled before anyone at "+
			"the school has looked at it.\nfirst message: %q",
			when, len(*sent), firstMailSummary(*sent))
	}
}

func firstMailSummary(sent []capturedMail) string {
	if len(sent) == 0 {
		return ""
	}
	return sent[0].Subject + ": " + sent[0].Body
}

const (
	testReference   = "RCCU-11-1700000000000000000"
	testStudentID   = 11
	testPaymentID   = 7
	testAmountNaira = 15000.00
)

func TestPaystackWebhookRejectsAForgedSignature(t *testing.T) {
	// The attack this stops is someone who knows a reference -- or can guess
	// one -- posting "charge.success" and marking their own fee paid. Without
	// the signature check that request is indistinguishable from Paystack's.
	paystack := &stubPaystack{status: "success", amount: 1500000, currency: "NGN"}
	handler, mock := newWebhookTestHandler(t, paystack)
	// No expectations on the mock: a rejected request must not reach the
	// database at all, and sqlmock fails the test if it does.

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, webhookWithSignature(t, webhookPayload("charge.success", testReference), "deadbeef"))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("a webhook with a forged signature returned %d, want %d.\n"+
			"Any caller who can reach this route could otherwise mark an arbitrary "+
			"payment as paid.\nbody: %s", rec.Code, http.StatusUnauthorized, rec.Body.String())
	}
	if paystack.verifyCalls != 0 {
		t.Errorf("the handler asked Paystack to verify a transaction despite the bad signature")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a rejected webhook touched the database: %v", err)
	}
}

func TestPaystackWebhookRejectsASignatureMadeWithTheWrongKey(t *testing.T) {
	// A well-formed signature is not enough -- it has to be made with THIS
	// account's secret. An attacker who has their own Paystack account can
	// produce a perfectly valid signature for their own key.
	paystack := &stubPaystack{status: "success", amount: 1500000, currency: "NGN"}
	handler, mock := newWebhookTestHandler(t, paystack)

	payload := webhookPayload("charge.success", testReference)
	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, webhookWithSignature(t, payload, signBody(payload, "sk_test_someone_elses_key")))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("a webhook signed with a different account's key returned %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a webhook signed with the wrong key touched the database: %v", err)
	}
}

func TestPaystackWebhookRejectsAnUnsignedRequest(t *testing.T) {
	paystack := &stubPaystack{status: "success", amount: 1500000, currency: "NGN"}
	handler, _ := newWebhookTestHandler(t, paystack)

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, webhookWithSignature(t, webhookPayload("charge.success", testReference), ""))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("a webhook with no signature header returned %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestPaystackWebhookRejectsABodyChangedAfterSigning(t *testing.T) {
	// The signature covers the bytes, not the parsed meaning. Re-encoding or
	// editing the body invalidates it -- this is why the handler reads the raw
	// body before parsing anything.
	paystack := &stubPaystack{status: "success", amount: 1500000, currency: "NGN"}
	handler, _ := newWebhookTestHandler(t, paystack)

	original := webhookPayload("charge.success", testReference)
	tampered := webhookPayload("charge.success", "RCCU-99-1700000000000000000")

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, webhookWithSignature(t, tampered, signBody(original, testWebhookSecret)))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("a body edited after signing returned %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestPaystackWebhookRecordsASuccessfulPayment(t *testing.T) {
	// The core case, and the one the whole change exists for: the student paid
	// and closed the browser. Nothing called /payment/verify. This request is
	// the only thing that will ever tell the school the money arrived.
	//
	// WHAT IT RECORDS IS VERIFICATION, NOT APPROVAL. The row moves to
	// payment_status = 'success' -- Paystack's answer, independently re-read
	// from the API -- and stops there. approval_status stays 'pending' and the
	// approval columns are not written, because the school has not decided
	// anything about this payment yet. No receipt goes out.
	sent := sealTestMail(t)
	paystack := &stubPaystack{status: "success", amount: 1500000, currency: "NGN", raw: `{"status":"success"}`}
	handler, mock := newWebhookTestHandler(t, paystack)

	mock.ExpectQuery(`FROM payments WHERE payment_reference = \$1`).
		WithArgs(testReference).
		WillReturnRows(paymentRowColumns().AddRow(
			testPaymentID, testStudentID, "RCCU/2026/001", "JSS 1A", "Ada Okoro",
			"Ada Okoro", testAmountNaira, time.Now(), false, "paystack",
			testReference, "pending", "Tuition",
		))
	expectReconcileUpdate(mock, "success", true, `{"status":"success"}`)

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload("charge.success", testReference)))

	if rec.Code != http.StatusOK {
		t.Fatalf("a valid webhook returned %d, want %d.\nbody: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if paystack.verifyCalls != 1 {
		t.Errorf("Paystack verify was called %d times, want exactly 1 -- the payload's own "+
			"claim of success must not be trusted on its own", paystack.verifyCalls)
	}
	if paystack.lastReference != testReference {
		t.Errorf("Paystack was asked about reference %q, want %q", paystack.lastReference, testReference)
	}
	expectNoReceipt(t, sent, "a webhook confirming a charge")
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the payment was not recorded as expected: %v", err)
	}
}

func TestPaystackWebhookDoesNotTrustThePayloadAmount(t *testing.T) {
	// The amount in the webhook body says one thing (15,000 naira) while
	// Paystack's API reports the transaction actually settled for 1 naira.
	// Recording this as paid would hand over the fee for free, so the
	// reconciliation must consult the API's figure and refuse.
	paystack := &stubPaystack{status: "success", amount: 100, currency: "NGN", raw: `{"status":"success"}`}
	handler, mock := newWebhookTestHandler(t, paystack)

	mock.ExpectQuery(`FROM payments WHERE payment_reference = \$1`).
		WithArgs(testReference).
		WillReturnRows(paymentRowColumns().AddRow(
			testPaymentID, testStudentID, "RCCU/2026/001", "JSS 1A", "Ada Okoro",
			"Ada Okoro", testAmountNaira, time.Now(), false, "paystack",
			testReference, "pending", "Tuition",
		))
	expectReconcileUpdate(mock, "failed", false, `{"status":"success"}`)
	// No student lookup and no receipt: a short payment is not a payment.

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload("charge.success", testReference)))

	if rec.Code != http.StatusOK {
		t.Fatalf("the webhook returned %d, want %d -- an amount mismatch is not a delivery failure",
			rec.Code, http.StatusOK)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("an underpaid transaction was not recorded as failed: %v", err)
	}
}

func TestPaystackWebhookRejectsAMismatchedCurrency(t *testing.T) {
	// Same numeric amount, settled in a different currency. Without the
	// currency check this is accepted as the full fee.
	paystack := &stubPaystack{status: "success", amount: 1500000, currency: "USD", raw: `{"status":"success"}`}
	handler, mock := newWebhookTestHandler(t, paystack)

	mock.ExpectQuery(`FROM payments WHERE payment_reference = \$1`).
		WithArgs(testReference).
		WillReturnRows(paymentRowColumns().AddRow(
			testPaymentID, testStudentID, "RCCU/2026/001", "JSS 1A", "Ada Okoro",
			"Ada Okoro", testAmountNaira, time.Now(), false, "paystack",
			testReference, "pending", "Tuition",
		))
	expectReconcileUpdate(mock, "failed", false, `{"status":"success"}`)

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload("charge.success", testReference)))

	if rec.Code != http.StatusOK {
		t.Fatalf("the webhook returned %d, want %d", rec.Code, http.StatusOK)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a transaction in the wrong currency was not recorded as failed: %v", err)
	}
}

func TestPaystackWebhookIsIdempotentForAnAlreadySuccessfulPayment(t *testing.T) {
	// Paystack redelivers. A second delivery of the same event must not write a
	// second payment, and must above all not send a second receipt -- the
	// student and their parents would see the school bill them twice.
	sent := sealTestMail(t)
	paystack := &stubPaystack{status: "success", amount: 1500000, currency: "NGN"}
	handler, mock := newWebhookTestHandler(t, paystack)

	mock.ExpectQuery(`FROM payments WHERE payment_reference = \$1`).
		WithArgs(testReference).
		WillReturnRows(paymentRowColumns().AddRow(
			testPaymentID, testStudentID, "RCCU/2026/001", "JSS 1A", "Ada Okoro",
			"Ada Okoro", testAmountNaira, time.Now(), true, "paystack",
			testReference, "success", "Tuition",
		))
	// Deliberately no UPDATE and no notification expectations: if the handler
	// attempted either, sqlmock would fail this test.

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload("charge.success", testReference)))

	if rec.Code != http.StatusOK {
		t.Fatalf("a duplicate webhook returned %d, want %d -- Paystack must be able to "+
			"deliver twice without the school treating it as an error", rec.Code, http.StatusOK)
	}
	if paystack.verifyCalls != 0 {
		t.Errorf("a already-settled payment was re-verified with Paystack %d time(s); "+
			"the stored status is authoritative and no further call was needed", paystack.verifyCalls)
	}
	if len(*sent) != 0 {
		t.Errorf("a duplicate webhook sent %d more receipt(s); the student and their parents "+
			"would see the same payment confirmed twice", len(*sent))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a duplicate webhook did more than read the existing payment: %v", err)
	}
}

func TestPaystackWebhookSendsNoSecondReceiptWhenItLosesTheRace(t *testing.T) {
	// The race the conditional UPDATE exists for: the student's browser
	// callback and Paystack's webhook arrive together, both read 'pending',
	// both verify. The database lets exactly one of them write, and only that
	// one may send a receipt.
	sent := sealTestMail(t)
	paystack := &stubPaystack{status: "success", amount: 1500000, currency: "NGN", raw: `{"status":"success"}`}
	handler, mock := newWebhookTestHandler(t, paystack)

	mock.ExpectQuery(`FROM payments WHERE payment_reference = \$1`).
		WithArgs(testReference).
		WillReturnRows(paymentRowColumns().AddRow(
			testPaymentID, testStudentID, "RCCU/2026/001", "JSS 1A", "Ada Okoro",
			"Ada Okoro", testAmountNaira, time.Now(), false, "paystack",
			testReference, "pending", "Tuition",
		))
	// Zero rows affected: the other caller got there first. The statement is
	// matched with the same pattern expectReconcileUpdate uses, cast and all --
	// this test writes its expectation inline only because of the 0-row result,
	// and it must not be the one place where a broken statement can hide.
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE payments\s+SET payment_status = \$1,.*`+
		`approval_status = CASE\s+WHEN approval_status = 'approved' THEN 'approved'\s+`+
		`WHEN \$1::varchar = 'success' THEN 'pending'`).
		WithArgs("success", true, `{"status":"success"}`, testPaymentID).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`SELECT payment_status FROM payments WHERE id = \$1`).
		WithArgs(testPaymentID).
		WillReturnRows(sqlmock.NewRows([]string{"payment_status"}).AddRow("success"))
	mock.ExpectRollback()
	// No student lookup, no notification: the winner already did that.

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload("charge.success", testReference)))

	if rec.Code != http.StatusOK {
		t.Fatalf("the losing side of a race returned %d, want %d", rec.Code, http.StatusOK)
	}
	if len(*sent) != 0 {
		t.Errorf("the losing side of the race sent %d receipt(s); the caller that actually "+
			"wrote the payment is the only one allowed to notify anyone", len(*sent))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the losing side of the race behaved incorrectly: %v", err)
	}
}

func TestPaystackWebhookIgnoresAnUnknownReference(t *testing.T) {
	// A signed webhook for a reference this database has never seen. It is
	// acknowledged -- 404 would make Paystack redeliver it forever -- but
	// nothing is written: the money is not this school's.
	paystack := &stubPaystack{status: "success", amount: 1500000, currency: "NGN"}
	handler, mock := newWebhookTestHandler(t, paystack)

	mock.ExpectQuery(`FROM payments WHERE payment_reference = \$1`).
		WithArgs("RCCU-999-1700000000000000000").
		WillReturnRows(paymentRowColumns()) // empty
	// No UPDATE: an unknown reference must never create or mark a payment.

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload("charge.success", "RCCU-999-1700000000000000000")))

	if rec.Code != http.StatusOK {
		t.Fatalf("an unknown reference returned %d, want %d.\n"+
			"A non-2xx makes Paystack retry the same undeliverable event indefinitely.",
			rec.Code, http.StatusOK)
	}
	if paystack.verifyCalls != 0 {
		t.Errorf("an unknown reference was sent to Paystack to verify %d time(s); "+
			"there is no payment of ours to verify", paystack.verifyCalls)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("an unknown reference caused a write: %v", err)
	}
}

func TestPaystackWebhookIgnoresUnhandledEvents(t *testing.T) {
	// Paystack emits many other event types. None of them say anything about
	// whether a school fee was paid, and none may move a payment.
	paystack := &stubPaystack{status: "success", amount: 1500000, currency: "NGN"}
	handler, mock := newWebhookTestHandler(t, paystack)

	for _, event := range []string{"transfer.success", "subscription.create", "refund.processed", "customeridentification.success"} {
		t.Run(event, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload(event, testReference)))

			if rec.Code != http.StatusOK {
				t.Fatalf("event %q returned %d, want %d", event, rec.Code, http.StatusOK)
			}
		})
	}
	if paystack.verifyCalls != 0 {
		t.Errorf("an unhandled event triggered %d Paystack verification(s)", paystack.verifyCalls)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("an unhandled event touched the database: %v", err)
	}
}

func TestPaystackWebhookRecordsAFailedCharge(t *testing.T) {
	// A charge that did not go through. Recording it as failed is what stops
	// the payment sitting at 'pending' forever, which makes a student's
	// outstanding balance wrong in the direction that matters.
	paystack := &stubPaystack{status: "failed", amount: 0, currency: "NGN", raw: `{"status":"failed"}`}
	handler, mock := newWebhookTestHandler(t, paystack)

	mock.ExpectQuery(`FROM payments WHERE payment_reference = \$1`).
		WithArgs(testReference).
		WillReturnRows(paymentRowColumns().AddRow(
			testPaymentID, testStudentID, "RCCU/2026/001", "JSS 1A", "Ada Okoro",
			"Ada Okoro", testAmountNaira, time.Now(), false, "paystack",
			testReference, "pending", "Tuition",
		))
	expectReconcileUpdate(mock, "failed", false, `{"status":"failed"}`)

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload("charge.failed", testReference)))

	if rec.Code != http.StatusOK {
		t.Fatalf("a failed charge returned %d, want %d", rec.Code, http.StatusOK)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a failed charge was not recorded: %v", err)
	}
}

func TestPaystackWebhookAsksForARetryWhenPaystackIsUnreachable(t *testing.T) {
	// Our side could not complete the work and the failure is transient, so
	// this is the one case that must NOT be acknowledged -- a 200 here would
	// silently drop the payment Paystack was trying to tell us about.
	paystack := &stubPaystack{err: errStubVerifyUnavailable}
	handler, mock := newWebhookTestHandler(t, paystack)

	mock.ExpectQuery(`FROM payments WHERE payment_reference = \$1`).
		WithArgs(testReference).
		WillReturnRows(paymentRowColumns().AddRow(
			testPaymentID, testStudentID, "RCCU/2026/001", "JSS 1A", "Ada Okoro",
			"Ada Okoro", testAmountNaira, time.Now(), false, "paystack",
			testReference, "pending", "Tuition",
		))

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload("charge.success", testReference)))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("an unreachable Paystack returned %d, want %d so the delivery is retried.\n"+
			"Acknowledging it would lose the payment permanently.", rec.Code, http.StatusInternalServerError)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database work: %v", err)
	}
}

func TestPaystackWebhookRefusesNonPostRequests(t *testing.T) {
	paystack := &stubPaystack{}
	handler, _ := newWebhookTestHandler(t, paystack)

	req := httptest.NewRequest(http.MethodGet, "/payment/webhook", nil)
	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("a GET returned %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestPaystackWebhookRefusesWhenNoSecretIsConfigured(t *testing.T) {
	// With no secret there is no way to tell a real webhook from a forged one.
	// Accepting anything would be worse than accepting nothing.
	t.Setenv("PAYSTACK_SECRET_KEY", "")

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("could not create the mock database: %v", err)
	}
	defer db.Close()

	handler := &PaymentHandler{DB: db, PaystackService: &stubPaystack{}}
	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, webhookWithSignature(t, webhookPayload("charge.success", testReference), "anything"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("with no secret configured the webhook returned %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a webhook was processed without a configured secret: %v", err)
	}
}

func TestPaystackWebhookAcceptsTheRealSignatureFormat(t *testing.T) {
	// Guards the signature scheme itself: hex-encoded HMAC-SHA512 over the raw
	// body, keyed by the secret. If this ever stops holding, every genuine
	// Paystack delivery would be rejected and no payment would ever be
	// recorded server-side again -- a failure that is completely silent,
	// because Paystack's retries would only show up in its own dashboard.
	body := []byte(webhookPayload("charge.success", testReference))

	mac := hmac.New(sha512.New, []byte(testWebhookSecret))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))

	if len(expected) != 128 {
		t.Fatalf("HMAC-SHA512 hex is %d characters, want 128", len(expected))
	}
	if !validPaystackSignature(testWebhookSecret, body, expected) {
		t.Fatal("validPaystackSignature rejected a correctly signed body")
	}
	// Uppercase hex is what a case-insensitive comparison would accept and
	// Paystack does not send; treating a differently-cased string as valid
	// would widen the set of accepted signatures for no reason.
	if validPaystackSignature(testWebhookSecret, body, strings.ToUpper(expected)) {
		t.Error("validPaystackSignature accepted an uppercase signature")
	}
	if !validPaystackSignature(testWebhookSecret, body, " "+expected+" ") {
		t.Error("validPaystackSignature rejected a signature with surrounding whitespace, " +
			"which a proxy may add")
	}
	if validPaystackSignature("", body, expected) {
		t.Error("validPaystackSignature accepted a signature with no secret to check it against")
	}
}

func TestWebhookResponseBodyIsValidJSON(t *testing.T) {
	// Paystack ignores the body, but a malformed one would be a symptom of
	// something else being wrong on a path that is hard to observe.
	paystack := &stubPaystack{status: "success", amount: 1500000, currency: "NGN"}
	handler, mock := newWebhookTestHandler(t, paystack)

	mock.ExpectQuery(`FROM payments WHERE payment_reference = \$1`).
		WithArgs(testReference).
		WillReturnRows(paymentRowColumns())

	rec := httptest.NewRecorder()
	handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload("charge.success", testReference)))

	var decoded map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("the webhook response was not valid JSON: %v\nbody: %s", err, rec.Body.String())
	}
}
