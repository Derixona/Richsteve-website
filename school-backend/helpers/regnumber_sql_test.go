package helpers

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

// This file covers the Go side of number allocation: that BOTH registers issue
// the one shared allocator statement, with this year's pattern as its parameter,
// and that a failure to find a number is reported rather than papered over.
//
// What a mock cannot show is the part that matters most -- that the statement
// really returns the LOWEST FREE number, and that two simultaneous callers cannot
// both keep the same one. That is Postgres's behaviour, not Go's, so it is
// covered by the database scenarios in regnumber_db_test.go (which need a real
// server) and, for the record of this change, by the report.

// whitespaceRun collapses a statement to one line so an assertion can be a plain
// substring rather than a regex needing every parenthesis escaped -- the
// allocator is a multi-line CTE, and pinning it as one literal pattern would make
// the test unreadable and brittle without making it stronger.
var whitespaceRun = regexp.MustCompile(`\s+`)

// allocatorMatcher accepts the statement only if it contains every want
// fragment, and rejects any other statement. It is used instead of a literal
// ExpectQuery so the test can state WHICH parts of the CTE it depends on.
func allocatorMatcher(want ...string) sqlmock.QueryMatcher {
	return sqlmock.QueryMatcherFunc(func(_, actualSQL string) error {
		flat := whitespaceRun.ReplaceAllString(actualSQL, " ")
		for _, fragment := range want {
			if !strings.Contains(flat, fragment) {
				return fmt.Errorf("allocator statement is missing %q; statement was: %s", fragment, flat)
			}
		}
		return nil
	})
}

// employeeAllocatorFragments are the parts of the statement the employee register
// depends on: it must read the teachers table, it must extract the numeric suffix
// with an anchored regex, and it must pick the lowest free number from a series
// rather than take a counter's next value.
var employeeAllocatorFragments = []string{
	"SELECT employee_number AS number FROM teachers",
	"regexp_match(src.number, $1)",
	"generate_series",
	"NOT IN (SELECT n FROM used)",
}

func TestGenerateEmployeeNumberIssuesTheLowestAvailableAllocator(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(allocatorMatcher(employeeAllocatorFragments...)))
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	year := time.Now().Year()
	// The pattern must be this year's employee shape, so a number from another
	// year -- or a student's number -- can never be counted as taken.
	mock.ExpectQuery("").
		WithArgs(employeeNumberPattern(year)).
		WillReturnRows(sqlmock.NewRows([]string{"gs"}).AddRow(int64(1)))

	got, err := GenerateEmployeeNumber(db)
	if err != nil {
		t.Fatalf("GenerateEmployeeNumber: %v", err)
	}
	// The first number of a year is asserted as a literal: EMP-2026-00001.
	if want := fmt.Sprintf("EMP-%d-00001", year); got != want {
		t.Errorf("GenerateEmployeeNumber() = %q, want %q", got, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestGenerateRegNumberIssuesTheLowestAvailableAllocator(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(allocatorMatcher(
		// The student register reads all five stored copies; dropping any one of
		// them would let a number still printed on a live payment or result be
		// handed to a new student.
		"FROM students",
		"student_reg_number FROM payments",
		"student_reg_number FROM results",
		"student_reg_number FROM result_deletions",
		"child_reg_number FROM parents",
		"generate_series",
	)))
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	year := time.Now().Year()
	mock.ExpectQuery("").
		WithArgs(regNumberPattern(year)).
		WillReturnRows(sqlmock.NewRows([]string{"gs"}).AddRow(int64(2)))

	got, err := GenerateRegNumber(db)
	if err != nil {
		t.Fatalf("GenerateRegNumber: %v", err)
	}
	if want := fmt.Sprintf("RCCU/%d/00002", year); got != want {
		t.Errorf("GenerateRegNumber() = %q, want %q", got, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// TestAllocatorsReportNoFreeNumber covers the one state the statement itself
// cannot produce. The series runs to COUNT+1, so a free number always exists
// while the tables are readable; ErrNoRows therefore means the database is not
// what this query was written for, and it must surface rather than being read as
// a zero number.
func TestAllocatorsReportNoFreeNumber(t *testing.T) {
	cases := []struct {
		name string
		call func(*sql.DB) (string, error)
		want string
	}{
		{"employee", GenerateEmployeeNumber, "generate employee number: no free number found"},
		{"student", GenerateRegNumber, "generate registration number: no free number found"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock.New: %v", err)
			}
			defer db.Close()

			mock.ExpectQuery("").WillReturnError(sql.ErrNoRows)

			got, err := c.call(db)
			if err == nil {
				t.Fatalf("expected an error, got number %q", got)
			}
			if got != "" {
				t.Errorf("a failed allocation returned %q, want the empty string", got)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error = %q, want it to contain %q", err, c.want)
			}
			// The year belongs in the message: it is the detail that makes a
			// report of this actionable.
			if !strings.Contains(err.Error(), fmt.Sprint(time.Now().Year())) {
				t.Errorf("error = %q, want it to name the year", err)
			}
			// A zero number must never be mistaken for a real one.
			if strings.Contains(got, "0") {
				t.Errorf("a failed allocation produced what looks like a number: %q", got)
			}
		})
	}
}

func TestAllocatorsPropagateDatabaseErrors(t *testing.T) {
	boom := errors.New("connection reset by peer")
	cases := []struct {
		name string
		call func(*sql.DB) (string, error)
		want string
	}{
		{"employee", GenerateEmployeeNumber, "generate employee number"},
		{"student", GenerateRegNumber, "generate registration number"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock.New: %v", err)
			}
			defer db.Close()

			mock.ExpectQuery("").WillReturnError(boom)

			got, err := c.call(db)
			if err == nil {
				t.Fatalf("expected an error, got number %q", got)
			}
			if !errors.Is(err, boom) {
				t.Errorf("error = %v, want it to wrap the driver error", err)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error = %q, want it to contain %q", err, c.want)
			}
			if got != "" {
				t.Errorf("a failed allocation returned %q, want the empty string", got)
			}
		})
	}
}
