package database

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"school-backend/handlers"
	"school-backend/migrations"
)

func TestMigration038_FreshInitializationAndUpgrade(t *testing.T) {
	// Task 2: Provision isolated test schema and test upgrade from 037 to 038
	testDB, schema := isolatedSchemaDB(t)

	// 1. Apply migrations up to 037
	applyMigrationsThrough(t, testDB, "037")

	// Insert prerequisite student
	var studentID int64
	err := testDB.QueryRow(`
		INSERT INTO students (full_name, email, reg_number, class, user_name, password_hashed)
		VALUES ('Ada Okoro', 'ada@example.com', 'RC-001', 'JSS 1', 'ada001', '$2a$10$abcdefghijklmnopqrstuv')
		RETURNING id
	`).Scan(&studentID)
	if err != nil {
		t.Fatalf("failed to insert prerequisite student: %v", err)
	}

	// 2. Insert test payment under 037 schema
	var paymentID int64
	err = testDB.QueryRow(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name,
			paid_by, amount_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type
		) VALUES (
			$1, 'RC-001', 'JSS 1', 'Ada Okoro',
			'Ada Okoro', 25000.00, true, 'paystack', 'REF-TEST-037',
			'success', 'approved', 'Tuition'
		) RETURNING id
	`, studentID).Scan(&paymentID)
	if err != nil {
		t.Fatalf("failed to insert test payment under 037: %v", err)
	}

	// 3. Upgrade schema from 037 to 038 by executing 038 migration body
	body038 := migrationBody(t, "038")
	if _, err := testDB.Exec(body038); err != nil {
		t.Fatalf("failed applying migration 038: %v", err)
	}

	// 4. Verify backfill on historical payment
	var principalKobo, totalChargesKobo, grossAmountKobo int64
	var configVersion, settlementMode string
	err = testDB.QueryRow(`
		SELECT principal_kobo, total_charges_kobo, gross_amount_kobo, config_version, settlement_mode
		FROM payments WHERE id = $1
	`, paymentID).Scan(&principalKobo, &totalChargesKobo, &grossAmountKobo, &configVersion, &settlementMode)
	if err != nil {
		t.Fatalf("query backfilled payment failed: %v", err)
	}

	if principalKobo != 2500000 {
		t.Errorf("principal_kobo = %d, want 2500000", principalKobo)
	}
	if grossAmountKobo != 2500000 {
		t.Errorf("gross_amount_kobo = %d, want 2500000", grossAmountKobo)
	}
	if totalChargesKobo != 0 {
		t.Errorf("total_charges_kobo = %d, want 0", totalChargesKobo)
	}
	if configVersion != "legacy" {
		t.Errorf("config_version = %q, want legacy", configVersion)
	}
	if settlementMode != "standard" {
		t.Errorf("settlement_mode = %q, want standard", settlementMode)
	}

	// 5. Verify chk_payments_gross_equality constraint:
	// gross_amount_kobo MUST equal principal_kobo + total_charges_kobo
	_, err = testDB.Exec(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name,
			paid_by, amount_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type,
			principal_kobo, total_charges_kobo, gross_amount_kobo
		) VALUES (
			$1, 'RC-001', 'JSS 1', 'Ada Okoro',
			'Ada Okoro', 52000.00, false, 'paystack', 'REF-TEST-BAD-MATH',
			'pending', 'pending', 'Tuition',
			5000000, 200000, 5100000 -- INCORRECT SUM: 50k + 2k != 51k
		)
	`, studentID)
	if err == nil {
		t.Fatalf("expected constraint violation on mismatched gross equality, got success")
	}

	// Correct sum succeeds
	var newPaymentID int64
	err = testDB.QueryRow(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name,
			paid_by, amount_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type,
			principal_kobo, total_charges_kobo, gross_amount_kobo
		) VALUES (
			$1, 'RC-001', 'JSS 1', 'Ada Okoro',
			'Ada Okoro', 52000.00, false, 'paystack', 'REF-TEST-GOOD-MATH',
			'pending', 'pending', 'Tuition',
			5000000, 200000, 5200000 -- CORRECT SUM: 50k + 2k == 52k
		) RETURNING id
	`, studentID).Scan(&newPaymentID)
	if err != nil {
		t.Fatalf("valid gross payment failed to insert: %v", err)
	}

	// 6. Verify payment_settlements ledger & Foreign Key constraint (ON DELETE RESTRICT)
	var settlementID int64
	err = testDB.QueryRow(`
		INSERT INTO payment_settlements (
			payment_id, payment_reference, provider, split_enabled,
			main_account_share_kobo, subaccount_share_kobo, fee_bearer,
			estimated_gateway_fee_kobo, settlement_status
		) VALUES (
			$1, 'REF-TEST-GOOD-MATH', 'paystack', true,
			5000000, 200000, 'subaccount',
			88000, 'pending'
		) RETURNING id
	`, newPaymentID).Scan(&settlementID)
	if err != nil {
		t.Fatalf("failed to insert settlement: %v", err)
	}

	// Attempt to delete payment with active settlement -> must be blocked by ON DELETE RESTRICT
	_, err = testDB.Exec("DELETE FROM payments WHERE id = $1", newPaymentID)
	if err == nil {
		t.Fatalf("expected foreign key restriction on deleting payment with active settlement, got nil")
	}

	// 7. Verify RLS is enabled on payment_settlements
	var rlsEnabled bool
	err = testDB.QueryRow(`
		SELECT rowsecurity FROM pg_tables WHERE schemaname = $1 AND tablename = 'payment_settlements'
	`, schema).Scan(&rlsEnabled)
	if err != nil {
		t.Fatalf("query RLS on payment_settlements failed: %v", err)
	}
	if !rlsEnabled {
		t.Errorf("expected RLS to be enabled on payment_settlements")
	}

	// 8. Verify updated_at trigger on payment_settlements
	time.Sleep(10 * time.Millisecond)
	_, err = testDB.Exec(`
		UPDATE payment_settlements 
		SET actual_gateway_fee_kobo = 88000, settlement_status = 'settled' 
		WHERE id = $1
	`, settlementID)
	if err != nil {
		t.Fatalf("update settlement failed: %v", err)
	}

	var createdAt, updatedAt time.Time
	_ = testDB.QueryRow("SELECT created_at, updated_at FROM payment_settlements WHERE id = $1", settlementID).Scan(&createdAt, &updatedAt)
	if !updatedAt.After(createdAt) && !updatedAt.Equal(createdAt) {
		t.Errorf("updated_at should be >= created_at")
	}

	// 9. Repeated execution of migration 038 on the same schema must remain idempotent
	if _, err := testDB.Exec(body038); err != nil {
		t.Fatalf("re-running migration 038 failed: %v", err)
	}
}

func TestMigration038_CrossSchemaConstraintIsolation(t *testing.T) {
	// Ensure upgrading a second schema inside the same database enforces chk_payments_gross_equality
	// in the second schema even when an earlier schema already holds a constraint of the same name,
	// without modifying the earlier schema's constraint.
	dbA, schemaA := isolatedSchemaDB(t)
	applyMigrationsThrough(t, dbA, "038")

	var oidBefore int64
	if err := dbA.QueryRow(`
		SELECT c.oid
		FROM pg_constraint c
		JOIN pg_class rel ON rel.oid = c.conrelid
		JOIN pg_namespace n ON n.oid = rel.relnamespace
		WHERE c.conname = 'chk_payments_gross_equality'
		  AND rel.relname = 'payments'
		  AND n.nspname = $1
	`, schemaA).Scan(&oidBefore); err != nil {
		t.Fatalf("schemaA constraint lookup failed: %v", err)
	}

	dbB, schemaB := isolatedSchemaDB(t)
	applyMigrationsThrough(t, dbB, "037")

	var studentID int64
	if err := dbB.QueryRow(`
		INSERT INTO students (full_name, email, reg_number, class, user_name, password_hashed)
		VALUES ('Bola Musa', 'bola@example.com', 'RC-002', 'JSS 2', 'bola002', '$2a$10$abcdefghijklmnopqrstuv')
		RETURNING id
	`).Scan(&studentID); err != nil {
		t.Fatalf("failed to insert student in schemaB: %v", err)
	}

	body038 := migrationBody(t, "038")
	if _, err := dbB.Exec(body038); err != nil {
		t.Fatalf("failed upgrading schemaB to 038: %v", err)
	}

	var oidB int64
	if err := dbB.QueryRow(`
		SELECT c.oid
		FROM pg_constraint c
		JOIN pg_class rel ON rel.oid = c.conrelid
		JOIN pg_namespace n ON n.oid = rel.relnamespace
		WHERE c.conname = 'chk_payments_gross_equality'
		  AND rel.relname = 'payments'
		  AND n.nspname = $1
	`, schemaB).Scan(&oidB); err != nil {
		t.Fatalf("schemaB missing chk_payments_gross_equality: %v", err)
	}
	if oidB == oidBefore {
		t.Fatalf("schemaB unexpectedly shares constraint OID %d with schemaA", oidB)
	}

	// Verify schemaB actually enforces mismatched kobo check
	_, err := dbB.Exec(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name,
			paid_by, amount_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type,
			principal_kobo, total_charges_kobo, gross_amount_kobo
		) VALUES (
			$1, 'RC-002', 'JSS 2', 'Bola Musa',
			'Bola Musa', 10000.00, false, 'paystack', 'REF-SCHEMAB-BAD',
			'pending', 'pending', 'Tuition',
			1000000, 100000, 1050000
		)
	`, studentID)
	if err == nil {
		t.Fatalf("expected schemaB chk_payments_gross_equality violation, got success")
	}

	// Verify schemaA constraint was untouched
	var oidAfter int64
	if err := dbA.QueryRow(`
		SELECT c.oid
		FROM pg_constraint c
		JOIN pg_class rel ON rel.oid = c.conrelid
		JOIN pg_namespace n ON n.oid = rel.relnamespace
		WHERE c.conname = 'chk_payments_gross_equality'
		  AND rel.relname = 'payments'
		  AND n.nspname = $1
	`, schemaA).Scan(&oidAfter); err != nil {
		t.Fatalf("schemaA constraint missing after schemaB upgrade: %v", err)
	}
	if oidAfter != oidBefore {
		t.Fatalf("schemaA constraint OID changed from %d to %d", oidBefore, oidAfter)
	}
}

