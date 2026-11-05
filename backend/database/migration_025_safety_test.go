package database

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"school-backend/internal/testdb"
)

// These tests exercise real migration SQL, so they run DDL. They used to find
// their database by loading backend/.env -- the school's live Neon database --
// which meant an ordinary `go test ./...` took ACCESS EXCLUSIVE locks on
// production tables and created and dropped a schema on the production server
// (audit RSA-001).
//
// They now run ONLY against a database named explicitly for the purpose, and
// each builds its own schema from the embedded migrations. See
// docs/testing/SAFE_DATABASE_TESTING.md.
//
//	RCCU_MIGRATION_TEST_DATABASE_URL=postgres://u@127.0.0.1:5432/rccu_test?sslmode=disable \
//	RCCU_ALLOW_DESTRUCTIVE_DB_TESTS=1 go test ./database/...
const migrationTestDSNVar = "RCCU_MIGRATION_TEST_DATABASE_URL"

// isolatedSchemaDB returns a pool whose every connection is confined to a new,
// uniquely named schema, dropped again when the test ends.
func isolatedSchemaDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	dsn := testdb.Destructive(t, migrationTestDSNVar)

	control, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open control connection: %v", err)
	}
	t.Cleanup(func() { control.Close() })

	schema := fmt.Sprintf("rccu_mig_%d", time.Now().UnixNano())
	if _, err := control.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := control.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE"); err != nil {
			t.Logf("drop isolated schema: %v", err)
		}
	})

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("test database DSN must be in URL form for these tests")
	}
	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()

	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatalf("open isolated connection: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db, schema
}

// applyMigrationsThrough runs embedded migrations up to and including the given
// number prefix ("024"), without recording them, to reconstruct a prior schema.
func applyMigrationsThrough(t *testing.T, db *sql.DB, prefix string) {
	t.Helper()
	files, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations failed: %v", err)
	}
	for _, file := range files {
		if strings.SplitN(file.version, "_", 2)[0] > prefix {
			return
		}
		if _, err := db.Exec(file.body); err != nil {
			t.Fatalf("baseline failed at %s: %v", file.version, err)
		}
	}
}

func migrationBody(t *testing.T, version string) string {
	t.Helper()
	files, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations failed: %v", err)
	}
	for _, file := range files {
		if strings.HasPrefix(file.version, version) {
			return file.body
		}
	}
	t.Fatalf("no embedded migration starts with %q", version)
	return ""
}

func requireColumns(t *testing.T, q interface {
	QueryRow(string, ...any) *sql.Row
}, schema string, expected map[string][]string) {
	t.Helper()
	for table, columns := range expected {
		for _, column := range columns {
			var exists bool
			err := q.QueryRow(`
				SELECT EXISTS (
					SELECT 1 FROM information_schema.columns
					WHERE table_schema = $1 AND table_name = $2 AND column_name = $3
				)`, schema, table, column).Scan(&exists)
			if err != nil || !exists {
				t.Fatalf("expected column %s.%s does not exist (err=%v)", table, column, err)
			}
		}
	}
}

