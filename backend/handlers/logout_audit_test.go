package handlers

import (
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"net/http"
	"net/http/httptest"
	"school-backend/helpers"
	"testing"
)

func TestLogoutReportsRevocationFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	helpers.SetSessionDB(db)
	defer helpers.SetSessionDB(nil)
	mock.ExpectExec("DELETE FROM sessions").WithArgs("audit-token").WillReturnError(errors.New("database unavailable"))
	req := httptest.NewRequest("POST", "/logout", nil)
	req.AddCookie(&http.Cookie{Name: "auth_token", Value: "audit-token"})
	rec := httptest.NewRecorder()
	(&AuthHandler{DB: db}).Logout(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", rec.Code)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("cookie cleared despite failed server revocation")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
