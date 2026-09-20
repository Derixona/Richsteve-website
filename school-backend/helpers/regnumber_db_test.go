package helpers

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// This file runs the LOWEST-AVAILABLE scenarios against a real PostgreSQL
// server, because that is the only thing that can show what the allocator
// statement actually returns. A Go model of the query, or a mock that returns a
// canned row, would agree with itself while proving nothing about the register.
//
// It is OPT-IN and skips by default. Set REGNUMBER_TEST_DATABASE_URL to a
// THROWAWAY database -- a scratch Neon branch, or a local Postgres:
//
//	REGNUMBER_TEST_DATABASE_URL='postgres://user:pass@host/db?sslmode=require' \
//	    go test ./helpers/ -run TestLowestAvailableScenarios -v
//
// It is deliberately NOT wired to DATABASE_URL. This test creates and drops a
// real table, and pointing it at the school's live database by accident is a
// failure mode worth designing out. It never touches `students` or `teachers`.
func scratchDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := strings.TrimSpace(os.Getenv("REGNUMBER_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("set REGNUMBER_TEST_DATABASE_URL to a throwaway database to run the allocator scenarios")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open scratch database: %v", err)
	}
	// Bounded, so the concurrency case cannot exhaust a pooled server's
	// connection limit -- Neon's pooler included.
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(2)
	if err := db.Ping(); err != nil {
		db.Close()
		t.Fatalf("NOT VERIFIED - scratch database unavailable: %v", err)
	}
	// Closed via t.Cleanup rather than a defer in the test: t.Cleanup runs LIFO,
	// so registering this FIRST means it runs LAST -- after every scratch table's
	// own cleanup has dropped it. Closing the pool in a defer would shut the
	// database out from under those drops and leave the tables behind.
	t.Cleanup(func() { db.Close() })
	return db
}

// scratchRegister is a stand-in for one register's storage: a column of numbers
// with the same UNIQUE guarantee the real tables carry. That constraint is not
// decoration -- it is the mechanism the concurrency test depends on, so the
// scratch table has to reproduce it faithfully.
type scratchRegister struct {
	t       *testing.T
	db      *sql.DB
	table   string
	sources string
}

func newScratchRegister(t *testing.T, db *sql.DB, name string) *scratchRegister {
	t.Helper()

	// A per-run name so a crashed previous run cannot collide with this one, and
	// so a leftover table is obviously a test artifact.
	table := fmt.Sprintf("regnumber_scratch_%s_%d", name, time.Now().UnixNano())
	if _, err := db.Exec(fmt.Sprintf(
		`CREATE TABLE %s (number TEXT NOT NULL UNIQUE)`, table)); err != nil {
		t.Fatalf("create scratch table %s: %v", table, err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(fmt.Sprintf(`DROP TABLE IF EXISTS %s`, table)); err != nil {
			t.Errorf("dropping scratch table %s: %v", table, err)
		}
	})

	return &scratchRegister{
		t:       t,
		db:      db,
		table:   table,
		sources: fmt.Sprintf(`SELECT number FROM %s`, table),
	}
}

// set replaces the register's contents with exactly these numbers.
func (r *scratchRegister) set(numbers ...string) {
	r.t.Helper()
	if _, err := r.db.Exec(fmt.Sprintf(`DELETE FROM %s`, r.table)); err != nil {
		r.t.Fatalf("clear %s: %v", r.table, err)
	}
	for _, n := range numbers {
		r.insert(n)
	}
}

func (r *scratchRegister) insert(number string) {
	r.t.Helper()
	if _, err := r.db.Exec(fmt.Sprintf(`INSERT INTO %s (number) VALUES ($1)`, r.table), number); err != nil {
		r.t.Fatalf("insert %q into %s: %v", number, r.table, err)
	}
}

// next runs the real allocator over this register and renders the number.
func (r *scratchRegister) next(year int, format func(int, int) string, pattern func(int) string) (string, error) {
	n, err := lowestAvailableNumber(r.db, r.sources, pattern(year))
	if err != nil {
		return "", err
	}
	return format(year, n), nil
}

