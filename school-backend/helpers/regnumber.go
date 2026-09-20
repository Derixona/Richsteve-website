package helpers

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// Student registration numbers are formatted "RCCU/<year>/<5 digits>" --
// RCCU/2026/00001, RCCU/2026/00002, and so on.
//
// The number is allocated as the LOWEST AVAILABLE number for the year, not as
// the next value of a counter.
//
// The previous implementation drew from the durable Postgres sequence
// `student_reg_number_seq` (migrations/009). That sequence only ever counts up,
// so every application the office REJECTED burned a number permanently: the
// fifth student actually admitted in a year could be RCCU/2026/00037 because
// thirty-two applicants had been turned down in between. The sequence
// guaranteed uniqueness, but it left the register full of holes and made the
// number useless as a count of anything the office cares about.
//
// The year component comes from the current calendar year, exactly as it did
// before -- see regNumberYear. It is never hard-coded, and it is never read
// from the client.
const (
	regNumberPrefix = "RCCU"
	regNumberDigits = 5

	// Employee numbers are formatted "EMP-<year>-<5 digits>" -- EMP-2026-00001.
	// The format predates the allocator change below: a teacher signs in with
	// this number and it is printed on the admin's teacher list, so it is
	// reproduced exactly rather than restyled.
	employeeNumberPrefix = "EMP"
	employeeNumberDigits = 5
)

// regNumberSourcesSQL selects every stored copy of a student registration
// number, tagged by the table it lives in.
//
// These copies are the reason reusing a number has to be confined. A payment
// row, a result row, a deletion-audit row and a parent's child record are all
// keyed to a student_id, so the underlying relationship survives the student
// being removed -- but the registration number printed alongside it does not.
// If student A (RCCU/2026/00001) were deleted and student B were then issued
// A's number, every historical receipt and result slip still on file would read
// RCCU/2026/00001 and would now appear to describe B. A number is therefore
// treated as taken while it appears in ANY of these tables, not only in
// `students`.
//
// This does not stop the numbers that should be freed from being freed. An
// application the office rejects is deleted while still 'pending', and a
// pending applicant has no payments, no results and no parent record yet (see
// StudentRegistrationHandler.RejectStudent), so a rejected applicant's number
// becomes available again immediately -- which is the entire point. Only a
// number that belongs to someone who actually attended the school is held.
const regNumberSourcesSQL = `
	SELECT reg_number        AS number FROM students
	UNION ALL SELECT student_reg_number FROM payments
	UNION ALL SELECT student_reg_number FROM results
	UNION ALL SELECT student_reg_number FROM result_deletions
	UNION ALL SELECT child_reg_number   FROM parents
`

// employeeNumberSourcesSQL selects every stored copy of a teacher employee
// number. Unlike the student register this is a SINGLE table, and that is a
// checked fact rather than an assumption -- the student list above is long
// precisely because a registration number is copied into four other tables, and
// the employee register must not inherit that shape by analogy.
//
// Every other place an employee number appears reads it from `teachers` at query
// time instead of storing its own copy:
//
//   - teacher_attendance and teacher_assignments reference teachers(id), both
//     ON DELETE CASCADE, so they hold no employee number at all;
//   - results.entered_by / results.updated_by (migration 019) store the numeric
//     teachers.id, not the employee number;
//   - teacher_attendance.marked_by stores the label of whoever RECORDED the mark
//     (see attendanceMarkerLabel) -- an admin's name, never the marked
//     teacher's employee number;
//   - the admin teacher list and the teacher dashboard join to `teachers`.
//
// So when a teacher row is deleted their employee number survives nowhere, and
// reissuing it cannot attach a new teacher to a departed one's record. That is
// what makes "lowest available" safe here; it is not safe for the student
// register, which is why that one reads five tables.
//
// A test pins this list, so a future table that stores an employee number has to
// update it deliberately instead of silently making reuse unsafe.
const employeeNumberSourcesSQL = `
	SELECT employee_number AS number FROM teachers
`