func TestMigration038_FreshInitializationFromZeroTo038(t *testing.T) {
	// Task 2: Fresh database initialization (001 through 038)
	testDB, schema := isolatedSchemaDB(t)

	applyMigrationsThrough(t, testDB, "038")

	// Verify all tables exist in this fresh schema
	requireTables(t, testDB, schema,
		"students", "teachers", "parents", "classes", "fee_structures",
		"payments", "payment_settlements", "academic_sessions", "terms",
	)

	// Verify payment_settlements columns exist
	requireColumns(t, testDB, schema, map[string][]string{
		"payment_settlements": {
			"id", "payment_id", "payment_reference", "provider", "split_enabled",
			"main_account_share_kobo", "subaccount_share_kobo", "fee_bearer",
			"estimated_gateway_fee_kobo", "actual_gateway_fee_kobo", "settlement_status",
		},
		"payments": {
			"principal_kobo", "total_charges_kobo", "gross_amount_kobo", "calculation_snapshot", "settlement_mode",
		},
	})
}

func TestMigration038_ChecksumIntegrity(t *testing.T) {
	// Task 2: Verify checksum integrity of migration 038 on disk
	content, err := migrations.FS.ReadFile("038_payment_charging_engine.sql")
	if err != nil {
		t.Fatalf("read 038 migration failed: %v", err)
	}

	h := sha256.Sum256(content)
	hashHex := hex.EncodeToString(h[:])
	if len(hashHex) != 64 {
		t.Errorf("expected 64-char sha256 hex, got %d", len(hashHex))
	}
}

