package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"

	"github.com/DATA-DOG/go-sqlmock"
)

// The verification path: what happens after the student finishes -- or claims to
// have finished -- on the Paystack checkout.
//
// TWO THINGS ASK THE SERVER THE SAME QUESTION, and both come here. The popup's
// onSuccess callback fires in the student's browser and the page sends the
// reference to /payment/verify. Paystack itself posts charge.success to
// /payment/webhook, which does not involve the student's browser at all. Either
// can arrive first, either can arrive twice, and on a slow checkout both can
// arrive for the same payment.
//
// The property under test is therefore not "does a success get recorded" -- the
// webhook tests already cover that -- but "does a success get recorded exactly
// ONCE, and only for a reference this school created, and only for the student
// whose payment it is".

// verifyRequest is the GET the payment page makes after the popup closes.
func verifyRequest(t *testing.T, reference, userID, role string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/payment/verify?reference="+reference, nil)
	return middleware.WithIdentity(req, userID, role)
}

// successfulCharge is the Paystack answer for a payment that went through.
func successfulCharge() *stubPaystack {
	return &stubPaystack{
		status:   "success",
		amount:   helpers.NairaToKobo(testAmountNaira),
		currency: "NGN",
		raw:      `{"status":"success"}`,
	}
}

// expectPaymentLookup queues the read of the payment row a reference belongs to.
func expectPaymentLookup(mock sqlmock.Sqlmock, status string) {
	mock.ExpectQuery(`FROM payments WHERE payment_reference = \$1`).
		WithArgs(testReference).
		WillReturnRows(paymentRowColumns().AddRow(
			testPaymentID, testStudentID, "RCCU/2026/001", "JSS 1A", "Ada Okoro",
			"Ada Okoro", testAmountNaira, time.Now(), false, "paystack",
			testReference, status, "Tuition",
		))
}

// TestVerifyRecordsASuccessfulPayment drives the callback path end to end: the
// student's browser says the popup finished, the server asks Paystack what
// really happened, and the row moves to success.
//
// "Success" is the GATEWAY's verdict and the test stops there. The handler must
// not go on to approve the payment, and must not send the family a receipt:
// both of those are the school's decision, made later, by a person. What this
// asserts is the whole of what Paystack is entitled to establish.
func TestVerifyRecordsASuccessfulPayment(t *testing.T) {
	sent := sealTestMail(t)
	paystack := successfulCharge()
	handler, mock := newWebhookTestHandler(t, paystack)

	expectPaymentLookup(mock, models.PaymentStatusPending)
	expectReconcileUpdate(mock, "success", true, `{"status":"success"}`)
	// No student lookup is queued. reconcilePayment used to make one to address
	// the receipt; if it still does, sqlmock fails this test on the unexpected
	// query -- which is the assertion that the receipt has moved.

	rec := httptest.NewRecorder()
	handler.VerifyPayment(rec, verifyRequest(t, testReference, "11", "student"))

	if rec.Code != http.StatusOK {
		t.Fatalf("verifying a successful payment returned %d, want %d: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}

	var response struct {
		PaymentStatus string `json:"payment_status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("the verify response is not valid JSON: %v (%s)", err, rec.Body.String())
	}
	if response.PaymentStatus != models.PaymentStatusSuccess {
		t.Errorf("payment_status = %q, want %q", response.PaymentStatus, models.PaymentStatusSuccess)
	}
	expectNoReceipt(t, sent, "a browser callback confirming a charge")
}

// TestVerifyDoesNotMarkAPaymentSuccessfulOnTheBrowsersWord is the rule the whole
// callback path exists to enforce.
//
// The browser is the least trustworthy participant here: the student controls
// it, and the reference in the URL is a string anyone can type. So onSuccess is
// treated as a question rather than an answer -- the handler must go to Paystack
// and be told, and when Paystack does not confirm a success, nothing may be
// recorded as one.
//
// The cases below are the ways a browser's onSuccess can be wrong: the student
// closed the checkout without paying, the charge was declined, and Paystack
// could not be reached at all.
//
// Note that the middle case is a FAILED status, not a silent success. A payment
// that Paystack reports as not successful must be recorded as not successful, so
// that the row stops looking pending and the student is not left believing an
// unconfirmed attempt is still in flight.
func TestVerifyDoesNotMarkAPaymentSuccessfulOnTheBrowsersWord(t *testing.T) {
	cases := []struct {
		name        string
		paystack    *stubPaystack
		wantStatus  string
		wantCode    int
		description string
	}{
		{
			name: "the student closed the checkout without paying",
			paystack: &stubPaystack{
				status: "abandoned", amount: 0, currency: "NGN",
				raw: `{"status":"abandoned"}`,
			},
			wantStatus:  models.PaymentStatusAbandoned,
			wantCode:    http.StatusOK,
			description: "the student closed the checkout before paying",
		},
		{
			name: "the charge was declined",
			paystack: &stubPaystack{
				status: "failed", amount: 0, currency: "NGN",
				raw: `{"status":"failed"}`,
			},
			wantStatus:  models.PaymentStatusFailed,
			wantCode:    http.StatusOK,
			description: "Paystack reported the charge as failed",
		},
		{
			name: "Paystack could not be reached",
			paystack: &stubPaystack{
				err: errStubVerifyUnavailable,
			},
			wantStatus:  "",
			wantCode:    http.StatusBadGateway,
			description: "no status may change when the answer is unknown",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, mock := newWebhookTestHandler(t, tc.paystack)

			expectPaymentLookup(mock, models.PaymentStatusPending)
			if tc.paystack.err != nil {
				// The row is loaded and Paystack is consulted through
				// reconcilePayment, and the failure must stop there: no UPDATE
				// is queued, so any attempt to write would be an unmet
				// expectation and fail this test.
			} else {
				expectReconcileUpdate(mock, tc.wantStatus, false, tc.paystack.raw)
			}

			rec := httptest.NewRecorder()
			handler.VerifyPayment(rec, verifyRequest(t, testReference, "11", "student"))

			if rec.Code != tc.wantCode {
				t.Errorf("verify returned %d, want %d (%s): %s",
					rec.Code, tc.wantCode, tc.description, rec.Body.String())
			}

			var response struct {
				PaymentStatus string `json:"payment_status"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				// The 502 case returns an {"error": ...} body, which is still
				// valid JSON but carries no status.
				return
			}
			if response.PaymentStatus == models.PaymentStatusSuccess {
				t.Errorf("a payment was reported successful when %s. onSuccess is a hint "+
					"from the student's browser, never evidence that the school was paid.",
					tc.description)
			}
			if tc.wantStatus != "" && response.PaymentStatus != tc.wantStatus {
				t.Errorf("payment_status = %q, want %q (%s)",
					response.PaymentStatus, tc.wantStatus, tc.description)
			}
		})
	}
}

