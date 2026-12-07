package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The handler half of the fee/charge split (Option A): with
// PAYSTACK_CHARGE_SUBACCOUNT configured and a school charge on the
// transaction, InitializePayment must initialize through the split entry
// point with the charge expressed in kobo, and must say so in its response.
// Without the subaccount configured it must initialize exactly as before.

// splitStubPaystack wraps the shared stub and adds the split capability,
// recording what the handler asked for.
type splitStubPaystack struct {
	*stubPaystack
	splitCalls      int
	splitSubaccount string
	splitChargeKobo int64
	splitAmountKobo int64
}

func (s *splitStubPaystack) InitializeTransactionWithSplit(email string, amountKobo int64, reference string, callbackURL string, metadata map[string]interface{}, subaccount string, chargeKobo int64) (string, string, error) {
	s.splitCalls++
	s.splitSubaccount = subaccount
	s.splitChargeKobo = chargeKobo
	s.splitAmountKobo = amountKobo
	code := s.accessCode
	if code == "" {
		code = "test-access-code"
	}
	return s.authorizationURL, code, s.initErr
}

func TestInitializePaymentSplitsTheChargeWhenASubaccountIsConfigured(t *testing.T) {
	t.Setenv("PAYSTACK_CHARGE_SUBACCOUNT", "ACCT_charge_test")
	t.Setenv("PAYMENT_CHARGE_PERCENT", "2.5")

	stub := &splitStubPaystack{stubPaystack: &stubPaystack{authorizationURL: "https://checkout.paystack.com/split"}}
	handler, mock := newInitializePaymentHandler(t, stub)

	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	// Total ₦25,625 = fee ₦25,000 + charge ₦625 (2.5%).
	expectPendingAttemptInserted(mock, 11, 25625, 25000, 625)

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))
	if rec.Code != http.StatusOK {
		t.Fatalf("InitializePayment returned %d, want 200: %s", rec.Code, rec.Body.String())
	}

	if stub.splitCalls != 1 {
		t.Fatalf("split initialize called %d times, want 1", stub.splitCalls)
	}
	if stub.initCalls != 0 {
		t.Errorf("plain initialize called %d times; with a split configured the charge must not travel unsplit", stub.initCalls)
	}
	if stub.splitSubaccount != "ACCT_charge_test" {
		t.Errorf("subaccount = %q, want ACCT_charge_test (from PAYSTACK_CHARGE_SUBACCOUNT)", stub.splitSubaccount)
	}
	if stub.splitChargeKobo != 62500 {
		t.Errorf("charge sent to subaccount = %d kobo, want 62500 (₦625 at 2.5%% of ₦25,000)", stub.splitChargeKobo)
	}
	if stub.splitAmountKobo != 2562500 {
		t.Errorf("total sent to Paystack = %d kobo, want 2562500", stub.splitAmountKobo)
	}

	var res map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if res["paystack_split_applied"] != true {
		t.Errorf("paystack_split_applied = %v, want true", res["paystack_split_applied"])
	}
}

func TestInitializePaymentStaysUnsplitWithoutASubaccount(t *testing.T) {
	t.Setenv("PAYSTACK_CHARGE_SUBACCOUNT", "")
	t.Setenv("PAYMENT_CHARGE_PERCENT", "2.5")

	stub := &splitStubPaystack{stubPaystack: &stubPaystack{authorizationURL: "https://checkout.paystack.com/plain"}}
	handler, mock := newInitializePaymentHandler(t, stub)

	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	expectPendingAttemptInserted(mock, 11, 25625, 25000, 625)

	rec := httptest.NewRecorder()
	handler.InitializePayment(rec, payNowRequest(t, "11"))
	if rec.Code != http.StatusOK {
		t.Fatalf("InitializePayment returned %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if stub.splitCalls != 0 || stub.initCalls != 1 {
		t.Errorf("splitCalls=%d initCalls=%d, want 0 and 1 (plain initialize, as before)", stub.splitCalls, stub.initCalls)
	}

	var res map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if res["paystack_split_applied"] != false {
		t.Errorf("paystack_split_applied = %v, want false with no subaccount configured", res["paystack_split_applied"])
	}
}
