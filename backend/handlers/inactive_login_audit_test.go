package handlers

import (
	"github.com/DATA-DOG/go-sqlmock"
	"net/http"
	"school-backend/helpers"
	"testing"
)

func TestInactiveStudentCannotLogin(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hash, err := helpers.HashPassword("audit-password")
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery("FROM students WHERE").WithArgs("inactive@example.invalid").WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "password_hashed", "role", "status"}).AddRow(1, "Audit Student", hash, "student", "inactive"))
	identity, rejection := (&AuthHandler{DB: db}).matchStudentAccount("inactive@example.invalid", "audit-password")
	if identity != nil || rejection == nil || rejection.status != http.StatusForbidden {
		t.Fatal("inactive account admitted")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