// TestVerifyRefusesAReferenceOutsideTheCallersOwnPayments is the ownership rule.
//
// A reference is guessable-shaped and the endpoint takes it straight from the
// query string, so without this check any signed-in student could confirm -- and
// learn the amount and status of -- another family's payment by trying
// references. The student id compared against is the one from the verified
// token, never anything in the request.
func TestVerifyRefusesAReferenceOutsideTheCallersOwnPayments(t *testing.T) {
	paystack := successfulCharge()
	handler, mock := newWebhookTestHandler(t, paystack)

	// The payment belongs to student 11; the caller is student 99.
	expectPaymentLookup(mock, models.PaymentStatusPending)

	rec := httptest.NewRecorder()
	handler.VerifyPayment(rec, verifyRequest(t, testReference, "99", "student"))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("a student verifying another student's reference was answered %d, want "+
			"%d -- the reference alone must not be enough to read or settle a payment.\n%s",
			rec.Code, http.StatusForbidden, rec.Body.String())
	}
	if paystack.verifyCalls != 0 {
		t.Errorf("the handler asked Paystack about another student's reference %d time(s) "+
			"before refusing", paystack.verifyCalls)
	}
	if strings.Contains(rec.Body.String(), "success") {
		t.Errorf("the refusal leaked the payment's status: %s", rec.Body.String())
	}
}

// TestVerifyRefusesAReferenceThatDoesNotExist pins the 404.
//
// A reference this deployment never created is a real case, not a bug: the
// application writes the pending row before asking Paystack to initialize, so
// every reference it ever minted has a row. One with no row came from somewhere
// else, and must not be treated as a payment of ours.
func TestVerifyRefusesAReferenceThatDoesNotExist(t *testing.T) {
	paystack := successfulCharge()
	handler, mock := newWebhookTestHandler(t, paystack)

	mock.ExpectQuery(`FROM payments WHERE payment_reference = \$1`).
		WithArgs(testReference).
		WillReturnRows(paymentRowColumns())

	rec := httptest.NewRecorder()
	handler.VerifyPayment(rec, verifyRequest(t, testReference, "11", "student"))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("an unknown reference was answered %d, want %d: %s",
			rec.Code, http.StatusNotFound, rec.Body.String())
	}
	if paystack.verifyCalls != 0 {
		t.Errorf("the handler asked Paystack about an unknown reference")
	}
}

