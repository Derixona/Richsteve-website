package handlers

import (
	"context"
	"school-backend/models"
	"testing"
)

func TestInProgressPaymentCanLaterSettle(t *testing.T) {
	for _, status := range []string{"pending", "ongoing", "processing", "queued"} {
		t.Run(status, func(t *testing.T) {
			provider := &stubPaystack{status: status, raw: `{}`}
			handler, mock := newWebhookTestHandler(t, provider)
			payment := models.Payment{ID: testPaymentID, AmountPaid: testAmountNaira, PaymentReference: testReference, PaymentStatus: models.PaymentStatusPending}
			expectReconcileUpdate(mock, "pending", false, `{}`)
			got, err := handler.reconcilePayment(context.Background(), payment)
			if err != nil || got != "pending" {
				t.Fatalf("in progress = %q, %v", got, err)
			}
			payment.PaymentStatus = got
			provider.status, provider.amount, provider.currency = "success", int64(testAmountNaira*100), "NGN"
			expectReconcileUpdate(mock, "success", true, `{}`)
			got, err = handler.reconcilePayment(context.Background(), payment)
			if err != nil || got != "success" || provider.verifyCalls != 2 {
				t.Fatalf("later settlement = %q, %v, calls=%d", got, err, provider.verifyCalls)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUnknownPaymentStatusDoesNotWrite(t *testing.T) {
	handler, mock := newWebhookTestHandler(t, &stubPaystack{status: "unexpected"})
	_, err := handler.reconcilePayment(context.Background(), models.Payment{PaymentStatus: "pending"})
	if err == nil {
		t.Fatal("unknown status accepted")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