// GenerateRegNumber returns the lowest unused student registration number for
// the current year.
//
// The allocation itself is lowestAvailableNumber; what is specific to the
// student register is the list of tables a number has to be absent from before
// it counts as free (regNumberSourcesSQL above), because a registration number
// is copied into payments, results, result_deletions and parents. The race
// between simultaneous registrations is closed by the UNIQUE constraint on
// students.reg_number and the retry loop at each call site
// (StudentRegistrationHandler.PublicRegisterStudent and
// StudentHandler.RegisterStudent); see lowestAvailableNumber for why that is the
// deliberate place for it.
func GenerateRegNumber(db *sql.DB) (string, error) {
	year := regNumberYear()
	pattern := regNumberPattern(year)

	next, err := lowestAvailableNumber(db, regNumberSourcesSQL, pattern)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("generate registration number: no free number found for %d", year)
		}
		return "", fmt.Errorf("generate registration number: %w", err)
	}

	return formatRegNumber(year, next), nil
}

// lowestAvailableNumber returns the lowest positive integer that no value in
// sourcesSQL currently occupies, considering only rows whose text matches
// pattern. It is the single allocation query behind BOTH registers: student and
// employee numbers are issued by the same rule, so they cannot drift apart into
// two different policies.
//
// Only numbers matching THIS year's exact shape are considered. Anchoring the
// pattern, and requiring at least one digit, keeps every historical format
// ("RC-0001", "RCCU/2026/1", a hand-edited value) out of the arithmetic
// entirely -- a stray non-numeric suffix would otherwise be cast to an integer
// and abort the whole registration.
//
// The series runs to COUNT+1, which is always enough to contain a free number:
// with K numbers in use, at most K of the first K+1 are taken. So LIMIT 1
// always finds a row, and a sql.ErrNoRows return means the database is not in
// the state this query was written for.
//
// It is a single statement, so it reads the tables once and cannot be
// interrupted half-way. It is NOT safe against two callers running at the same
// instant: both read the same tables and can both compute the same lowest free
// number. That race is closed one layer up, on purpose, by the UNIQUE constraint
// on the target column and the retry loop in which every caller embeds this
// function (see StudentRegistrationHandler.PublicRegisterStudent,
// StudentHandler.RegisterStudent and TeacherHandler.RegisterTeachers). The loser
// of the race gets a unique violation, asks again, and the second call finds the
// number the winner took already recorded, so it returns the next one.
//
// Keeping the race at the call site rather than taking a lock here is
// deliberate: a `pg_advisory_xact_lock` taken inside this function would be
// released the moment this statement's implicit transaction ended -- long
// before the caller's INSERT -- and would therefore look like protection while
// providing none.
func lowestAvailableNumber(db *sql.DB, sourcesSQL, pattern string) (int, error) {
	query := `
		WITH existing AS (
			SELECT (regexp_match(src.number, $1))[1] AS digits
			FROM (` + sourcesSQL + `) AS src(number)
			WHERE src.number ~ $1
		),
		used AS (
			SELECT DISTINCT CAST(digits AS INTEGER) AS n
			FROM existing
			WHERE digits IS NOT NULL
		)
		SELECT gs
		FROM generate_series(1, (SELECT COUNT(*) + 1 FROM used)) AS gs
		WHERE gs NOT IN (SELECT n FROM used)
		ORDER BY gs
		LIMIT 1
	`

	var next int
	if err := db.QueryRow(query, pattern).Scan(&next); err != nil {
		return 0, err
	}
	return next, nil
}

// regNumberYear is the year segment of a registration number. It is a named
// function so the tests can pin it, and so the one place the school's numbering
// year is decided is greppable.
//
// This is the calendar year, matching the behaviour of the sequence-backed
// implementation this replaced. It is not the academic session: a session
// named "2026/2027" spans two calendar years, and changing which one a number
// carries would renumber the year's intake half-way through it.
func regNumberYear() int {
	return time.Now().Year()
}

// formatRegNumber renders one registration number. It is the single place the
// school's number format is written down, so "preserve the existing format"
// stays true and a test can hold it there.
//
// The width is a minimum, not a limit: the hundred-thousandth student of a year
// renders as RCCU/2026/100000 rather than wrapping or truncating to a number
// that already exists. See regNumberPattern for why that stays safe.
func formatRegNumber(year, n int) string {
	return fmt.Sprintf("%s/%d/%0*d", regNumberPrefix, year, regNumberDigits, n)
}