func requireTables(t *testing.T, q interface {
	QueryRow(string, ...any) *sql.Row
}, schema string, tables ...string) {
	t.Helper()
	for _, table := range tables {
		var exists bool
		err := q.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = $1 AND table_name = $2
			)`, schema, table).Scan(&exists)
		if err != nil || !exists {
			t.Fatalf("expected table %s does not exist (err=%v)", table, err)
		}
	}
}

func TestMigration025_IsolatedTransactionalSafety(t *testing.T) {
	db, schema := isolatedSchemaDB(t)
	applyMigrationsThrough(t, db, "024")
	body := migrationBody(t, "025")

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin test transaction: %v", err)
	}
	defer tx.Rollback() //nolint:errcheck

	if _, err := tx.Exec(body); err != nil {
		t.Fatalf("migration 025 failed: %v", err)
	}
	if _, err := tx.Exec(body); err != nil {
		t.Fatalf("migration 025 is not idempotent: %v", err)
	}

	requireColumns(t, tx, schema, map[string][]string{
		"students":        {"guardian_name", "guardian_email", "guardian_phone", "guardian_relationship"},
		"parent_children": {"relationship_type", "is_primary", "verification_status", "verified_at", "verified_by"},
		"parents":         {"status", "activated_at"},
	})
	requireTables(t, tx, schema, "parent_activation_tokens", "parent_email_outbox")

	var studentID int
	err = tx.QueryRow(`
		INSERT INTO students (
			full_name, email, reg_number, class, user_name, password_hashed,
			guardian_name, guardian_email, guardian_phone, guardian_relationship
		) VALUES (
			'Test Student Safety', 'test-safety@example.com', 'TEST/REG/2026/9999', 'Primary 1', 'teststudent', '$2a$10$abcdefghijklmnopqrstuv',
			'Alhaji Musa Guardian', 'guardian-safety@example.com', '+2348011223344', 'Father'
		) RETURNING id
	`).Scan(&studentID)
	if err != nil {
		t.Fatalf("insert student with guardian fields: %v", err)
	}

	var guardianName, guardianEmail string
	err = tx.QueryRow(`SELECT guardian_name, guardian_email FROM students WHERE id = $1`, studentID).
		Scan(&guardianName, &guardianEmail)
	if err != nil || guardianName != "Alhaji Musa Guardian" || guardianEmail != "guardian-safety@example.com" {
		t.Fatalf("guardian data mismatch: name=%s email=%s err=%v", guardianName, guardianEmail, err)
	}

	var parentID int
	var parentStatus string
	err = tx.QueryRow(`
		INSERT INTO parents (full_name, phone_number, email, user_name, password_hashed, role)
		VALUES ('Alhaji Musa Guardian', '+2348011223344', 'guardian-safety@example.com', 'parent_musa', '', 'parent')
		RETURNING id, status
	`).Scan(&parentID, &parentStatus)
	if err != nil {
		t.Fatalf("provision parent: %v", err)
	}
	if parentStatus != "pending_activation" {
		t.Fatalf("parent status = %q, want pending_activation", parentStatus)
	}

	var verification string
	err = tx.QueryRow(`
		INSERT INTO parent_children (parent_id, student_id) VALUES ($1, $2)
		RETURNING verification_status
	`, parentID, studentID).Scan(&verification)
	if err != nil {
		t.Fatalf("link parent_children: %v", err)
	}
	if verification != "pending_verification" {
		t.Fatalf("verification_status = %q, want pending_verification", verification)
	}

	var authorized int
	err = tx.QueryRow(`
		SELECT count(*) FROM students s
		JOIN parent_children pc ON s.id = pc.student_id
		WHERE pc.parent_id = $1 AND pc.verification_status = 'verified'
	`, parentID).Scan(&authorized)
	if err != nil {
		t.Fatalf("child access query: %v", err)
	}
	if authorized != 0 {
		t.Fatalf("unverified relationship granted access to %d child records", authorized)
	}

	if _, err = tx.Exec(`
		INSERT INTO parent_email_outbox (
			dedupe_key, parent_id, student_id, event_type, recipient_email, subject, body, status
		) VALUES (
			'safety_test_dedupe_001', $1, $2, 'guardian_approval_notify', 'guardian-safety@example.com',
			'Registration Approved', 'Your ward registration has been approved.', 'pending'
		)`, parentID, studentID); err != nil {
		t.Fatalf("queue outbox message: %v", err)
	}

	if _, err = tx.Exec(`
		INSERT INTO parent_activation_tokens (parent_id, token_hash, expires_at)
		VALUES ($1, 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855', NOW() + INTERVAL '24 hours')
	`, parentID); err != nil {
		t.Fatalf("create activation token: %v", err)
	}
}

func TestMigrationRunner_AutoMigrateDisabledEvenIfEnvIsTrue(t *testing.T) {
	// ZERO AUTOMATIC STARTUP MIGRATION POLICY (Phase 31.19 Requirement 4):
	// Even if AUTO_MIGRATE=true is accidentally configured in environment variables,
	// autoMigrateEnabled() must remain strictly false during ordinary application startup.
	for _, val := range []string{"", "false", "0", "true", "1", "yes"} {
		t.Setenv("AUTO_MIGRATE", val)
		if autoMigrateEnabled() {
			t.Fatalf("CRITICAL SECURITY DEFECT: autoMigrateEnabled() returned true for AUTO_MIGRATE=%q! Startup auto-migration must remain strictly disabled.", val)
		}
	}
}

func TestTargetedMigration_025_Excludes_026_027(t *testing.T) {
	files, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations failed: %v", err)
	}

	targetVersion := "025"
	var executed, skipped []string
	for _, file := range files {
		filePrefix := strings.SplitN(file.version, "_", 2)[0]
		targetPrefix := strings.SplitN(targetVersion, "_", 2)[0]
		if filePrefix > targetPrefix && file.version > targetVersion {
			skipped = append(skipped, file.version)
			continue
		}
		executed = append(executed, file.version)
	}

	if len(executed) != 25 {
		t.Fatalf("expected 25 migrations to be targeted up to 025, got %d", len(executed))
	}
	// Every later migration is excluded, however many exist; the count is not
	// pinned so adding a migration does not make this test stale.
	if len(skipped) != len(files)-25 {
		t.Fatalf("expected %d migrations to be skipped, got %d: %v", len(files)-25, len(skipped), skipped)
	}
	if len(skipped) < 2 || skipped[0] != "026_student_onboarding_exceptions.sql" || skipped[1] != "027_academic_management.sql" {
		t.Fatalf("unexpected skipped migrations: %v", skipped)
	}
}

// TestBackupRestoration_IntoIsolatedRecoveryEnvironment rebuilds the pre-025
// schema, seeds it, and proves 025 preserves existing rows. It used to do this
// by copying the live student table into a schema on the production server; a
// seeded fixture proves the same property with no real data involved.
func TestBackupRestoration_IntoIsolatedRecoveryEnvironment(t *testing.T) {
	db, schema := isolatedSchemaDB(t)
	applyMigrationsThrough(t, db, "024")
	requireTables(t, db, schema, "students", "parents", "payments", "classes")

	for i := 0; i < 3; i++ {
		if _, err := db.Exec(`
			INSERT INTO students (full_name, email, reg_number, class, user_name, password_hashed)
			VALUES ($1, $2, $3, 'Primary 1', $2, 'x')`,
			fmt.Sprintf("Seed %d", i), fmt.Sprintf("seed%d@example.com", i), fmt.Sprintf("SEED/%d", i)); err != nil {
			t.Fatalf("seed student: %v", err)
		}
	}
	if _, err := db.Exec(`
		INSERT INTO parents (full_name, phone_number, email, user_name, password_hashed, role)
		VALUES ('Seed Parent', '08000000000', 'parent@example.com', 'parent@example.com', 'x', 'parent')`); err != nil {
		t.Fatalf("seed parent: %v", err)
	}

	countRows := func(table string) int {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		return n
	}
	beforeStudents, beforeParents := countRows("students"), countRows("parents")

	if _, err := db.Exec(migrationBody(t, "025")); err != nil {
		t.Fatalf("migration 025 failed against the restored baseline: %v", err)
	}

	if after := countRows("students"); after != beforeStudents {
		t.Fatalf("data loss: students %d -> %d", beforeStudents, after)
	}
	if after := countRows("parents"); after != beforeParents {
		t.Fatalf("data loss: parents %d -> %d", beforeParents, after)
	}
	requireColumns(t, db, schema, map[string][]string{"students": {"guardian_name"}})
}

// TestMigrationFilesInventory_ContiguousAndOrdered checks the embedded set
// against itself rather than a hard-coded count, so adding a migration does not
// make it stale (audit RSA-005), while a gap, a duplicate or a re-ordered file
// still fails.
func TestMigrationFilesInventory_ContiguousAndOrdered(t *testing.T) {
	files, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations failed: %v", err)
	}

	seenPrefixes := make(map[string]string)
	for i, f := range files {
		parts := strings.SplitN(f.version, "_", 2)
		if len(parts) < 2 {
			t.Fatalf("migration file %s does not follow numbering convention", f.version)
		}
		prefix := parts[0]
		if prev, ok := seenPrefixes[prefix]; ok {
			t.Fatalf("duplicate migration number %s: found both %s and %s", prefix, prev, f.version)
		}
		seenPrefixes[prefix] = f.version
		if want := fmt.Sprintf("%03d", i+1); prefix != want {
			t.Fatalf("migration %d is numbered %s, want %s: the sequence has a gap", i+1, prefix, want)
		}
	}

	// These are applied in production in this order and must never be renamed.
	for index, want := range map[int]string{
		24: "025_parent_guardian_automation.sql",
		25: "026_student_onboarding_exceptions.sql",
		26: "027_academic_management.sql",
		27: "028_annual_school_royalty.sql",
	} {
		if len(files) <= index || files[index].version != want {
			t.Fatalf("migration at position %d is not %s", index+1, want)
		}
	}
}

// PendingMigrations backs the read-only -migrate-status command, so it is tested
// against a real server for the property that matters: it reports the unapplied
// set and changes nothing.
func TestPendingMigrations_IdentifiableWithoutExecution(t *testing.T) {
	db, schema := isolatedSchemaDB(t)

	pendingOnEmpty, err := PendingMigrations(db)
	if err != nil {
		t.Fatalf("PendingMigrations on an empty database: %v", err)
	}
	files, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(pendingOnEmpty) != len(files) {
		t.Fatalf("empty database reports %d pending, want %d", len(pendingOnEmpty), len(files))
	}
	var tablesAfterStatus int
	if err := db.QueryRow(`SELECT count(*) FROM information_schema.tables WHERE table_schema = $1`, schema).Scan(&tablesAfterStatus); err != nil {
		t.Fatal(err)
	}
	if tablesAfterStatus != 0 {
		t.Fatalf("PendingMigrations created %d tables; it must be read-only", tablesAfterStatus)
	}

	if err := RunMigrationsUpTo(db, "025"); err != nil {
		t.Fatalf("RunMigrationsUpTo 025: %v", err)
	}
	pending, err := PendingMigrations(db)
	if err != nil {
		t.Fatalf("PendingMigrations: %v", err)
	}
	if len(pending) != len(files)-25 {
		t.Fatalf("pending = %v, want the %d migrations after 025", pending, len(files)-25)
	}
	for _, p := range pending {
		if strings.HasPrefix(p, "025") {
			t.Errorf("migration 025 was applied and should not be pending")
		}
	}
}

func TestMigration026_And_027_IsolatedTransactionalSafety(t *testing.T) {
	db, schema := isolatedSchemaDB(t)
	applyMigrationsThrough(t, db, "025")

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin test transaction: %v", err)
	}
	defer tx.Rollback() //nolint:errcheck

	for _, version := range []string{"026", "027"} {
		body := migrationBody(t, version)
		if _, err := tx.Exec(body); err != nil {
			t.Fatalf("%s failed: %v", version, err)
		}
		if _, err := tx.Exec(body); err != nil {
			t.Fatalf("%s is not idempotent: %v", version, err)
		}
	}

	requireColumns(t, tx, schema, map[string][]string{
		"students": {"passport_confirmation_type", "uniform_exception_status", "academic_result_path"},
	})
	requireTables(t, tx, schema, "class_teacher_assignments", "student_attendance", "notices")
}

// TestMigration028_RoyaltySchema validates the royalty migration in isolation
// (audit RSA-006): it applies, re-applies, and accepts the row the handler
// writes, and it is confined to its own table and indexes.
func TestMigration028_RoyaltySchema(t *testing.T) {
	db, schema := isolatedSchemaDB(t)
	applyMigrationsThrough(t, db, "027")

	var tablesBefore int
	if err := db.QueryRow(`SELECT count(*) FROM information_schema.tables WHERE table_schema = $1`, schema).Scan(&tablesBefore); err != nil {
		t.Fatal(err)
	}

	body := migrationBody(t, "028")
	if _, err := db.Exec(body); err != nil {
		t.Fatalf("028 failed: %v", err)
	}
	if _, err := db.Exec(body); err != nil {
		t.Fatalf("028 is not idempotent: %v", err)
	}

	var tablesAfter int
	if err := db.QueryRow(`SELECT count(*) FROM information_schema.tables WHERE table_schema = $1`, schema).Scan(&tablesAfter); err != nil {
		t.Fatal(err)
	}
	if tablesAfter != tablesBefore+1 {
		t.Fatalf("028 added %d tables, want exactly school_royalty", tablesAfter-tablesBefore)
	}

	var id int
	err := db.QueryRow(`
		INSERT INTO school_royalty (academic_session, mr_name, mr_photo, miss_name, miss_photo, joint_photo, is_published, coronation_date, description)
		VALUES ('2026/2027', 'A', 'a.jpg', 'B', 'b.jpg', 'c.jpg', TRUE, '2026-12-01', 'd')
		RETURNING id`).Scan(&id)
	if err != nil {
		t.Fatalf("insert royalty row: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO school_royalty (academic_session, mr_photo, miss_name, miss_photo, joint_photo) VALUES ('x','a','b','c','d')`); err == nil {
		t.Fatal("a royalty row without mr_name was accepted")
	}
}

