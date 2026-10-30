package services

import (
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"testing"
)

func TestCompletionCountsOnlyCurrentActiveStudents(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT name FROM classes").WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("Primary 1"))
	mock.ExpectQuery("SELECT name FROM academic_sessions").WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("2026/2027"))
	mock.ExpectQuery("SELECT name FROM terms").WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("First Term"))
	mock.ExpectQuery("FROM subjects s").WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("Math"))
	mock.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery(`SELECT COUNT\(DISTINCT r.student_id\).*JOIN students s ON s.id = r.student_id.*s.class = \$1 AND s.status = 'active'`).WithArgs("Primary 1", "2026/2027", "First Term", "Math").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	complete, _, _, err := NewResultService(db).ValidateResultCompletion(1, 2, 3)
	if err != nil || complete {
		t.Fatalf("completion = %v, %v", complete, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCompletionRejectsTruncatedSubjectRead(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT name FROM classes").WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("Primary 1"))
	mock.ExpectQuery("SELECT name FROM academic_sessions").WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("2026/2027"))
	mock.ExpectQuery("SELECT name FROM terms").WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("First Term"))
	failure := errors.New("interrupted subject stream")
	mock.ExpectQuery("FROM subjects s").WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("Math").AddRow("English").RowError(1, failure))
	complete, _, _, err := NewResultService(db).ValidateResultCompletion(1, 2, 3)
	if complete || !errors.Is(err, failure) {
		t.Fatalf("completion = %v, %v", complete, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
