package helpers

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

// The registration-number tests cover what is pure and total: what a number
// looks like, and which existing numbers a given year's allocator is allowed to
// see.
//
// They deliberately do NOT re-implement the allocator in Go and assert that the
// model returns the expected number. The allocation is one SQL statement, and a
// Go model of it would agree with itself while proving nothing about what
// Postgres actually returns -- exactly the "the code looks correct" evidence
// this work is meant to replace. The lowest-available scenarios (empty table, a
// gap in the middle, a deleted row) are verified against a real database; see
// the SQL in the accompanying report.

func TestFormatRegNumberPreservesExistingFormat(t *testing.T) {
	// The format "RCCU/<year>/<5 digits>" predates this change and is printed on
	// cards and receipts, so it must not drift. Every case is a literal expected
	// string, not a re-derivation of the format.
	cases := []struct {
		year int
		n    int
		want string
	}{
		{2026, 1, "RCCU/2026/00001"},
		{2026, 2, "RCCU/2026/00002"},
		{2026, 42, "RCCU/2026/00042"},
		{2026, 99999, "RCCU/2026/99999"},
		// Past five digits the number grows rather than wrapping. Wrapping would
		// mint a number that already exists, and truncating would too; growing is
		// the only option that stays unique.
		{2026, 100000, "RCCU/2026/100000"},
		// The year is a parameter, never a constant.
		{2027, 1, "RCCU/2027/00001"},
		{1999, 7, "RCCU/1999/00007"},
	}
	for _, c := range cases {
		if got := formatRegNumber(c.year, c.n); got != c.want {
			t.Errorf("formatRegNumber(%d, %d) = %q, want %q", c.year, c.n, got, c.want)
		}
	}
}

func TestRegNumberPatternMatchesOnlyThatYearsExactFormat(t *testing.T) {
	pattern := regNumberPattern(2026)
	if pattern != `^RCCU/2026/(\d+)$` {
		t.Fatalf("regNumberPattern(2026) = %q, want %q", pattern, `^RCCU/2026/(\d+)$`)
	}
	re := regexp.MustCompile(pattern)

	matches := []struct {
		value  string
		digits string
	}{
		{"RCCU/2026/00001", "00001"},
		{"RCCU/2026/1", "1"},
		{"RCCU/2026/100000", "100000"},
	}
	for _, c := range matches {
		groups := re.FindStringSubmatch(c.value)
		if groups == nil {
			t.Errorf("pattern %q should match %q", pattern, c.value)
			continue
		}
		if groups[1] != c.digits {
			t.Errorf("pattern %q on %q captured %q, want %q", pattern, c.value, groups[1], c.digits)
		}
	}

	// Every one of these must be invisible to the allocator. Any of them
	// reaching the INTEGER cast would either be mis-counted as a used number or
	// abort the statement:
	//
	//   - a different year, which is a different register entirely
	//   - a legacy or hand-edited format whose suffix is not a clean integer
	//   - a value that merely CONTAINS a matching prefix
	noMatch := []string{
		"RCCU/2027/00001",
		"RCCU/2025/00001",
		"RCCU/2026/0000A",
		"RCCU/2026/",
		"RCCU/2026/1/2",
		"XRCCU/2026/00001",
		"RCCU/2026/00001X",
		"RCCU/20261/00001",
		"RC-0001",
		"",
	}
	for _, value := range noMatch {
		if re.MatchString(value) {
			t.Errorf("pattern %q must not match %q", pattern, value)
		}
	}
}

