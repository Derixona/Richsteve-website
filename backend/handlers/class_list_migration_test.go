package handlers

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"school-backend/models"
)

// This file guards the migration that repairs the class list, which is the
// artifact that makes public registration work again on a database where the
// classes table has been emptied.
//
// WHY IT NEEDS A TEST AT ALL. Migrations in this project are applied
// automatically on server start, inside a single transaction, against the
// production database, with no dry-run and no way to preview the effect. The
// two properties that has to make non-negotiable are therefore: never remove
// anything, and be safe to run a second time. Both are asserted directly
// because the failure mode -- a startup that regenerates or damages production
// data -- is not something a later commit can undo.
//
// The precedent is TestRegistrationWindowMigrationIsSafeAndIdempotent, which
// does the same job for 016_registration_window.sql.

// repairMigrationPath is the migration under test.
//
// It has moved twice, and how it moves is the point of the first test below:
// 017_restore_official_classes.sql repaired the class list, then
// 021_restore_official_class_list.sql repeated that repair when 017 had already
// been applied, and now 024_restore_official_class_list.sql -- this file's
// subject -- repeats it again, because 021 is applied too and the class rows
// have been removed a second time. Each repair is spent the moment it runs, so
// the newest one is always the one that has to be guarded: it is the only one
// that can still take effect, and the earlier two are kept on disk as the
// record of what was done rather than as things that will run again.
const repairMigrationPath = "../migrations/024_restore_official_class_list.sql"

// appliedRestoreMigrationPath is the earlier restore this one repeats. It is
// read only to compare, never as a source of SQL.
const appliedRestoreMigrationPath = "../migrations/021_restore_official_class_list.sql"

// TestClassListRepairMigrationIsANewVersion is the reason this migration exists
// at all, and it is the one property that cannot be seen by reading the SQL.
//
// 021_restore_official_class_list.sql restores exactly the same class list as
// 024 does, statement for statement. It has already been applied on the database
// that needs the repair -- schema_migrations records it, and the class-id and
// class_subject-id sequences still carry the 12 and 270 values its inserts
// consumed -- so database/migrate.go skips it on every subsequent start and
// always will: an applied migration is immutable here, and the documented remedy
// is a NEW migration rather than an edit to the old one.
//
// THIS IS THE SECOND TIME THIS REPAIR HAS HAD TO BE RE-ISSUED. 017 restored the
// list, 021 restored it again after the rows were removed, and this file is the
// third attempt for the same twelve rows. That sequence is the reason the test
// asserts a version number rather than trusting the SQL to be right: the SQL has
// been right every time, and the repair still stopped working, because a repair
// that has already run is spent. A future removal will need another new version
// in the same way, and this test is what would fail if someone instead edited an
// applied file or reused its number.
//
// So the repair only takes effect if it is carried by a version the runner has
// not seen. A file numbered at or below 021's would either never run or sort
// into the wrong order; either way the classes would stay missing and public
// registration would stay down while looking, from the outside, like a setting
// that would not save.
func TestClassListRepairMigrationIsANewVersion(t *testing.T) {
	versionOf := func(path string) int {
		t.Helper()
		name := filepath.Base(path)
		prefix, _, found := strings.Cut(name, "_")
		if !found {
			t.Fatalf("migration %q has no numeric prefix, so its order is undefined", name)
		}
		n, err := strconv.Atoi(prefix)
		if err != nil {
			t.Fatalf("migration %q has a non-numeric prefix %q: %v", name, prefix, err)
		}
		return n
	}

	repair := versionOf(repairMigrationPath)
	applied := versionOf(appliedRestoreMigrationPath)

	if repair <= applied {
		t.Errorf("the class-list repair is migration %d, but the earlier restore it repeats "+
			"is migration %d and is already recorded as applied. A migration number the "+
			"runner has already seen is never run again, so this repair would never take "+
			"effect and public registration would stay down.", repair, applied)
	}

	if _, err := os.Stat(repairMigrationPath); err != nil {
		t.Fatalf("the class-list repair migration is missing: %v", err)
	}
}

// TestClassListRepairMigrationIsSafeAndIdempotent asserts the two rules a
// startup migration must satisfy.
func TestClassListRepairMigrationIsSafeAndIdempotent(t *testing.T) {
	body, err := os.ReadFile(repairMigrationPath)
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	sql := string(body)
	upper := strings.ToUpper(sql)

	// --- nothing may be removed ------------------------------------------
	for _, banned := range []string{"DROP TABLE", "TRUNCATE", "DELETE FROM", "DROP COLUMN"} {
		if strings.Contains(upper, banned) {
			t.Errorf("the repair migration contains %q. It runs automatically against the "+
				"production database on server start, so it must only add.", banned)
		}
	}

	// --- it must be safe to run twice ------------------------------------
	//
	// Without ON CONFLICT the second run fails on the classes_name_key unique
	// constraint (or duplicates every class, on a database where that constraint
	// is missing), and because the migrations share one transaction a failure
	// aborts the whole startup.
	if !strings.Contains(upper, "ON CONFLICT (NAME) DO NOTHING") {
		t.Error("the class inserts are not guarded by ON CONFLICT (name) DO NOTHING, so a " +
			"second run against an already-repaired database fails or duplicates rows")
	}
	if !strings.Contains(upper, "ON CONFLICT (CLASS_ID, SUBJECT_ID) DO NOTHING") {
		t.Error("the subject links are not guarded by ON CONFLICT DO NOTHING, so a second " +
			"run violates unique_class_subject")
	}
}

