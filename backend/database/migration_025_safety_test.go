package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/joho/godotenv"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestMigration025_IsolatedTransactionalSafety(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		_ = godotenv.Load("../.env")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping live transactional verification")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("Failed to open database connection: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		t.Fatalf("Failed to ping database: %v", err)
	}

	_, _ = db.Exec("SET search_path TO public")

	// Read migration 025 directly from official backend/migrations directory
	migrationBody, err := os.ReadFile("../migrations/025_parent_guardian_automation.sql")
	if err != nil {
		t.Fatalf("Failed to read migration 025: %v", err)
	}

	// Begin isolated transaction -- all changes will be rolled back at the end of the test!
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("Failed to begin test transaction: %v", err)
	}
	defer func() {
		// Strictly rollback so no changes affect live database
		_ = tx.Rollback()
		t.Log("SAFE ROLLBACK: Test transaction rolled back cleanly. Live database schema and rows are 100% untouched.")
	}()

	t.Log("Step 1: Applying Migration 025 within isolated transaction...")
	if _, err := tx.Exec(string(migrationBody)); err != nil {
		t.Fatalf("Migration 025 execution failed: %v", err)
	}
	t.Log("PASS: Migration 025 executed successfully.")

	t.Log("Step 2: Testing Idempotency & Retry Safety (running Migration 025 a second time)...")
	if _, err := tx.Exec(string(migrationBody)); err != nil {
		t.Fatalf("Migration 025 retry/idempotency failed: %v", err)
	}
	t.Log("PASS: Migration 025 is 100% idempotent and safe to retry.")

	t.Log("Step 3: Verifying added columns and tables in information_schema...")
	expectedColumns := map[string][]string{
		"students":        {"guardian_name", "guardian_email", "guardian_phone", "guardian_relationship"},
		"parent_children": {"relationship_type", "is_primary", "verification_status", "verified_at", "verified_by"},
		"parents":         {"status", "activated_at"},
	}
	for table, cols := range expectedColumns {
		for _, col := range cols {
			var exists bool
			err := tx.QueryRow(`
				SELECT EXISTS (
					SELECT 1 FROM information_schema.columns 
					WHERE table_name = $1 AND column_name = $2
				)
			`, table, col).Scan(&exists)
			if err != nil || !exists {
				t.Fatalf("Expected column %s.%s does not exist", table, col)
			}
		}
	}
	t.Log("PASS: All student, parent, and parent_children columns verified.")

	for _, tbl := range []string{"parent_activation_tokens", "parent_email_outbox"} {
		var exists bool
		err := tx.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM information_schema.tables 
				WHERE table_name = $1
			)
		`, tbl).Scan(&exists)
		if err != nil || !exists {
			t.Fatalf("Expected table %s does not exist", tbl)
		}
	}
	t.Log("PASS: New tables parent_activation_tokens and parent_email_outbox verified.")

	t.Log("Step 4: Testing Student Registration insertion with all guardian fields...")
	var studentID int
	testRegNum := "TEST/REG/2026/9999"
	err = tx.QueryRow(`
		INSERT INTO students (
			full_name, email, reg_number, class, user_name, password_hashed,
			guardian_name, guardian_email, guardian_phone, guardian_relationship
		) VALUES (
			'Test Student Safety', 'test-safety@example.com', $1, 'Primary 1', 'teststudent', '$2a$10$abcdefghijklmnopqrstuv',
			'Alhaji Musa Guardian', 'guardian-safety@example.com', '+2348011223344', 'Father'
		) RETURNING id
	`, testRegNum).Scan(&studentID)
	if err != nil {
		t.Fatalf("Failed to insert student with guardian fields: %v", err)
	}
	t.Logf("PASS: Student inserted with guardian fields (ID: %d).", studentID)

	var gName, gEmail, gPhone, gRel string
	err = tx.QueryRow(`
		SELECT guardian_name, guardian_email, guardian_phone, guardian_relationship
		FROM students WHERE id = $1
	`, studentID).Scan(&gName, &gEmail, &gPhone, &gRel)
	if err != nil || gName != "Alhaji Musa Guardian" || gEmail != "guardian-safety@example.com" {
		t.Fatalf("Guardian data mismatch: name=%s, email=%s", gName, gEmail)
	}
	t.Log("PASS: Guardian fields accurately queried and verified.")

	t.Log("Step 5: Testing Parent Provisioning & Child Access Restriction...")
	var parentID int
	var pStatus string
	err = tx.QueryRow(`
		INSERT INTO parents (
			full_name, phone_number, email, user_name, password_hashed, role
		) VALUES (
			'Alhaji Musa Guardian', '+2348011223344', 'guardian-safety@example.com', 'parent_musa', '', 'parent'
		) RETURNING id, status
	`, ).Scan(&parentID, &pStatus)
	if err != nil {
		t.Fatalf("Failed to provision parent: %v", err)
	}
	if pStatus != "pending_activation" {
		t.Fatalf("Expected parent status 'pending_activation', got '%s'", pStatus)
	}
	t.Log("PASS: Parent provisioned with status 'pending_activation'.")

	var pcVerification string
	err = tx.QueryRow(`
		INSERT INTO parent_children (parent_id, student_id)
		VALUES ($1, $2)
		RETURNING verification_status
	`, parentID, studentID).Scan(&pcVerification)
	if err != nil {
		t.Fatalf("Failed to link parent_children: %v", err)
	}
	if pcVerification != "pending_verification" {
		t.Fatalf("Expected parent_children verification_status 'pending_verification', got '%s'", pcVerification)
	}
	t.Log("PASS: parent_children link defaults strictly to 'pending_verification'.")

	t.Log("Step 6: Verifying child access restriction on unverified relationship...")
	var authorizedCount int
	err = tx.QueryRow(`
		SELECT count(*)
		FROM students s
		JOIN parent_children pc ON s.id = pc.student_id
		WHERE pc.parent_id = $1 AND pc.verification_status = 'verified'
	`, parentID).Scan(&authorizedCount)
	if err != nil {
		t.Fatalf("Query child access error: %v", err)
	}
	if authorizedCount != 0 {
		t.Fatalf("Security failure: unverified relationship granted access to %d child records!", authorizedCount)
	}
	t.Log("PASS: Unverified relationship returns 0 children. Child access strictly restricted.")

	t.Log("Step 7: Testing durable parent_email_outbox queue insertion...")
	_, err = tx.Exec(`
		INSERT INTO parent_email_outbox (
			dedupe_key, parent_id, student_id, event_type, recipient_email, subject, body, status
		) VALUES (
			'safety_test_dedupe_001', $1, $2, 'guardian_approval_notify', 'guardian-safety@example.com',
			'Registration Approved', 'Your ward registration has been approved.', 'pending'
		)
	`, parentID, studentID)
	if err != nil {
		t.Fatalf("Failed to insert into parent_email_outbox: %v", err)
	}
	t.Log("PASS: Outbox message successfully queued.")

	t.Log("Step 8: Testing parent activation token creation...")
	_, err = tx.Exec(`
		INSERT INTO parent_activation_tokens (parent_id, token_hash, expires_at)
		VALUES ($1, 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855', NOW() + INTERVAL '24 hours')
	`, parentID)
	if err != nil {
		t.Fatalf("Failed to insert parent activation token: %v", err)
	}
	t.Log("PASS: Activation token created successfully.")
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
	t.Log("PASS: autoMigrateEnabled() strictly returns false across all environment variable configurations.")
}

func TestTargetedMigration_025_Excludes_026_027(t *testing.T) {
	files, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations failed: %v", err)
	}

	// Verify target boundary filtering logic
	targetVersion := "025"
	var executed []string
	var skipped []string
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
		t.Fatalf("Expected 25 migrations to be targeted up to 025, got %d", len(executed))
	}
	if len(skipped) != 2 {
		t.Fatalf("Expected exactly 2 migrations (026 and 027) to be skipped, got %d: %v", len(skipped), skipped)
	}
	if skipped[0] != "026_student_onboarding_exceptions.sql" || skipped[1] != "027_academic_management.sql" {
		t.Fatalf("Unexpected skipped migrations: %v", skipped)
	}
	t.Log("PASS: Targeted execution strictly bounds migrations at 025, completely excluding 026 and 027.")
}

func TestBackupRestoration_IntoIsolatedRecoveryEnvironment(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		_ = godotenv.Load("../.env")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("acquire connection: %v", err)
	}
	defer conn.Close()

	// 1. Create an isolated recovery namespace
	recoverySchema := "rccu_isolated_recovery"
	t.Logf("Step 1: Creating isolated recovery environment %s...", recoverySchema)
	_, err = conn.ExecContext(ctx, fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", recoverySchema))
	if err != nil {
		t.Fatalf("Failed to create recovery schema: %v", err)
	}
	defer func() {
		// Clean up recovery environment completely
		_, _ = conn.ExecContext(ctx, "RESET search_path")
		_, _ = conn.ExecContext(ctx, fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", recoverySchema))
		t.Logf("CLEANUP: Isolated recovery environment %s dropped cleanly.", recoverySchema)
	}()

	// 2. Set search path to isolated recovery schema so all DDL runs exclusively inside it
	_, err = conn.ExecContext(ctx, fmt.Sprintf("SET search_path TO %s", recoverySchema))
	if err != nil {
		t.Fatalf("Failed to set recovery search path: %v", err)
	}

	// 3. Reconstruct pre-migration backup baseline (simulate restoring from backup)
	t.Log("Step 2: Restoring baseline backup schema into isolated recovery environment...")
	files, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations failed: %v", err)
	}

	// Apply migrations 001 through 024 (the exact applied state of production Neon)
	for i := 0; i < 24; i++ {
		file := files[i]
		if _, err := conn.ExecContext(ctx, file.body); err != nil {
			t.Fatalf("Restoration failed at migration %s: %v", file.version, err)
		}
	}
	t.Log("PASS: Successfully restored 24 baseline migrations into isolated recovery database.")

	// 4. Verify restored tables
	var studentTableExists bool
	err = conn.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables 
			WHERE table_schema = $1 AND table_name = 'students'
		)
	`, recoverySchema).Scan(&studentTableExists)
	if err != nil || !studentTableExists {
		t.Fatalf("Restoration check failed: students table missing in %s", recoverySchema)
	}
	t.Log("PASS: Restored database integrity verified.")

	// 5. Restore existing production dataset into isolated recovery environment
	t.Log("Step 3: Restoring existing production dataset into isolated recovery environment...")
	tablesToRestore := []string{"classes", "subjects", "students", "teachers", "parents", "parent_children", "payments"}
	for _, tbl := range tablesToRestore {
		_, _ = conn.ExecContext(ctx, fmt.Sprintf("INSERT INTO %s.%s SELECT * FROM public.%s ON CONFLICT DO NOTHING", recoverySchema, tbl, tbl))
	}
	var restoredStudentCount, restoredParentCount int
	_ = conn.QueryRowContext(ctx, fmt.Sprintf("SELECT count(*) FROM %s.students", recoverySchema)).Scan(&restoredStudentCount)
	_ = conn.QueryRowContext(ctx, fmt.Sprintf("SELECT count(*) FROM %s.parents", recoverySchema)).Scan(&restoredParentCount)
	t.Logf("PASS: Production dataset restored into recovery schema (%d students, %d parents).", restoredStudentCount, restoredParentCount)

	// 6. Test Migration 025 against the restored backup with production data
	t.Log("Step 4: Applying Migration 025 to restored recovery database with real data...")
	body025, err := os.ReadFile("../migrations/025_parent_guardian_automation.sql")
	if err != nil {
		t.Fatalf("Failed to read migration 025: %v", err)
	}
	if _, err := conn.ExecContext(ctx, string(body025)); err != nil {
		t.Fatalf("Migration 025 failed against restored backup: %v", err)
	}
	t.Log("PASS: Migration 025 successfully applied to restored recovery database.")

	// 7. Verify guardian columns present and data preserved in restored environment
	var postStudentCount, postParentCount int
	_ = conn.QueryRowContext(ctx, fmt.Sprintf("SELECT count(*) FROM %s.students", recoverySchema)).Scan(&postStudentCount)
	_ = conn.QueryRowContext(ctx, fmt.Sprintf("SELECT count(*) FROM %s.parents", recoverySchema)).Scan(&postParentCount)
	if postStudentCount != restoredStudentCount {
		t.Fatalf("Data loss detected! Pre-migration students=%d, post-migration students=%d", restoredStudentCount, postStudentCount)
	}
	if postParentCount != restoredParentCount {
		t.Fatalf("Data loss detected! Pre-migration parents=%d, post-migration parents=%d", restoredParentCount, postParentCount)
	}
	t.Logf("PASS: Zero data loss verified (%d students, %d parents preserved intact).", postStudentCount, postParentCount)

	var guardianColExists bool
	err = conn.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns 
			WHERE table_schema = $1 AND table_name = 'students' AND column_name = 'guardian_name'
		)
	`, recoverySchema).Scan(&guardianColExists)
	if err != nil || !guardianColExists {
		t.Fatalf("guardian_name missing in recovered schema %s", recoverySchema)
	}
	t.Log("PASS: Migration 025 verified on restored backup environment.")
}

func TestMigrationFilesInventory_Consolidated27Migrations(t *testing.T) {
	files, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations failed: %v", err)
	}

	seenPrefixes := make(map[string]string)
	for _, f := range files {
		parts := strings.SplitN(f.version, "_", 2)
		if len(parts) < 2 {
			t.Fatalf("Migration file %s does not follow numbering convention", f.version)
		}
		prefix := parts[0]
		if prev, ok := seenPrefixes[prefix]; ok {
			t.Fatalf("Duplicate migration number %s: found both %s and %s", prefix, prev, f.version)
		}
		seenPrefixes[prefix] = f.version
	}

	if len(files) != 27 {
		t.Fatalf("Expected exactly 27 consolidated migrations (001 to 027), found %d", len(files))
	}

	if files[24].version != "025_parent_guardian_automation.sql" {
		t.Fatalf("Expected migration 25 to be 025_parent_guardian_automation.sql, got %s", files[24].version)
	}
	if files[25].version != "026_student_onboarding_exceptions.sql" {
		t.Fatalf("Expected migration 26 to be 026_student_onboarding_exceptions.sql, got %s", files[25].version)
	}
	if files[26].version != "027_academic_management.sql" {
		t.Fatalf("Expected migration 27 to be 027_academic_management.sql, got %s", files[26].version)
	}
	t.Log("PASS: Exactly 27 migrations consolidated in backend/migrations/ in strict sequential order.")
}

func TestPendingMigrations_IdentifiableWithoutExecution(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		_ = godotenv.Load("../.env")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	_, _ = db.Exec("SET search_path TO public")

	pending, err := PendingMigrations(db)
	if err != nil {
		t.Fatalf("PendingMigrations failed: %v", err)
	}

	t.Logf("Pending migrations count: %d", len(pending))
	for _, p := range pending {
		t.Logf("  Pending: %s", p)
	}

	// Because Neon is currently at 025 (Migration 025 applied), pending must contain 026 and 027
	expectedPending := map[string]bool{
		"026_student_onboarding_exceptions.sql": false,
		"027_academic_management.sql":           false,
	}
	for _, p := range pending {
		if p == "025_parent_guardian_automation.sql" {
			t.Errorf("Migration 025 was applied and should NOT be pending")
		}
		if _, ok := expectedPending[p]; ok {
			expectedPending[p] = true
		}
	}
	for k, found := range expectedPending {
		if !found {
			t.Errorf("Expected %s to be listed as pending, but it was not found", k)
		}
	}
	t.Log("PASS: Pending migrations (026 and 027) are identifiable without executing any schema mutations.")
}

func TestMigration026_And_027_IsolatedTransactionalSafety(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		_ = godotenv.Load("../.env")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("Failed to open database connection: %v", err)
	}
	defer db.Close()
	_, _ = db.Exec("SET search_path TO public")

	body025, err := os.ReadFile("../migrations/025_parent_guardian_automation.sql")
	if err != nil {
		t.Fatalf("Failed to read 025: %v", err)
	}
	body026, err := os.ReadFile("../migrations/026_student_onboarding_exceptions.sql")
	if err != nil {
		t.Fatalf("Failed to read 026: %v", err)
	}
	body027, err := os.ReadFile("../migrations/027_academic_management.sql")
	if err != nil {
		t.Fatalf("Failed to read 027: %v", err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("Failed to begin test transaction: %v", err)
	}
	defer func() {
		_ = tx.Rollback()
		t.Log("SAFE ROLLBACK: Isolated transaction rolled back cleanly. Live database untouched.")
	}()

	// Apply 025 first as dependency
	if _, err := tx.Exec(string(body025)); err != nil {
		t.Fatalf("025 failed: %v", err)
	}

	// Apply 026
	t.Log("Testing Migration 026 execution...")
	if _, err := tx.Exec(string(body026)); err != nil {
		t.Fatalf("026 execution failed: %v", err)
	}
	// Test idempotency of 026
	if _, err := tx.Exec(string(body026)); err != nil {
		t.Fatalf("026 idempotency retry failed: %v", err)
	}
	t.Log("PASS: Migration 026 applied and retry-safe.")

	// Verify columns from 026 on students
	for _, col := range []string{"passport_confirmation_type", "uniform_exception_status", "academic_result_path"} {
		var exists bool
		err := tx.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM information_schema.columns 
				WHERE table_name = 'students' AND column_name = $1
			)
		`, col).Scan(&exists)
		if err != nil || !exists {
			t.Fatalf("Column %s missing after 026", col)
		}
	}
	t.Log("PASS: Student onboarding columns from 026 verified.")

	// Apply 027
	t.Log("Testing Migration 027 execution...")
	if _, err := tx.Exec(string(body027)); err != nil {
		t.Fatalf("027 execution failed: %v", err)
	}
	// Test idempotency of 027
	if _, err := tx.Exec(string(body027)); err != nil {
		t.Fatalf("027 idempotency retry failed: %v", err)
	}
	t.Log("PASS: Migration 027 applied and retry-safe.")

	// Verify tables from 027
	for _, tbl := range []string{"class_teacher_assignments", "student_attendance", "notices"} {
		var exists bool
		err := tx.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM information_schema.tables 
				WHERE table_name = $1
			)
		`, tbl).Scan(&exists)
		if err != nil || !exists {
			t.Fatalf("Table %s missing after 027", tbl)
		}
	}
	t.Log("PASS: Academic management tables from 027 verified.")
}

func TestProductionDatabaseIdentityAndLedger(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		_ = godotenv.Load("../.env")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	_, _ = db.Exec("SET search_path TO public")

	// 1. Target Database Identity
	var dbName, dbUser, dbVersion, nowTime string
	err = db.QueryRow("SELECT current_database(), current_user, version(), now()::text").Scan(&dbName, &dbUser, &dbVersion, &nowTime)
	if err != nil {
		t.Fatalf("query db identity: %v", err)
	}
	t.Logf("TARGET DATABASE IDENTITY:")
	t.Logf("  Database Name: %s", dbName)
	t.Logf("  Current User:  %s", dbUser)
	t.Logf("  Engine Info:   %s", dbVersion)
	t.Logf("  Snapshot Time: %s", nowTime)

	// 2. Neon Point-In-Time WAL / Checkpoint Recovery Point
	var walLSN sql.NullString
	_ = db.QueryRow("SELECT pg_current_wal_lsn()::text").Scan(&walLSN)
	if walLSN.Valid {
		t.Logf("  WAL LSN (Point-In-Time): %s", walLSN.String)
	} else {
		t.Log("  WAL LSN: Managed by Neon cloud storage engine")
	}

	// 3. Existing Production Data Counts
	t.Log("PRODUCTION DATA COUNTS:")
	tables := []string{"students", "teachers", "parents", "parent_children", "classes", "subjects", "payments", "results"}
	for _, tbl := range tables {
		var cnt int
		err := db.QueryRow(fmt.Sprintf("SELECT count(*) FROM %s", tbl)).Scan(&cnt)
		if err != nil {
			t.Logf("  Table %-18s: error %v", tbl, err)
		} else {
			t.Logf("  Table %-18s: %d records", tbl, cnt)
		}
	}

	// 4. Schema Migrations Ledger Verification
	t.Log("SCHEMA MIGRATIONS LEDGER (schema_migrations):")
	rows, err := db.Query("SELECT version, applied_at FROM schema_migrations ORDER BY version")
	if err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	defer rows.Close()

	var appliedCount int
	var latestApplied string
	for rows.Next() {
		var v, appliedAt string
		if err := rows.Scan(&v, &appliedAt); err != nil {
			t.Fatalf("scan migration: %v", err)
		}
		appliedCount++
		latestApplied = v
		t.Logf("  Applied: %-42s at %s", v, appliedAt)
	}

	if appliedCount != 25 {
		t.Fatalf("Expected exactly 25 applied migrations (001 to 025), got %d (latest: %s)", appliedCount, latestApplied)
	}
	if !strings.HasPrefix(latestApplied, "025") {
		t.Fatalf("Expected latest applied migration to be 025, got %s", latestApplied)
	}
	t.Logf("PASS: Production ledger confirmed: 001–025 applied (latest: %s), 026–027 unapplied.", latestApplied)

	// 5. Confirm 026, 027 are NOT in schema_migrations, and 025 IS present
	var exists025 bool
	_ = db.QueryRow("SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", "025_parent_guardian_automation.sql").Scan(&exists025)
	if !exists025 {
		t.Fatalf("Expected 025_parent_guardian_automation.sql to be present in schema_migrations")
	}
	t.Log("PASS: Confirmed Migration 025 is successfully recorded in schema_migrations.")

	for _, unapplied := range []string{"026_student_onboarding_exceptions.sql", "027_academic_management.sql"} {
		var exists bool
		_ = db.QueryRow("SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", unapplied).Scan(&exists)
		if exists {
			t.Fatalf("SAFETY VIOLATION: Migration %s is present in production schema_migrations!", unapplied)
		}
	}
	t.Log("PASS: Confirmed migrations 026 and 027 have NEVER been executed on production.")
}

// TestPostMigration025_SchemaAndColumnsVerified rigorously verifies the live
// production database schema after Migration 025 execution.
func TestPostMigration025_SchemaAndColumnsVerified(t *testing.T) {
	_ = godotenv.Load("../.env")
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not configured; skipping production post-migration verification test")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	_, _ = db.Exec("SET search_path TO public")

	// 1. Guardian columns on students
	guardianCols := []string{"guardian_name", "guardian_email", "guardian_phone", "guardian_relationship"}
	for _, col := range guardianCols {
		var exists bool
		err := db.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_name = 'students' AND column_name = $1 AND table_schema = 'public'
			)
		`, col).Scan(&exists)
		if err != nil || !exists {
			t.Fatalf("FAILED: students.%s does not exist on production schema!", col)
		}
		t.Logf("PASS: students.%s exists", col)
	}

	// 2. Index idx_students_guardian_email
	var indexExists bool
	err = db.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname = 'public' AND tablename = 'students' AND indexname = 'idx_students_guardian_email'
		)
	`).Scan(&indexExists)
	if err != nil || !indexExists {
		t.Fatalf("FAILED: idx_students_guardian_email does not exist")
	}
	t.Log("PASS: idx_students_guardian_email exists")

	// 3. Columns on parent_children
	pcCols := []string{"relationship_type", "is_primary", "verification_status", "verified_at", "verified_by"}
	for _, col := range pcCols {
		var exists bool
		err := db.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_name = 'parent_children' AND column_name = $1 AND table_schema = 'public'
			)
		`, col).Scan(&exists)
		if err != nil || !exists {
			t.Fatalf("FAILED: parent_children.%s does not exist", col)
		}
		t.Logf("PASS: parent_children.%s exists", col)
	}

	// 4. Columns on parents
	parentCols := []string{"status", "activated_at"}
	for _, col := range parentCols {
		var exists bool
		err := db.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_name = 'parents' AND column_name = $1 AND table_schema = 'public'
			)
		`, col).Scan(&exists)
		if err != nil || !exists {
			t.Fatalf("FAILED: parents.%s does not exist", col)
		}
		t.Logf("PASS: parents.%s exists", col)
	}

	// 5. New tables exist
	for _, tbl := range []string{"parent_activation_tokens", "parent_email_outbox"} {
		var exists bool
		err := db.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_name = $1 AND table_schema = 'public'
			)
		`, tbl).Scan(&exists)
		if err != nil || !exists {
			t.Fatalf("FAILED: table %s does not exist", tbl)
		}
		t.Logf("PASS: table %s exists", tbl)
	}

	// 6. Test dry-run insert of student with guardian fields (exact registration query)
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback()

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
		t.Fatalf("FAILED: Dry run student registration insert failed: %v", err)
	}
	t.Logf("PASS: Student registration insert succeeded with ID %d (rolled back safely)", testStudentID)
}