// TestEveryMigrationAppliesFromEmptyAndIsLedgered replaces the old test that
// logged live row counts and asserted the production ledger. It proves the whole
// sequence builds a schema from nothing, that every file is recorded, that the
// status check then reports nothing pending, and that a second run is a no-op.
func TestEveryMigrationAppliesFromEmptyAndIsLedgered(t *testing.T) {
	db, schema := isolatedSchemaDB(t)

	if err := RunMigrations(db); err != nil {
		t.Fatalf("RunMigrations from empty: %v", err)
	}

	files, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	var recorded int
	if err := db.QueryRow(`SELECT count(*) FROM schema_migrations`).Scan(&recorded); err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	if recorded != len(files) {
		t.Fatalf("ledger holds %d rows, want %d", recorded, len(files))
	}
	pending, err := PendingMigrations(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending after a full run: %v", pending)
	}
	if err := VerifySchemaCurrent(db); err != nil {
		t.Fatalf("VerifySchemaCurrent after a full run: %v", err)
	}

	if err := RunMigrations(db); err != nil {
		t.Fatalf("second RunMigrations: %v", err)
	}
	var recordedAgain int
	if err := db.QueryRow(`SELECT count(*) FROM schema_migrations`).Scan(&recordedAgain); err != nil {
		t.Fatal(err)
	}
	if recordedAgain != recorded {
		t.Fatalf("second run changed the ledger: %d -> %d", recorded, recordedAgain)
	}
	requireTables(t, db, schema, "students", "payments", "school_royalty")
}