// TestLowestAvailableScenarios walks the allocation cases the register has to get
// right. Both registers are run through the same cases because they are issued by
// the same statement -- a divergence between them is exactly the bug this design
// rules out.
func TestLowestAvailableScenarios(t *testing.T) {
	db := scratchDB(t)

	year := time.Now().Year()

	registers := []struct {
		name    string
		format  func(int, int) string
		pattern func(int) string
		// The literal first number of the year, so the expected strings are
		// written out rather than derived from the code under test.
		first string
	}{
		{"employee", formatEmployeeNumber, employeeNumberPattern, fmt.Sprintf("EMP-%d-00001", year)},
		{"student", formatRegNumber, regNumberPattern, fmt.Sprintf("RCCU/%d/00001", year)},
	}

	for _, reg := range registers {
		t.Run(reg.name, func(t *testing.T) {
			r := newScratchRegister(t, db, reg.name)

			// CASE 1. Nothing on file: the year starts at 1.
			r.set()
			assertNext(t, r, year, reg.format, reg.pattern, reg.first)

			// CASE 2. One number held: the next one follows it.
			r.set(reg.first)
			assertNext(t, r, year, reg.format, reg.pattern,
				strings.Replace(reg.first, "00001", "00002", 1))

			// CASE 3. A hole is filled rather than skipped. This is the case the
			// old counter got wrong: it returned 4 here.
			r.set(
				reg.first,
				strings.Replace(reg.first, "00001", "00003", 1),
			)
			assertNext(t, r, year, reg.format, reg.pattern,
				strings.Replace(reg.first, "00001", "00002", 1))

			// CASE 4. The number of a deleted record is reissued.
			r.set(
				reg.first,
				strings.Replace(reg.first, "00001", "00002", 1),
				strings.Replace(reg.first, "00001", "00003", 1),
			)
			r.set(
				reg.first,
				strings.Replace(reg.first, "00001", "00003", 1),
			) // 00002 deleted
			assertNext(t, r, year, reg.format, reg.pattern,
				strings.Replace(reg.first, "00001", "00002", 1))

			// CASE 5. Removing every record returns the register to 1.
			r.set()
			assertNext(t, r, year, reg.format, reg.pattern, reg.first)

			// CASE 6. The lowest hole, not the highest value plus one.
			r.set(
				reg.first,
				strings.Replace(reg.first, "00001", "00002", 1),
				strings.Replace(reg.first, "00001", "00004", 1),
				strings.Replace(reg.first, "00001", "00005", 1),
			)
			assertNext(t, r, year, reg.format, reg.pattern,
				strings.Replace(reg.first, "00001", "00003", 1))
		})
	}
}

func assertNext(t *testing.T, r *scratchRegister, year int, format func(int, int) string, pattern func(int) string, want string) {
	t.Helper()
	got, err := r.next(year, format, pattern)
	if err != nil {
		t.Fatalf("allocating with contents %v: %v", r.contents(), err)
	}
	if got != want {
		t.Errorf("with %v on file the allocator returned %q, want %q", r.contents(), got, want)
	}
}

func (r *scratchRegister) contents() []string {
	rows, err := r.db.Query(fmt.Sprintf(`SELECT number FROM %s ORDER BY number`, r.table))
	if err != nil {
		return []string{fmt.Sprintf("<read failed: %v>", err)}
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return []string{fmt.Sprintf("<scan failed: %v>", err)}
		}
		out = append(out, s)
	}
	// The same treatment the two branches above get. Without this a read that
	// failed part way through returned a SHORT list, which an assertion about
	// the allocated numbers would compare against as though it were the whole
	// table.
	if err := rows.Err(); err != nil {
		return []string{fmt.Sprintf("<iteration failed: %v>", err)}
	}
	return out
}

// TestAllocatorIgnoresOtherYearsAndMalformedValues proves the anchoring: a value
// from another year, or one that is not a clean number, must not be counted as
// taken -- and, just as importantly, must not abort the statement by reaching the
// INTEGER cast.
func TestAllocatorIgnoresOtherYearsAndMalformedValues(t *testing.T) {
	db := scratchDB(t)

	year := time.Now().Year()
	r := newScratchRegister(t, db, "anchoring")

	r.set(
		fmt.Sprintf("EMP-%d-00001", year),
		fmt.Sprintf("EMP-%d-00001", year-1), // a previous year's register
		fmt.Sprintf("EMP-%d-00001", year+1), // a future year's register
		"EMP-2026-0000A",                    // not an integer
		"EMP-2026-",                         // no digits at all
		"EMP-20261-00002",                   // different year shape
		"RC-0001",                           // a legacy format from before either register
		"",                                  // empty
	)
	got, err := r.next(year, formatEmployeeNumber, employeeNumberPattern)
	if err != nil {
		t.Fatalf("allocation aborted on malformed input: %v", err)
	}
	if want := fmt.Sprintf("EMP-%d-00002", year); got != want {
		t.Errorf("allocator returned %q, want %q -- only this year's own numbers may count as taken", got, want)
	}
}