// TestRegNumberAllocationReadsEveryStoredCopy pins the tables the allocator
// consults. Dropping one would let a number that is still printed on a live
// payment, result or audit row be handed to a new student -- the corruption the
// "lowest available" rule must not cause.
//
// It asserts the text of the statement, so it is a guard against silent edits.
// It is not evidence that the query returns the right number; only the database
// scenarios show that.
func TestRegNumberAllocationReadsEveryStoredCopy(t *testing.T) {
	copies := []struct {
		table  string
		column string
	}{
		{"students", "reg_number"},
		{"payments", "student_reg_number"},
		{"results", "student_reg_number"},
		{"result_deletions", "student_reg_number"},
		{"parents", "child_reg_number"},
	}
	for _, c := range copies {
		if !strings.Contains(regNumberSourcesSQL, c.column) {
			t.Errorf("regNumberSourcesSQL must read %s.%s; without it a reused number could be misattributed", c.table, c.column)
		}
		if !strings.Contains(regNumberSourcesSQL, "FROM "+c.table) {
			t.Errorf("regNumberSourcesSQL must select from %s", c.table)
		}
	}

	// A counter-style allocator would announce itself with one of these. The
	// whole point of this change is that it must not use any of them.
	for _, forbidden := range []string{"nextval", "MAX(", "max("} {
		if strings.Contains(regNumberSourcesSQL, forbidden) {
			t.Errorf("regNumberSourcesSQL must not contain %q; the allocator fills gaps rather than counting up", forbidden)
		}
	}
}

func TestRegNumberYearIsNotHardcoded(t *testing.T) {
	year := regNumberYear()
	// A hardcoded or zero value is the failure this catches. The range is wide
	// on purpose -- it is a sanity bound, not a policy.
	if year < 2020 || year > 2200 {
		t.Fatalf("regNumberYear() = %d, which is not a plausible current year; check it is not hardcoded", year)
	}
	if year != time.Now().Year() {
		t.Errorf("regNumberYear() = %d, want the current calendar year %d", year, time.Now().Year())
	}
}

// TestRegNumberPatternIsYearScoped documents the isolation the allocator relies
// on: a number issued in one year must never count as taken in another, or each
// January the register would continue last year's sequence instead of starting
// at 1.
func TestRegNumberPatternIsYearScoped(t *testing.T) {
	if regNumberPattern(2026) == regNumberPattern(2027) {
		t.Fatal("the pattern must differ between years")
	}
	if regexp.MustCompile(regNumberPattern(2027)).MatchString(formatRegNumber(2026, 1)) {
		t.Error("the 2027 allocator must not see 2026's numbers")
	}
}

// ---------------------------------------------------------------------------
// Employee numbers
//
// The employee register now follows the same lowest-available rule as the
// student register, so it carries the same tests: the format must not drift, the
// pattern must see only its own year's numbers, and the allocator must read the
// right tables using the right strategy.
// ---------------------------------------------------------------------------

func TestFormatEmployeeNumberPreservesExistingFormat(t *testing.T) {
	// "EMP-<year>-<5 digits>" is what a teacher signs in with and what the admin's
	// teacher list prints, so every case is a literal expected string rather than
	// a re-derivation of the format.
	cases := []struct {
		year int
		n    int
		want string
	}{
		{2026, 1, "EMP-2026-00001"},
		{2026, 2, "EMP-2026-00002"},
		{2026, 42, "EMP-2026-00042"},
		{2026, 99999, "EMP-2026-99999"},
		// Past five digits the number grows rather than wrapping; wrapping or
		// truncating would mint a number that already exists.
		{2026, 100000, "EMP-2026-100000"},
		// The year is a parameter, never a constant. A new year starts at 1 again.
		{2027, 1, "EMP-2027-00001"},
		{1999, 7, "EMP-1999-00007"},
	}
	for _, c := range cases {
		if got := formatEmployeeNumber(c.year, c.n); got != c.want {
			t.Errorf("formatEmployeeNumber(%d, %d) = %q, want %q", c.year, c.n, got, c.want)
		}
	}
}

