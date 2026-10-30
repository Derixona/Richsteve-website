package handlers

import (
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"net/http/httptest"
	"school-backend/middleware"
	"testing"
)

func TestOutstandingFeesRefusesIncompletePaymentTotals(t *testing.T) {
	for _, failAt := range []string{"approved", "pending"} {
		t.Run(failAt, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectQuery("FROM students").WithArgs("11").WillReturnRows(sqlmock.NewRows([]string{"id", "class"}).AddRow(11, "Primary 1"))
			mock.ExpectQuery("FROM academic_sessions").WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(1, "2026/2027"))
			mock.ExpectQuery("FROM terms").WithArgs(1).WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(2, "First Term"))
			mock.ExpectQuery("FROM fee_structures").WithArgs("Primary 1", 1, 2).WillReturnRows(sqlmock.NewRows([]string{"fee_type", "amount"}).AddRow("Tuition", 20000))
			approved := mock.ExpectQuery("FROM payments .*approval_status = 'approved'").WithArgs(11, 1, 2, "Tuition")
			if failAt == "approved" {
				approved.WillReturnError(errors.New("database unavailable"))
			} else {
				approved.WillReturnRows(sqlmock.NewRows([]string{"sum"}).AddRow(10000))
				mock.ExpectQuery("FROM payments .*approval_status = 'pending'").WithArgs(11, 1, 2, "Tuition").WillReturnError(errors.New("database unavailable"))
			}
			r := middleware.WithIdentity(httptest.NewRequest("GET", "/payment/outstanding", nil), "11", "student")
			w := httptest.NewRecorder()
			(&PaymentHandler{DB: db}).GetOutstandingFees(w, r)
			if w.Code != 500 {
				t.Fatalf("got %d, want 500 rather than a fabricated balance", w.Code)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