// regNumberPattern is the anchored regular expression matching exactly the
// registration numbers of one year, with the numeric part captured.
//
// It is anchored at both ends and requires at least one digit, so it matches
// RCCU/2026/00001 but not RCCU/2026/1/2, not RCCU/20261/00001, and not a
// different year. That matters beyond tidiness: the captured group is CAST to
// an integer, so anything that reaches the cast has already been proven to be
// digits -- a malformed or legacy value is filtered out by the WHERE clause
// instead of aborting the statement.
//
// Six digits still match (\d+ is unbounded), which is what lets the allocator
// keep working past 99,999 students in a year.
func regNumberPattern(year int) string {
	return `^` + regexp.QuoteMeta(regNumberPrefix) + `/` + strconv.Itoa(year) + `/(\d+)$`
}

// GenerateEmployeeNumber returns the LOWEST unused employee number for the
// current year: EMP-2026-00001, EMP-2026-00002, and so on -- the same rule the
// student register uses, run through the same query.
//
// This replaces the durable Postgres sequence `teacher_employee_number_seq`
// (migrations/009) that this function used to draw from. A sequence only ever
// counts up, so a deleted teacher retired their number permanently: with
// EMP-2026-00001 and EMP-2026-00002 on file, deleting the first and hiring again
// produced EMP-2026-00003, and the register kept a hole that could never be
// filled even though nothing referred to the missing number. The number is now
// the lowest one not currently held, so EMP-2026-00001 is issued again once the
// teacher who held it is gone. Old numbers are never rewritten -- only newly
// generated ones follow the new rule.
//
// Reuse is safe here for the reason set out on employeeNumberSourcesSQL: nothing
// outside `teachers` stores an employee number, so a reissued number cannot be
// confused with a departed teacher's record. That is NOT true of the student
// register, which is why the student allocator reads five tables and this one
// reads one.
//
// The race between two simultaneous registrations is closed by the UNIQUE
// constraint on teachers.employee_number and the retry loop in
// TeacherHandler.RegisterTeachers -- see lowestAvailableNumber for why the lock
// deliberately does not live here.
func GenerateEmployeeNumber(db *sql.DB) (string, error) {
	year := employeeNumberYear()
	pattern := employeeNumberPattern(year)

	next, err := lowestAvailableNumber(db, employeeNumberSourcesSQL, pattern)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("generate employee number: no free number found for %d", year)
		}
		return "", fmt.Errorf("generate employee number: %w", err)
	}

	return formatEmployeeNumber(year, next), nil
}

// employeeNumberYear is the year segment of an employee number. It mirrors
// regNumberYear: a named function so the tests can pin it, and so the one place
// the school's numbering year is decided is greppable.
//
// It is the calendar year, for the same reason the student register uses it --
// changing which year a number carries would renumber the year's intake
// half-way through it. Employee numbers are therefore year-scoped: a new year
// starts again at 00001 without ever colliding with an older one, and the
// "lowest available" search only ever sees numbers of its own year.
func employeeNumberYear() int {
	return time.Now().Year()
}

// formatEmployeeNumber renders one employee number. It is the single place the
// employee number format is written down, so "preserve the existing format"
// stays true and a test can hold it there.
//
// The width is a minimum, not a limit: the hundred-thousandth teacher of a year
// renders as EMP-2026-100000 rather than wrapping or truncating to a number that
// already exists. See employeeNumberPattern for why that stays safe.
func formatEmployeeNumber(year, n int) string {
	return fmt.Sprintf("%s-%d-%0*d", employeeNumberPrefix, year, employeeNumberDigits, n)
}

// employeeNumberPattern is the anchored regular expression matching exactly the
// employee numbers of one year, with the numeric part captured. It is the
// employee counterpart of regNumberPattern and exists for the same reasons:
// anchored at both ends and requiring at least one digit, so the allocator can
// never mistake a different year, a legacy value or a hand-edited string for one
// of its own numbers.
func employeeNumberPattern(year int) string {
	return `^` + regexp.QuoteMeta(employeeNumberPrefix) + `-` + strconv.Itoa(year) + `-(\d+)$`
}