// TestAllocatorGrowsPastFiveDigits covers the boundary where the number stops
// being five digits. Truncating or wrapping would mint a number that already
// exists, so the number must grow instead.
func TestAllocatorGrowsPastFiveDigits(t *testing.T) {
	db := scratchDB(t)

	year := time.Now().Year()
	r := newScratchRegister(t, db, "wide")

	full := make([]string, 0, 99999)
	for i := 1; i <= 99999; i++ {
		full = append(full, fmt.Sprintf("EMP-%d-%05d", year, i))
	}
	// One statement rather than 99,999 inserts.
	if _, err := db.Exec(fmt.Sprintf(`DELETE FROM %s`, r.table)); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if _, err := db.Exec(fmt.Sprintf(
		`INSERT INTO %s (number) SELECT $1 || lpad(g::text, 5, '0') FROM generate_series(1, 99999) g`,
		r.table), fmt.Sprintf("EMP-%d-", year)); err != nil {
		t.Fatalf("seed full register: %v", err)
	}

	got, err := r.next(year, formatEmployeeNumber, employeeNumberPattern)
	if err != nil {
		t.Fatalf("allocation at the five-digit boundary: %v", err)
	}
	if want := fmt.Sprintf("EMP-%d-100000", year); got != want {
		t.Errorf("allocator returned %q, want %q", got, want)
	}
}

// TestConcurrentAllocationsCannotShareANumber is the concurrency requirement,
// run against a real server.
//
// It reproduces the shape of the real registration path rather than inventing
// one: several callers ask for the lowest free number at the same instant, each
// tries to INSERT it, and the loser of the race retries exactly as
// TeacherHandler.RegisterTeachers does. The unique constraint on the scratch
// table is the same guard teachers.employee_number carries, and it is what makes
// the retry loop a real fix rather than a hopeful one -- if the constraint were
// missing, this test would report duplicate numbers rather than passing.
func TestConcurrentAllocationsCannotShareANumber(t *testing.T) {
	db := scratchDB(t)

	const callers = 8
	year := time.Now().Year()
	r := newScratchRegister(t, db, "race")

	start := make(chan struct{})
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		granted  []string
		failures []error
	)

	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start // release them together, so they really do overlap

			// Mirrors the handler's loop: ask, try, and on a unique violation ask
			// again. The winner's number is on file by then, so the next call
			// returns a different one.
			const maxAttempts = 10
			var number string
			var err error
			for attempt := 0; attempt < maxAttempts; attempt++ {
				number, err = r.next(year, formatEmployeeNumber, employeeNumberPattern)
				if err != nil {
					break
				}
				_, err = db.Exec(fmt.Sprintf(`INSERT INTO %s (number) VALUES ($1)`, r.table), number)
				if err == nil {
					break
				}
				if !isUniqueViolationErr(err) {
					break
				}
			}

			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures = append(failures, err)
				return
			}
			granted = append(granted, number)
		}()
	}
	close(start)
	wg.Wait()

	if len(failures) > 0 {
		t.Fatalf("%d of %d concurrent registrations failed: %v", len(failures), callers, failures[0])
	}
	if len(granted) != callers {
		t.Fatalf("granted %d numbers to %d callers: %v", len(granted), callers, granted)
	}

	seen := map[string]bool{}
	for _, n := range granted {
		if seen[n] {
			t.Errorf("two concurrent registrations were both given %s", n)
		}
		seen[n] = true
	}

	// The database is the final authority, so read back what actually persisted.
	want := map[string]bool{}
	for i := 1; i <= callers; i++ {
		want[fmt.Sprintf("EMP-%d-%05d", year, i)] = true
	}
	stored := r.contents()
	if len(stored) != callers {
		t.Fatalf("%d rows stored, want %d: %v", len(stored), callers, stored)
	}
	for _, n := range stored {
		if !want[n] {
			t.Errorf("stored %s, which is not one of the first %d numbers: %v", n, callers, stored)
		}
	}
}

// isUniqueViolationErr is the SQLSTATE check the handler uses, kept local so this
// test does not depend on the handlers package's unexported helper.
func isUniqueViolationErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "23505") || strings.Contains(msg, "duplicate key")
}
