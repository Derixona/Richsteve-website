package services

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The fee/charge split (Option A) is a request-shape contract with Paystack:
// the charge portion must travel as transaction_charge to the charge
// subaccount, with the subaccount bearing Paystack's fee, and a plain
// transaction must carry none of the split fields at all. These tests point
// the real client at a local server (paystackBaseURL is a variable for
// exactly this) and assert on the exact JSON that would be sent.

func captureInitialize(t *testing.T, call func(svc *PaystackService) (string, string, error)) map[string]interface{} {
	t.Helper()

	var body map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("decode request body %q: %v", raw, err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":true,"message":"Authorization URL created","data":{"authorization_url":"https://checkout.paystack.com/x","access_code":"code-x","reference":"ref-x"}}`))
	}))
	defer server.Close()

	original := paystackBaseURL
	paystackBaseURL = server.URL
	t.Cleanup(func() { paystackBaseURL = original })
	t.Setenv("PAYSTACK_SECRET_KEY", "sk_test_capture_only")

	svc := NewPaystackService()
	url, code, err := call(svc)
	if err != nil {
		t.Fatalf("initialize: %v", err)
	}
	if url == "" || code == "" {
		t.Fatalf("initialize returned url=%q code=%q, want both", url, code)
	}
	return body
}

func TestInitializeTransactionSendsNoSplitFieldsByDefault(t *testing.T) {
	body := captureInitialize(t, func(svc *PaystackService) (string, string, error) {
		return svc.InitializeTransaction("ada@example.com", 2562500, "RCCU-1", "https://school.example/student/payment", nil)
	})

	for _, field := range []string{"subaccount", "transaction_charge", "bearer"} {
		if _, present := body[field]; present {
			t.Errorf("plain initialize sent %q=%v; split fields must be omitted entirely when no split is configured", field, body[field])
		}
	}
	if body["amount"] != float64(2562500) {
		t.Errorf("amount = %v, want 2562500 (the total is unchanged by splitting)", body["amount"])
	}
}

func TestInitializeTransactionWithSplitSendsChargeToSubaccountAsBearer(t *testing.T) {
	// ₦25,625 total = ₦25,000 fee + ₦625 charge (2.5%). The charge is
	// 62,500 kobo and must settle to the charge subaccount, which bears
	// Paystack's processing fee so the ₦25,000 main fee arrives intact.
	body := captureInitialize(t, func(svc *PaystackService) (string, string, error) {
		return svc.InitializeTransactionWithSplit("ada@example.com", 2562500, "RCCU-1", "https://school.example/student/payment", nil, "ACCT_charge_test", 62500)
	})

	if body["subaccount"] != "ACCT_charge_test" {
		t.Errorf("subaccount = %v, want ACCT_charge_test", body["subaccount"])
	}
	if body["transaction_charge"] != float64(62500) {
		t.Errorf("transaction_charge = %v, want 62500 kobo (the ₦625 school charge)", body["transaction_charge"])
	}
	if body["bearer"] != "subaccount" {
		t.Errorf("bearer = %v, want \"subaccount\" so Paystack's fee is deducted from the charge share, not the main fee", body["bearer"])
	}
	if body["amount"] != float64(2562500) {
		t.Errorf("amount = %v, want the unchanged total 2562500", body["amount"])
	}
}

func TestInitializeTransactionWithSplitFallsBackToPlainWithoutASubaccountOrCharge(t *testing.T) {
	cases := []struct {
		name       string
		subaccount string
		chargeKobo int64
	}{
		{"no subaccount configured", "", 62500},
		{"zero charge", "ACCT_charge_test", 0},
		{"charge covering the whole total", "ACCT_charge_test", 2562500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := captureInitialize(t, func(svc *PaystackService) (string, string, error) {
				return svc.InitializeTransactionWithSplit("ada@example.com", 2562500, "RCCU-1", "", nil, tc.subaccount, tc.chargeKobo)
			})
			if _, present := body["subaccount"]; present {
				t.Errorf("sent subaccount=%v; an empty subaccount, a zero charge, or a charge covering the whole total must initialize unsplit", body["subaccount"])
			}
		})
	}
}