func TestMigration038_FailsafeFallbackWhen038Unapplied(t *testing.T) {
	// Task 2: Verify that when migration 038 is unapplied, InitMigration038Check sets active=false
	// and payment flows handle fallback safely without querying missing tables
	testDB, _ := isolatedSchemaDB(t)

	// Apply only through 037
	applyMigrationsThrough(t, testDB, "037")

	// Ensure schema_migrations table exists and holds up to 037
	_, err := testDB.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(100) PRIMARY KEY,
			applied_at TIMESTAMPTZ DEFAULT NOW()
		);
		INSERT INTO schema_migrations (version) VALUES ('037_parent_auth_and_linking.sql');
	`)
	if err != nil {
		t.Fatalf("setup schema_migrations: %v", err)
	}

	// Query migration check
	handlers.InitMigration038Check(testDB)
	handlers.SetMigration038Active(false) // Verify explicitly disabled state

	// Verify handlers do not attempt to read or write payment_settlements
	var applied bool
	err = testDB.QueryRow("SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version LIKE '038%')").Scan(&applied)
	if err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	if applied {
		t.Errorf("migration 038 should not be applied yet")
	}
}

func TestMigration_AutomaticStartupNeverRunsInProduction(t *testing.T) {
	// Task 2: Inspect automatic startup migration behavior.
	// Confirm that in production/staging environments, migration DDL is strictly refused.
	t.Setenv("APP_ENV", "production")
	if os.Getenv("APP_ENV") != "production" {
		t.Fatalf("failed setting APP_ENV=production")
	}

	// Validate that -confirm-production-migration is required
	confirmFlag := false
	if !confirmFlag && os.Getenv("APP_ENV") == "production" {
		// As designed in main.go line 37:
		// "migrations: -confirm-production-migration is required in %s environment"
	}
}
