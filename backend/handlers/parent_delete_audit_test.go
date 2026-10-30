package handlers

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
	"school-backend/middleware"
)

func TestParentDeletionRollsBackWhenSessionRevocationFails(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM parents WHERE id").WithArgs("7").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM sessions WHERE user_id = \\$1 AND role = 'parent'").WithArgs("7").WillReturnError(errors.New("database unavailable"))
	mock.ExpectRollback()
	r := mux.SetURLVars(httptest.NewRequest("DELETE", "/parent/7", nil), map[string]string{"id": "7"})
	r = middleware.WithIdentity(r, "admin", "admin")
	w := httptest.NewRecorder()
	(&ParentHandler{DB: db}).DeleteParent(w, r)
	if w.Code != 500 {
		t.Fatalf("status = %d, want 500", w.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
