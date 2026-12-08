package services

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// TestPublishResultsRefusesIncompleteClassAndRollsBack covers the refusal path
// of PublishResults after it moved onto its own transaction. Validation now
// reads through the transaction (see resultQuerier), so a missing score must
// stop the publish BEFORE the publication row or any is_published flag is
// written, and the transaction must be rolled back rather than left open.
//
// The sqlmock expectations are ordered: the two COUNT queries are told apart
// by position -- the class roster is counted first, then each subject's
// results. The result count is deliberately lower than the roster count.
func TestPublishResultsRefusesIncompleteClassAndRollsBack(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	svc := NewResultService(db)

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT name FROM classes").
		WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("Primary 1"))
	mock.ExpectQuery("SELECT name FROM academic_sessions").
		WithArgs(2).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("2026/2027"))
	mock.ExpectQuery("SELECT name FROM terms").
		WithArgs(3).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("First Term"))
	mock.ExpectQuery("FROM result_workflow_subjects").
		WithArgs(1, 2, 3).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("Mathematics"))
	mock.ExpectQuery("SELECT COUNT").
		WithArgs(1, 2, 3).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2)) // two active students
	mock.ExpectQuery("SELECT COUNT").
		WithArgs("Primary 1", "2026/2027", "First Term", "Mathematics", 1, 2, 3).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1)) // one score entered
	mock.ExpectRollback()

	err = svc.PublishResults(1, 2, 3, "admin-1")
	if !errors.Is(err, ErrResultsIncomplete) {
		t.Fatalf("PublishResults() error = %v, want ErrResultsIncomplete", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v -- an incomplete class must not be "+
			"published, and the transaction must be rolled back", err)
	}
}