// TestVerifyRequiresAReferenceAndACaller covers the two ways in with nothing to
// go on. Neither may reach the database or Paystack.
func TestVerifyRequiresAReferenceAndACaller(t *testing.T) {
	handler, _ := newWebhookTestHandler(t, successfulCharge())

	// No reference.
	rec := httptest.NewRecorder()
	handler.VerifyPayment(rec, verifyRequest(t, "", "11", "student"))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("verify with no reference returned %d, want %d", rec.Code, http.StatusBadRequest)
	}

	// No identity: the request never passed through authentication.
	rec = httptest.NewRecorder()
	handler.VerifyPayment(rec, httptest.NewRequest(http.MethodGet,
		"/payment/verify?reference="+testReference, nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("verify with no authenticated caller returned %d, want %d",
			rec.Code, http.StatusUnauthorized)
	}
}

// TestVerifyNeverReturnsTheSecretKey repeats the disclosure rule on this path.
//
// Two endpoints now answer a payment question, so both have to be checked: the
// one that leaks a secret is the one nobody thought to look at.
func TestVerifyNeverReturnsTheSecretKey(t *testing.T) {
	handler, mock := newWebhookTestHandler(t, successfulCharge())

	expectPaymentLookup(mock, models.PaymentStatusPending)
	expectReconcileUpdate(mock, "success", true, `{"status":"success"}`)

	rec := httptest.NewRecorder()
	handler.VerifyPayment(rec, verifyRequest(t, testReference, "11", "student"))

	body := rec.Body.String()
	if strings.Contains(body, testWebhookSecret) || strings.Contains(body, "sk_test_") ||
		strings.Contains(body, "sk_live_") {
		t.Errorf("the verify response carries the Paystack secret key:\n%s", body)
	}
}

// TestVerifyingTheSamePaymentTwiceSettlesItOnce is idempotency on the callback
// path, which is the path a student can trigger repeatedly by refreshing.
//
// The second call must reach the terminal-state short-circuit in
// reconcilePayment: no second question to Paystack and no second UPDATE. A
// student who refreshes is the normal case, not an attack.
//
// What is left to count here is the Paystack calls and the database writes,
// both of which sqlmock checks: the first call queues one UPDATE, and a second
// one would be an unmet expectation. The receipt count can no longer carry this
// property, because the callback sends no receipt at all any more -- that is
// the change, and the assertion below is that it is still true after a repeat.
func TestVerifyingTheSamePaymentTwiceSettlesItOnce(t *testing.T) {
	sent := sealTestMail(t)
	paystack := successfulCharge()
	handler, mock := newWebhookTestHandler(t, paystack)

	// First call: pending, settles.
	expectPaymentLookup(mock, models.PaymentStatusPending)
	expectReconcileUpdate(mock, "success", true, `{"status":"success"}`)

	// Second call: the row now reads 'success', so only the lookup is queued.
	// Any UPDATE or Paystack call would be an unmet expectation.
	expectPaymentLookup(mock, models.PaymentStatusSuccess)

	for i := 1; i <= 2; i++ {
		rec := httptest.NewRecorder()
		handler.VerifyPayment(rec, verifyRequest(t, testReference, "11", "student"))
		if rec.Code != http.StatusOK {
			t.Fatalf("verify call %d returned %d, want %d: %s",
				i, rec.Code, http.StatusOK, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"success"`) {
			t.Errorf("verify call %d did not report success: %s", i, rec.Body.String())
		}
	}

	if paystack.verifyCalls != 1 {
		t.Errorf("Paystack was asked to verify the same payment %d times, want 1 -- the "+
			"second call should have short-circuited on the stored 'success' status",
			paystack.verifyCalls)
	}
	expectNoReceipt(t, sent, "verifying the same payment twice")
}

// TestTheCallbackAndTheWebhookCannotBothSettleTheSamePayment is the interaction
// the brief called out, and it is the one that costs real money when it is
// wrong: the balance must move once for one payment, whichever of the two
// confirmations arrives first.
//
// Both directions are driven here, because the bug is order-dependent and a
// test of one order cannot observe the other. In each, the second arrival finds
// a row that is no longer pending, so it must stop at the terminal-state
// short-circuit: no Paystack call and no second UPDATE -- in particular no
// second application of the amount against the student's balance, which is what
// "the student pays half of what they owe twice over" looks like.
func TestTheCallbackAndTheWebhookCannotBothSettleTheSamePayment(t *testing.T) {
	// settle is the first arrival's work: read the pending row, ask Paystack,
	// and write the terminal status.
	settle := func(mock sqlmock.Sqlmock) {
		expectPaymentLookup(mock, models.PaymentStatusPending)
		expectReconcileUpdate(mock, "success", true, `{"status":"success"}`)
	}

	t.Run("the callback arrives first", func(t *testing.T) {
		sent := sealTestMail(t)
		paystack := successfulCharge()
		handler, mock := newWebhookTestHandler(t, paystack)

		settle(mock)
		// The webhook now arrives for a payment that is already settled.
		expectPaymentLookup(mock, models.PaymentStatusSuccess)

		rec := httptest.NewRecorder()
		handler.VerifyPayment(rec, verifyRequest(t, testReference, "11", "student"))
		if rec.Code != http.StatusOK {
			t.Fatalf("the callback was answered %d, want %d: %s",
				rec.Code, http.StatusOK, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload("charge.success", testReference)))
		if rec.Code != http.StatusOK {
			t.Fatalf("the webhook that followed the callback was answered %d, want %d -- "+
				"Paystack would retry it indefinitely.\nbody: %s",
				rec.Code, http.StatusOK, rec.Body.String())
		}

		assertSettledOnce(t, paystack, sent)
	})

	t.Run("the webhook arrives first", func(t *testing.T) {
		sent := sealTestMail(t)
		paystack := successfulCharge()
		handler, mock := newWebhookTestHandler(t, paystack)

		settle(mock)
		// The callback now arrives for a payment that is already settled.
		expectPaymentLookup(mock, models.PaymentStatusSuccess)

		rec := httptest.NewRecorder()
		handler.PaystackWebhook(rec, signedWebhook(t, webhookPayload("charge.success", testReference)))
		if rec.Code != http.StatusOK {
			t.Fatalf("the webhook was answered %d, want %d: %s",
				rec.Code, http.StatusOK, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		handler.VerifyPayment(rec, verifyRequest(t, testReference, "11", "student"))
		if rec.Code != http.StatusOK {
			t.Fatalf("the callback that followed the webhook was answered %d, want %d: %s",
				rec.Code, http.StatusOK, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"success"`) {
			t.Errorf("the callback did not report the payment as successful even though the "+
				"webhook had already settled it: %s", rec.Body.String())
		}

		assertSettledOnce(t, paystack, sent)
	})
}