// TestClassListRepairMigrationRestoresExactlyTheOfficialClasses checks the
// repair actually puts back the list the rest of the system expects.
//
// The names are matched against models.OfficialClasses rather than retyped
// here, because a name is a load-bearing string in this schema: students.class
// stores it as free text, helpers.IsOfficialClass matches it exactly, and the
// public form's picker renders it. A repair that restored, say, "Jss 1" would
// leave the classes table non-empty -- so the public page would offer the form
// again and look fixed -- while every application for that class was refused.
func TestClassListRepairMigrationRestoresExactlyTheOfficialClasses(t *testing.T) {
	body, err := os.ReadFile(repairMigrationPath)
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	sql := string(body)

	if !strings.Contains(strings.ToUpper(sql), "INSERT INTO CLASSES (NAME)") {
		t.Fatal("the repair migration never inserts into classes, so it cannot restore the " +
			"class list that public registration depends on")
	}

	for _, name := range models.OfficialClasses {
		if !strings.Contains(sql, "('"+name+"')") {
			t.Errorf("the repair migration does not restore the class %q. Registration "+
				"validates the submitted class with helpers.IsOfficialClass, so a missing "+
				"class is a class no applicant can be admitted into.", name)
		}
	}

	// --- the retired arm classes must stay retired ------------------------
	//
	// Migration 008 removed these and migrated every reference onto the plain
	// classes. Restoring them would put a class in the picker that the result
	// and promotion systems no longer expect.
	for _, retired := range []string{
		"JSS 2A", "JSS 2B", "JSS 3A", "JSS 3B",
		"SS 1A", "SS 1B", "SS 2A", "SS 2B", "SS 2C",
	} {
		if strings.Contains(sql, "('"+retired+"')") {
			t.Errorf("the repair migration restores the retired arm class %q, undoing "+
				"migration 008", retired)
		}
	}
}

// TestClassListRepairMigrationRelinksSubjects checks the second half of the
// repair.
//
// Restoring classes without their subject links leaves every class with no
// subjects, which breaks result entry for that class: GET
// /result/subjects-for-class reads class_subjects, not classes. On the database
// this repairs, class_subjects is empty as well -- its class_id is ON DELETE
// CASCADE, so it was emptied along with the classes -- so restoring only the
// classes would fix registration and quietly leave result entry broken.
func TestClassListRepairMigrationRelinksSubjects(t *testing.T) {
	body, err := os.ReadFile(repairMigrationPath)
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	sql := string(body)

	if !strings.Contains(strings.ToUpper(sql), "INSERT INTO CLASS_SUBJECTS") {
		t.Error("the repair migration restores the classes but never re-links their " +
			"subjects, so every restored class would have none")
	}
	if !strings.Contains(strings.ToUpper(sql), "INSERT INTO CLASS_SUBJECTS (CLASS_ID, SUBJECT_ID)") {
		t.Error("the subject links are inserted without naming class_id and subject_id, so " +
			"the values could be written into the wrong columns")
	}
	// The ids must come from the tables themselves. Hard-coded ids would attach
	// the links to whatever row happened to hold that id -- which, on the
	// database this repairs, is nothing at all, because the sequence has moved
	// past every id the classes used to have.
	if !strings.Contains(sql, "FROM classes c") || !strings.Contains(sql, "JOIN subjects s") {
		t.Error("the subject links are not derived by joining classes to subjects, so they " +
			"would not follow the ids the repair actually created")
	}
}

// TestClassListRepairMigrationRepeatsTheAppliedOne holds this repair to being the
// SAME repair as the one it replaces, which is the only thing that makes it
// reasonable to have three migrations restoring one class list.
//
// What the affected database needs is specific. Its classes table is empty and
// its class_subjects table is empty, and result entry, promotion and the public
// class picker all read those two tables. A repair that restored a slightly
// different list -- a class added, a subject link dropped -- would leave the
// school running on a class list no other part of the system was built against,
// and nothing would report it: the classes table would be non-empty, so the
// public page would offer the form again and look fixed.
//
// The comparison is of executable statements with comments removed, so the files
// are free to explain themselves differently -- and they do, because each records
// the incident it was written for. If a future repair genuinely needs to do
// something other than repeat this one, this test should be rewritten
// deliberately, not left to fail.
func TestClassListRepairMigrationRepeatsTheAppliedOne(t *testing.T) {
	statements := func(path string) string {
		t.Helper()
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		var kept []string
		for _, line := range strings.Split(string(body), "\n") {
			code, _, _ := strings.Cut(line, "--")
			if strings.TrimSpace(code) != "" {
				kept = append(kept, strings.TrimRight(code, " \t"))
			}
		}
		return strings.Join(kept, "\n")
	}

	repair := statements(repairMigrationPath)
	applied := statements(appliedRestoreMigrationPath)
	if repair != applied {
		t.Errorf("the class-list repair in %s is not the repair that %s carries, although it "+
			"replaces it. The database it is written for needs exactly the same twelve classes "+
			"and exactly the same subject links:\n--- %s ---\n%s\n--- %s ---\n%s",
			filepath.Base(repairMigrationPath), filepath.Base(appliedRestoreMigrationPath),
			filepath.Base(appliedRestoreMigrationPath), applied,
			filepath.Base(repairMigrationPath), repair)
	}
}