func TestEmployeeNumberPatternMatchesOnlyThatYearsExactFormat(t *testing.T) {
	pattern := employeeNumberPattern(2026)
	if pattern != `^EMP-2026-(\d+)$` {
		t.Fatalf("employeeNumberPattern(2026) = %q, want %q", pattern, `^EMP-2026-(\d+)$`)
	}
	re := regexp.MustCompile(pattern)

	matches := []struct {
		value  string
		digits string
	}{
		{"EMP-2026-00001", "00001"},
		{"EMP-2026-1", "1"},
		{"EMP-2026-100000", "100000"},
	}
	for _, c := range matches {
		groups := re.FindStringSubmatch(c.value)
		if groups == nil {
			t.Errorf("pattern %q should match %q", pattern, c.value)
			continue
		}
		if groups[1] != c.digits {
			t.Errorf("pattern %q on %q captured %q, want %q", pattern, c.value, groups[1], c.digits)
		}
	}

	// Any of these reaching the INTEGER cast would either be mis-counted as a
	// used number or abort the statement. The student format is in the list on
	// purpose: the two registers are separate namespaces and neither allocator may
	// see the other's numbers.
	noMatch := []string{
		"EMP-2027-00001",
		"EMP-2025-00001",
		"EMP-2026-0000A",
		"EMP-2026-",
		"EMP-2026-1-2",
		"XEMP-2026-00001",
		"EMP-2026-00001X",
		"EMP-20261-00001",
		"RCCU/2026/00001",
		"emp-2026-00001",
		"",
	}
	for _, value := range noMatch {
		if re.MatchString(value) {
			t.Errorf("pattern %q must not match %q", pattern, value)
		}
	}
}

// TestEmployeeNumberAllocationReadsOnlyTheTeachersTable pins the two facts that
// make reusing an employee number safe, both of which are decisions rather than
// accidents:
//
//  1. A single source table. A student registration number is copied into
//     payments, results, result_deletions and parents, so that allocator has to
//     read five places. Nothing outside `teachers` stores an employee number --
//     teacher_attendance and teacher_assignments reference teachers(id) and
//     cascade, results.entered_by stores the numeric id, and marked_by stores the
//     marker's label. If a future migration adds a table that does store one,
//     this test fails and the allocator has to be widened before reuse is safe
//     again.
//
//  2. No counter. The whole point of the change is that gaps are filled, so a
//     nextval or a MAX() would be the old bug coming back.
func TestEmployeeNumberAllocationReadsOnlyTheTeachersTable(t *testing.T) {
	if !strings.Contains(employeeNumberSourcesSQL, "FROM teachers") {
		t.Error("employeeNumberSourcesSQL must read the teachers table")
	}
	if !strings.Contains(employeeNumberSourcesSQL, "employee_number") {
		t.Error("employeeNumberSourcesSQL must select the employee_number column")
	}
	// One source, deliberately. A UNION appearing here means a second table
	// started holding employee numbers and nobody widened this reasoning.
	if strings.Contains(strings.ToUpper(employeeNumberSourcesSQL), "UNION") {
		t.Error("employeeNumberSourcesSQL reads more than one table; " +
			"confirm each new source really stores employee numbers, then update this test")
	}
	for _, forbidden := range []string{"nextval", "MAX(", "max("} {
		if strings.Contains(employeeNumberSourcesSQL, forbidden) {
			t.Errorf("employeeNumberSourcesSQL must not contain %q; the allocator fills gaps rather than counting up", forbidden)
		}
	}
}

func TestEmployeeNumberYearIsNotHardcoded(t *testing.T) {
	year := employeeNumberYear()
	if year < 2020 || year > 2200 {
		t.Fatalf("employeeNumberYear() = %d, which is not a plausible current year; check it is not hardcoded", year)
	}
	if year != time.Now().Year() {
		t.Errorf("employeeNumberYear() = %d, want the current calendar year %d", year, time.Now().Year())
	}
	// Both registers number by the same year, so a teacher and a student admitted
	// in the same intake carry the same year segment.
	if employeeNumberYear() != regNumberYear() {
		t.Error("the employee and student registers must use the same year")
	}
}

func TestEmployeeNumberPatternIsYearScoped(t *testing.T) {
	if employeeNumberPattern(2026) == employeeNumberPattern(2027) {
		t.Fatal("the pattern must differ between years")
	}
	if regexp.MustCompile(employeeNumberPattern(2027)).MatchString(formatEmployeeNumber(2026, 1)) {
		t.Error("the 2027 allocator must not see 2026's numbers")
	}
	// The two registers must never be able to see each other's numbers.
	if regexp.MustCompile(employeeNumberPattern(2026)).MatchString(formatRegNumber(2026, 1)) {
		t.Error("the employee allocator must not see student registration numbers")
	}
	if regexp.MustCompile(regNumberPattern(2026)).MatchString(formatEmployeeNumber(2026, 1)) {
		t.Error("the student allocator must not see employee numbers")
	}
}
