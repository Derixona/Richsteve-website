package services

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func withStubPaystackTransport(t *testing.T, rt http.RoundTripper) {
	t.Helper()
	orig := paystackHTTPClient.Transport
	paystackHTTPClient.Transport = rt
	t.Cleanup(func() { paystackHTTPClient.Transport = orig })
}

func TestPaystackService_InitErrorClassification(t *testing.T) {
	t.Setenv("PAYSTACK_SECRET_KEY", "sk_test_stub_only")
	svc := NewPaystackService()

	t.Run("4xx JSON status false is confirmed rejection", func(t *testing.T) {
		withStubPaystackTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusBadRequest,
				Body:       io.NopCloser(strings.NewReader(`{"status":false,"message":"Duplicate Transaction Reference"}`)),
			}, nil
		}))

		_, _, err := svc.InitializeTransaction("ada@example.com", 2500000, "REF-1", "https://richsteve.example/student/payment", nil)
		if err == nil {
			t.Fatal("expected error on 400 rejection")
		}
		if !IsConfirmedPaystackInitRejection(err) {
			t.Fatalf("IsConfirmedPaystackInitRejection = false, want true (err=%v)", err)
		}
	})

	t.Run("network timeout error is uncertain", func(t *testing.T) {
		withStubPaystackTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, errors.New("i/o timeout")
		}))

		_, _, err := svc.InitializeTransaction("ada@example.com", 2500000, "REF-2", "https://richsteve.example/student/payment", nil)
		if err == nil {
			t.Fatal("expected error on network timeout")
		}
		if IsConfirmedPaystackInitRejection(err) {
			t.Fatalf("network timeout must NOT be classified as confirmed rejection (err=%v)", err)
		}
	})

	t.Run("HTTP 502 HTML gateway response is uncertain", func(t *testing.T) {
		withStubPaystackTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusBadGateway,
				Body:       io.NopCloser(strings.NewReader(`<html>502 Bad Gateway</html>`)),
			}, nil
		}))

		_, _, err := svc.InitializeTransaction("ada@example.com", 2500000, "REF-3", "https://richsteve.example/student/payment", nil)
		if err == nil {
			t.Fatal("expected error on 502 gateway response")
		}
		if IsConfirmedPaystackInitRejection(err) {
			t.Fatalf("HTTP 502 must NOT be classified as confirmed rejection (err=%v)", err)
		}
	})
}

func TestPaystackService_VerifyErrorClassification(t *testing.T) {
	t.Setenv("PAYSTACK_SECRET_KEY", "sk_test_stub_only")
	svc := NewPaystackService()

	t.Run("404 transaction reference not found", func(t *testing.T) {
		withStubPaystackTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(strings.NewReader(`{"status":false,"message":"Transaction reference not found"}`)),
			}, nil
		}))

		_, _, _, _, err := svc.VerifyTransaction("REF-MISSING")
		if !IsPaystackReferenceNotFound(err) {
			t.Fatalf("IsPaystackReferenceNotFound = false, want true (err=%v)", err)
		}
	})

	t.Run("500 internal error is not reference not found", func(t *testing.T) {
		withStubPaystackTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusInternalServerError,
				Body:       io.NopCloser(strings.NewReader(`{"status":false,"message":"upstream failure"}`)),
			}, nil
		}))

		_, _, _, _, err := svc.VerifyTransaction("REF-ERR")
		if err == nil {
			t.Fatal("expected error on HTTP 500")
		}
		if IsPaystackReferenceNotFound(err) {
			t.Fatalf("HTTP 500 must NOT be classified as ReferenceNotFound (err=%v)", err)
		}
	})
}

func TestPaystackService_ReadOnlyRefundAndDisputeVerification(t *testing.T) {
	t.Setenv("PAYSTACK_SECRET_KEY", "sk_test_stub_only")

	t.Run("FetchRefundByID uses GET and computes SHA-256 payload hash", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/refund/901" {
				t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
			}
			if r.Header.Get("Authorization") != "Bearer sk_test_stub_only" {
				t.Fatalf("missing bearer auth header")
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":true,"message":"Refund retrieved","data":{"id":901,"reference":"rf_901","transaction":{"id":11,"reference":"RCCU-11"},"amount":5200000,"currency":"NGN","status":"processed","refunded_at":null}}`))
		}))
		defer srv.Close()

		svc := NewPaystackServiceWithBaseURL(srv.URL)
		v, err := svc.FetchRefundByID(901)
		if err != nil {
			t.Fatalf("FetchRefundByID: %v", err)
		}
		if v.ProviderRefundID != 901 || v.ProviderRefundRef != "rf_901" || v.TransactionReference != "RCCU-11" ||
			v.Status != "processed" || v.AmountKobo != 5200000 || v.Currency != "NGN" ||
			v.VerificationSource != "paystack_refund_fetch" || len(v.PayloadHash) != 64 {
			t.Fatalf("unexpected refund verification: %+v", v)
		}
	})

	t.Run("FindRefundByReference parses list response with fallback reference", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/refund" || r.URL.Query().Get("reference") != "RCCU-12" {
				t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":true,"message":"Refunds retrieved","data":[{"id":777,"transaction":123,"transaction_reference":"RCCU-12","amount":2500000,"currency":"ngn","status":"processed"}]}`))
		}))
		defer srv.Close()

		svc := NewPaystackServiceWithBaseURL(srv.URL)
		list, err := svc.FindRefundByReference("RCCU-12")
		if err != nil {
			t.Fatalf("FindRefundByReference: %v", err)
		}
		if len(list) != 1 || list[0].ProviderRefundID != 777 || list[0].ProviderRefundRef != "paystack-refund-777" ||
			list[0].Currency != "NGN" || list[0].VerificationSource != "paystack_refund_list" {
			t.Fatalf("unexpected FindRefundByReference result: %+v", list)
		}
	})

	t.Run("FetchDisputeByID handles nullable Paystack fields safely", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/dispute/5544" {
				t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":true,"message":"Dispute retrieved","data":{"id":5544,"status":"awaiting-merchant-feedback","resolution":null,"category":"chargeback","domain":"test","refund_amount":null,"currency":null,"due_at":null,"resolved_at":null,"bin":null,"last4":null,"refund_transaction":null,"messages":null,"transaction":{"id":99,"reference":"RCCU-DISP-1","amount":5200000,"currency":"NGN"}}}`))
		}))
		defer srv.Close()

		svc := NewPaystackServiceWithBaseURL(srv.URL)
		d, err := svc.FetchDisputeByID("5544")
		if err != nil {
			t.Fatalf("FetchDisputeByID: %v", err)
		}
		if d.ProviderDisputeRef != "5544" || d.DisputeID != 5544 || d.TransactionReference != "RCCU-DISP-1" ||
			d.RefundAmountKobo != 5200000 || d.Currency != "NGN" || d.VerificationSource != "paystack_dispute_fetch" ||
			len(d.PayloadHash) != 64 {
			t.Fatalf("unexpected dispute verification: %+v", d)
		}
	})
}
