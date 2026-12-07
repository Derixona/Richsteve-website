package database

import (
	"testing"

	"school-backend/handlers"
)

func TestMigration039_UpgradePreservesLegacyAndEnforcesScopeIndexes(t *testing.T) {
	testDB, schema := isolatedSchemaDB(t)
	applyMigrationsThrough(t, testDB, "038")

	// Deactivate seeded active sessions so synthetic test data stays deterministic.
	if _, err := testDB.Exec(`UPDATE academic_sessions SET status = 'inactive' WHERE status = 'active'`); err != nil {
		t.Fatalf("deactivate active sessions: %v", err)
	}

	var sessionID, termID, student1ID, student2ID int64
	if err := testDB.QueryRow(`INSERT INTO academic_sessions (name, status) VALUES ('2026/2027-M039', 'active') RETURNING id`).Scan(&sessionID); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	if err := testDB.QueryRow(`INSERT INTO terms (name, session_id, status) VALUES ('First Term', $1, 'active') RETURNING id`, sessionID).Scan(&termID); err != nil {
		t.Fatalf("insert term: %v", err)
	}
	if err := testDB.QueryRow(`
		INSERT INTO students (full_name, email, reg_number, class, user_name, password_hashed)
		VALUES ('Ada Okoro', 'ada039@example.com', 'RC-039-1', 'JSS 1', 'ada039_1', 'hash')
		RETURNING id
	`).Scan(&student1ID); err != nil {
		t.Fatalf("insert student1: %v", err)
	}
	if err := testDB.QueryRow(`
		INSERT INTO students (full_name, email, reg_number, class, user_name, password_hashed)
		VALUES ('Bisi Ade', 'bisi039@example.com', 'RC-039-2', 'JSS 1', 'bisi039_2', 'hash')
		RETURNING id
	`).Scan(&student2ID); err != nil {
		t.Fatalf("insert student2: %v", err)
	}

	// Historical pre-039 pending rows (init_state will remain NULL after upgrading to 039).
	for _, ref := range []string{"LEGACY-PEND-1", "LEGACY-PEND-2"} {
		if _, err := testDB.Exec(`
			INSERT INTO payments (
				student_id, student_reg_number, student_class, student_name, paid_by,
				amount_paid, payment_succeed, payment_method, payment_reference,
				payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
				principal_kobo, total_charges_kobo, gross_amount_kobo
			) VALUES (
				$1, 'RC-039-1', 'JSS 1', 'Ada Okoro', 'Ada Okoro',
				25000.00, FALSE, 'paystack', $2,
				'pending', 'pending', 'Tuition', $3, $4, 'paystack',
				2500000, 0, 2500000
			)
		`, student1ID, ref, sessionID, termID); err != nil {
			t.Fatalf("insert legacy pre-039 row %s: %v", ref, err)
		}
	}

	body039 := migrationBody(t, "039")
	if _, err := testDB.Exec(body039); err != nil {
		t.Fatalf("apply migration 039: %v", err)
	}

	requireColumns(t, testDB, schema, map[string][]string{
		"payments": {
			"init_state", "init_lease_expires_at", "idempotency_key", "authorization_url", "access_code",
		},
	})

	// Historical rows remain intact with NULL init_state.
	var nullCount int
	if err := testDB.QueryRow(`SELECT COUNT(*) FROM payments WHERE student_id = $1 AND init_state IS NULL`, student1ID).Scan(&nullCount); err != nil {
		t.Fatalf("count historical NULL init_state rows: %v", err)
	}
	if nullCount != 2 {
		t.Fatalf("historical init_state IS NULL count = %d, want 2", nullCount)
	}

	// CHECK constraint rejects unknown init_state values.
	if _, err := testDB.Exec(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, init_state
		) VALUES (
			$1, 'RC-039-1', 'JSS 1', 'Ada Okoro', 'Ada Okoro',
			25000.00, FALSE, 'paystack', 'BAD-STATE-1',
			'pending', 'pending', 'Tuition', $2, $3, 'paystack',
			2500000, 0, 2500000, 'bogus_state'
		)
	`, student1ID, sessionID, termID); err == nil {
		t.Fatal("expected CHECK constraint failure on bogus init_state")
	}

	// Active initializing row for (student1, session, term, 'Tuition').
	var activeID int64
	if err := testDB.QueryRow(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, init_state, idempotency_key
		) VALUES (
			$1, 'RC-039-1', 'JSS 1', 'Ada Okoro', 'Ada Okoro',
			25000.00, FALSE, 'paystack', 'M039-ACT-1',
			'pending', 'pending', 'Tuition', $2, $3, 'paystack',
			2500000, 0, 2500000, 'initializing', 'shared-key-1'
		) RETURNING id
	`, student1ID, sessionID, termID).Scan(&activeID); err != nil {
		t.Fatalf("insert active initializing row: %v", err)
	}

	// Second active row for same scope (even with different case 'tuition' & different key) MUST fail idx_payments_active_init_scope.
	if _, err := testDB.Exec(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, init_state, idempotency_key
		) VALUES (
			$1, 'RC-039-1', 'JSS 1', 'Ada Okoro', 'Ada Okoro',
			25000.00, FALSE, 'paystack', 'M039-ACT-2',
			'pending', 'pending', 'tuition', $2, $3, 'paystack',
			2500000, 0, 2500000, 'initializing', 'different-key-2'
		)
	`, student1ID, sessionID, termID); err == nil {
		t.Fatal("expected unique index violation on duplicate active scope initialization")
	}

	// Same idempotency_key for Student 2 is allowed (scoped per student).
	if _, err := testDB.Exec(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, init_state, idempotency_key
		) VALUES (
			$1, 'RC-039-2', 'JSS 1', 'Bisi Ade', 'Bisi Ade',
			25000.00, FALSE, 'paystack', 'M039-ACT-S2',
			'pending', 'pending', 'Tuition', $2, $3, 'paystack',
			2500000, 0, 2500000, 'initializing', 'shared-key-1'
		)
	`, student2ID, sessionID, termID); err != nil {
		t.Fatalf("same idempotency key for distinct student should succeed: %v", err)
	}

	// Same idempotency_key for Student 1 on a DIFFERENT fee fails idx_payments_student_idempotency_key.
	if _, err := testDB.Exec(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, init_state, idempotency_key
		) VALUES (
			$1, 'RC-039-1', 'JSS 1', 'Ada Okoro', 'Ada Okoro',
			10000.00, FALSE, 'paystack', 'M039-DUP-KEY-S1',
			'pending', 'pending', 'Development', $2, $3, 'paystack',
			1000000, 0, 1000000, 'initializing', 'shared-key-1'
		)
	`, student1ID, sessionID, termID); err == nil {
		t.Fatal("expected unique index violation on duplicate student idempotency_key")
	}

	// Transition activeID -> superseded/abandoned allows a new active initialization row.
	if _, err := testDB.Exec(`UPDATE payments SET init_state = 'superseded', payment_status = 'abandoned' WHERE id = $1`, activeID); err != nil {
		t.Fatalf("supersede activeID: %v", err)
	}
	if _, err := testDB.Exec(`
		INSERT INTO payments (
			student_id, student_reg_number, student_class, student_name, paid_by,
			amount_paid, payment_succeed, payment_method, payment_reference,
			payment_status, approval_status, fee_type, academic_session_id, term_id, gateway,
			principal_kobo, total_charges_kobo, gross_amount_kobo, init_state
		) VALUES (
			$1, 'RC-039-1', 'JSS 1', 'Ada Okoro', 'Ada Okoro',
			25000.00, FALSE, 'paystack', 'M039-ACT-NEW',
			'pending', 'pending', 'Tuition', $2, $3, 'paystack',
			2500000, 0, 2500000, 'initializing'
		)
	`, student1ID, sessionID, termID); err != nil {
		t.Fatalf("insert new attempt after supersede failed: %v", err)
	}

	// Re-running migration 039 must remain idempotent.
	if _, err := testDB.Exec(body039); err != nil {
		t.Fatalf("re-running migration 039 failed: %v", err)
	}
}

func TestMigration039_FreshInitAndDetection(t *testing.T) {
	testDB, schema := isolatedSchemaDB(t)
	applyMigrationsThrough(t, testDB, "039")

	requireTables(t, testDB, schema, "payments", "payment_settlements")
	requireColumns(t, testDB, schema, map[string][]string{
		"payments": {
			"init_state", "init_lease_expires_at", "idempotency_key", "authorization_url", "access_code",
		},
	})

	if _, err := testDB.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			checksum   TEXT NOT NULL DEFAULT '',
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		INSERT INTO schema_migrations (version, checksum)
		VALUES ('039_payment_initialization_lifecycle.sql', 'test')
		ON CONFLICT (version) DO NOTHING;
	`); err != nil {
		t.Fatalf("seed schema_migrations for 039 check: %v", err)
	}

	t.Cleanup(func() { handlers.SetMigration039Active(false) })
	handlers.SetMigration039Active(false)
	handlers.InitMigration039Check(testDB)

	var applied bool
	if err := testDB.QueryRow(`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version LIKE '039%')`).Scan(&applied); err != nil || !applied {
		t.Fatalf("expected 039 migration detected (applied=%v, err=%v)", applied, err)
	}
}