// assertSettledOnce is the shared verdict for both orderings above.
//
// The database expectations do the heavy lifting here: sqlmock fails the test if
// an UPDATE arrives that was not queued, so a second write to the payment row
// cannot pass unnoticed. What is left to check is that Paystack was asked once
// and that neither arrival notified anyone.
func assertSettledOnce(t *testing.T, paystack *stubPaystack, sent *[]capturedMail) {
	t.Helper()

	if paystack.verifyCalls != 1 {
		t.Errorf("Paystack was asked to verify the payment %d times, want 1 -- the second "+
			"confirmation should have short-circuited on the stored status", paystack.verifyCalls)
	}
	expectNoReceipt(t, sent, "one payment confirmed twice over")
}

// TestThePopupIsOpenedWithTheServersAccessCodeAndAmount is the payload the
// payment page's Paystack Popup V2 call depends on.
//
// The popup is opened with resumeTransaction(access_code), so the access code
// has to be the one Paystack issued for the transaction this server created --
// not a value the handler invented, and not absent. The amounts are returned in
// both units because the page prints them; it does not compute them, and it
// never sends one back.
func TestThePopupIsOpenedWithTheServersAccessCodeAndAmount(t *testing.T) {
	const issuedAccessCode = "8x1yzq4m0p_access"

	paystack := &stubPaystack{
		authorizationURL: "https://checkout.paystack.com/8x1yzq4m0p",
		accessCode:       issuedAccessCode,
	}
	handler, mock := newInitializePaymentHandler(t, paystack)

	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingAttemptInserted(mock, 11, payableTotal(25000, paymentChargePercent()), 25000, chargeOn(25000, paymentChargePercent()))

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))
	if rec.Code != http.StatusOK {
		t.Fatalf("Pay Now was answered %d, want %d: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}

	var response struct {
		AccessCode string `json:"access_code"`
		Email      string `json:"email"`
		PublicKey  string `json:"public_key"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("the initialize response is not valid JSON: %v (%s)", err, rec.Body.String())
	}

	if response.AccessCode != issuedAccessCode {
		t.Errorf("access_code = %q, want the code Paystack issued (%q). The page opens the "+
			"popup with resumeTransaction on this value; anything else opens the wrong "+
			"transaction or none at all.", response.AccessCode, issuedAccessCode)
	}
	if response.Email != "ada@example.com" {
		t.Errorf("email = %q, want the student's own email", response.Email)
	}
	// The public key is the one key that IS meant to be published. It is
	// returned because the page may need it; the popup itself is opened on the
	// access code, which is what keeps the amount authoritative.
	if !strings.HasPrefix(response.PublicKey, "pk_test_") {
		t.Errorf("public_key = %q, want the configured public key", response.PublicKey)
	}
}