// TestPostMigration025_SchemaAndColumnsVerified runs the exact registration
// INSERT against the migrated schema. It used to do this on production.
func TestPostMigration025_SchemaAndColumnsVerified(t *testing.T) {
	db, schema := isolatedSchemaDB(t)
	applyMigrationsThrough(t, db, "025")

	requireColumns(t, db, schema, map[string][]string{
		"students":        {"guardian_name", "guardian_email", "guardian_phone", "guardian_relationship"},
		"parent_children": {"relationship_type", "is_primary", "verification_status", "verified_at", "verified_by"},
		"parents":         {"status", "activated_at"},
	})
	requireTables(t, db, schema, "parent_activation_tokens", "parent_email_outbox")

	var indexExists bool
	err := db.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname = $1 AND tablename = 'students' AND indexname = 'idx_students_guardian_email'
		)`, schema).Scan(&indexExists)
	if err != nil || !indexExists {
		t.Fatalf("idx_students_guardian_email does not exist (err=%v)", err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback() //nolint:errcheck

	var testStudentID int
	err = tx.QueryRow(`
		INSERT INTO students
		   (full_name, phone_number, email, class, session, reg_number, user_name,
		    password_hashed, is_first_login, role, status, gender, date_of_birth,
		    sms_consent, guardian_name, guardian_email, guardian_phone,
		    guardian_relationship, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, TRUE, 'student', 'pending', $9, $10, $11, $12, $13, $14, 'Parent/Guardian', NOW())
		 RETURNING id
	`, "Test Applicant", "08012345678", "test.applicant@example.com", "JS 1", "2026/2027",
		"TEST-REG-001", "test.applicant@example.com", "test-hash", "male", "2010-01-01",
		true, "Test Guardian", "guardian@example.com", "08098765432").Scan(&testStudentID)
	if err != nil {
		t.Fatalf("registration insert failed: %v", err)
	}
}

// TestDefaultRunSkipsWithoutTheDedicatedVariable is the verification the audit
// specifies for RSA-001, kept as a test: with no dedicated variable the DDL
// tests above do not connect anywhere, whatever DATABASE_URL says.
func TestDefaultRunSkipsWithoutTheDedicatedVariable(t *testing.T) {
	if os.Getenv(migrationTestDSNVar) != "" {
		t.Skipf("%s is set, so the migration tests above do run", migrationTestDSNVar)
	}
	t.Setenv("DATABASE_URL", "postgres://must-not-be-dialled.invalid/school")
	skipped := t.Run("gate", func(t *testing.T) {
		defer func() {
			if !t.Skipped() {
				t.Errorf("Destructive did not skip with %s unset", migrationTestDSNVar)
			}
		}()
		testdb.Destructive(t, migrationTestDSNVar)
	})
	if !skipped {
		t.Fatal("the gate subtest failed")
	}
}

// TestUpgradeFromTheLastKnownProductionStatePreservesData is the rehearsal in test form:
// a populated database at 025, the last ledger state any record of production shows, is
// taken to the head of the sequence, and every row and credential must survive.
func TestUpgradeFromTheLastKnownProductionStatePreservesData(t *testing.T) {
	db, _ := isolatedSchemaDB(t)
	if err := RunMigrationsUpTo(db, "025"); err != nil {
		t.Fatal(err)
	}
	var studentID, paymentID int
	if err := db.QueryRow(`
		INSERT INTO students (full_name, email, reg_number, class, user_name, password_hashed, status)
		VALUES ('Existing', 'existing@example.com', 'EX/1', 'Primary 1', 'existing@example.com', 'existing-hash', 'active')
		RETURNING id`).Scan(&studentID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`
		INSERT INTO payments (student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, payment_status, payment_reference)
		VALUES ($1, 'EX/1', 'Primary 1', 'Existing', 'Existing', 5000, 'success', 'REF-EX') RETURNING id`, studentID).Scan(&paymentID); err != nil {
		t.Fatal(err)
	}
	var parentID int
	if err := db.QueryRow(`
		INSERT INTO parents (full_name, phone_number, email, user_name, password_hashed, role)
		VALUES ('Parent', '0803', 'p@example.com', 'p@example.com', 'parent-hash', 'parent') RETURNING id`).Scan(&parentID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO parent_children (parent_id, student_id) VALUES ($1, $2)`, parentID, studentID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO parent_email_outbox (dedupe_key, student_id, event_type, recipient_email, subject, body)
		VALUES ('backlog', $1, 'guardian_approval_notify', 'g@example.com', 's', 'b')`, studentID); err != nil {
		t.Fatal(err)
	}

	if err := RunMigrations(db); err != nil {
		t.Fatalf("upgrade from 025: %v", err)
	}
	if err := VerifySchemaCurrent(db); err != nil {
		t.Fatal(err)
	}

	var studentHash, parentHash string
	var amount float64
	var links int
	var releaseState, recipient string
	if err := db.QueryRow(`SELECT password_hashed FROM students WHERE id = $1`, studentID).Scan(&studentHash); err != nil || studentHash != "existing-hash" {
		t.Fatalf("student credential changed: %q %v", studentHash, err)
	}
	if err := db.QueryRow(`SELECT password_hashed FROM parents WHERE id = $1`, parentID).Scan(&parentHash); err != nil || parentHash != "parent-hash" {
		t.Fatalf("parent credential changed: %q %v", parentHash, err)
	}
	if err := db.QueryRow(`SELECT amount_paid FROM payments WHERE id = $1`, paymentID).Scan(&amount); err != nil || amount != 5000 {
		t.Fatalf("payment changed: %v %v", amount, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM parent_children WHERE parent_id = $1 AND student_id = $2`, parentID, studentID).Scan(&links); err != nil || links != 1 {
		t.Fatalf("parent link lost: %d %v", links, err)
	}
	if err := db.QueryRow(`SELECT release_state, recipient_email FROM parent_email_outbox WHERE dedupe_key = 'backlog'`).Scan(&releaseState, &recipient); err != nil {
		t.Fatal(err)
	}
	if releaseState != "held" || recipient != "g@example.com" {
		t.Fatalf("the backlog row is %q, want held and intact", releaseState)
	}
	if _, err := db.Exec(`DELETE FROM students WHERE id = $1`, studentID); err == nil {
		t.Fatal("a student with payments could be deleted after the upgrade")
	}
}

// A migration blocked by a lock has to give up and leave everything as it was, not queue
// every request behind it.
func TestAMigrationBlockedByALockGivesUpAndRollsBack(t *testing.T) {
	if testing.Short() {
		t.Skip("waits out the lock timeout")
	}
	db, _ := isolatedSchemaDB(t)
	if err := RunMigrationsUpTo(db, "028"); err != nil {
		t.Fatal(err)
	}
	holder, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback() //nolint:errcheck
	if _, err := holder.Exec(`LOCK TABLE school_royalty IN ACCESS SHARE MODE`); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	err = RunMigrationsUpTo(db, "029")
	if err == nil {
		t.Fatal("the migration got past a lock it should have waited on")
	}
	if waited := time.Since(started); waited > 40*time.Second {
		t.Fatalf("waited %v", waited)
	}
	pending, err := PendingMigrations(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) == 0 || !strings.HasPrefix(pending[0], "029") {
		t.Fatalf("the failed step was recorded as applied: %v", pending)
	}
}
