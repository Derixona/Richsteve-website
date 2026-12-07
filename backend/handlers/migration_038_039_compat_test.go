package handlers

import (
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func setMigration038ForTest(t *testing.T, active bool) {
	t.Helper()
	SetMigration038Active(active)
	t.Cleanup(func() { SetMigration038Active(false) })
}

func setMigration039ForTest(t *testing.T, active bool) {
	t.Helper()
	SetMigration039Active(active)
	t.Cleanup(func() { SetMigration039Active(false) })
}

func expectExactLedger(mock sqlmock.Sqlmock, version string, applied bool) {
	mock.ExpectQuery(regexp.QuoteMeta(migrationVersionLedgerQuery)).
		WithArgs(version).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(applied))
}

func expectLedgerError(mock sqlmock.Sqlmock, version string) {
	mock.ExpectQuery(regexp.QuoteMeta(migrationVersionLedgerQuery)).
		WithArgs(version).
		WillReturnError(errMigrationLedgerUnavailable)
}

var errMigrationLedgerUnavailable = &migrationTestError{"ledger unavailable"}

type migrationTestError struct{ msg string }

func (e *migrationTestError) Error() string { return e.msg }

func migration038ColumnRows(omit string) *sqlmock.Rows {
	notNull := map[string]bool{
		"principal_kobo":    true,
		"gross_amount_kobo": true,
		"currency":          true,
	}
	rows := sqlmock.NewRows([]string{"relname", "attname", "attnotnull"})
	for _, name := range migration038PaymentColumns {
		if omit == "payments."+name {
			continue
		}
		rows.AddRow("payments", name, notNull[name])
	}
	for _, name := range migration038SettlementColumns {
		if omit == "payment_settlements."+name {
			continue
		}
		rows.AddRow("payment_settlements", name, false)
	}
	return rows
}

func migration039ColumnRows(omit string) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"relname", "attname", "attnotnull"})
	for _, name := range migration039PaymentColumns {
		if omit == "payments."+name {
			continue
		}
		rows.AddRow("payments", name, false)
	}
	return rows
}

func nameRows(names []string, omit string) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"name"})
	for _, name := range names {
		if name == omit {
			continue
		}
		rows.AddRow(name)
	}
	return rows
}

func objectRows(objects []string, omit string) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"table", "name"})
	for _, object := range objects {
		if object == omit {
			continue
		}
		table, name, ok := strings.Cut(object, ".")
		if !ok {
			continue
		}
		rows.AddRow(table, name)
	}
	return rows
}

func expectMigrationColumns(mock sqlmock.Sqlmock, rows *sqlmock.Rows) {
	mock.ExpectQuery(regexp.QuoteMeta(migrationColumnsQuery)).WillReturnRows(rows)
}

func expectMigrationNames(mock sqlmock.Sqlmock, query string, names []string, omit string) {
	mock.ExpectQuery(regexp.QuoteMeta(query)).WillReturnRows(nameRows(names, omit))
}

func expectMigrationObjects(mock sqlmock.Sqlmock, query string, objects []string, omit string) {
	mock.ExpectQuery(regexp.QuoteMeta(query)).WillReturnRows(objectRows(objects, omit))
}

func expectMigrationRLS(mock sqlmock.Sqlmock, enabled bool) {
	mock.ExpectQuery(regexp.QuoteMeta(migrationSettlementRLSQuery)).
		WillReturnRows(sqlmock.NewRows([]string{"relrowsecurity"}).AddRow(enabled))
}

func expect038ThroughColumns(t *testing.T, mock sqlmock.Sqlmock, omitColumn string) {
	t.Helper()
	expectExactLedger(mock, migration038Version, true)
	expectMigrationColumns(mock, migration038ColumnRows(omitColumn))
}

func expect038ThroughConstraints(t *testing.T, mock sqlmock.Sqlmock, omitConstraint string) {
	t.Helper()
	expect038ThroughColumns(t, mock, "")
	expectMigrationObjects(mock, migrationConstraintsQuery, migration038Constraints, omitConstraint)
}

func expect038ThroughFunctions(t *testing.T, mock sqlmock.Sqlmock, omitFunction string) {
	t.Helper()
	expect038ThroughConstraints(t, mock, "")
	expectMigrationNames(mock, migration038FunctionsQuery, migration038Functions, omitFunction)
}

func expect038ThroughTriggers(t *testing.T, mock sqlmock.Sqlmock, omitTrigger string) {
	t.Helper()
	expect038ThroughFunctions(t, mock, "")
	expectMigrationObjects(mock, migrationTriggersQuery, migration038Triggers, omitTrigger)
}

func expect038ThroughIndexes(t *testing.T, mock sqlmock.Sqlmock, omitIndex string) {
	t.Helper()
	expect038ThroughTriggers(t, mock, "")
	expectMigrationNames(mock, migrationIndexesQuery, migration038Indexes, omitIndex)
}

func expect038Success(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	expect038ThroughIndexes(t, mock, "")
	expectMigrationRLS(mock, true)
}

func expect039ThroughColumns(t *testing.T, mock sqlmock.Sqlmock, omitColumn string) {
	t.Helper()
	expectExactLedger(mock, migration039Version, true)
	expectMigrationColumns(mock, migration039ColumnRows(omitColumn))
}

func expect039ThroughConstraints(t *testing.T, mock sqlmock.Sqlmock, omitConstraint string) {
	t.Helper()
	expect039ThroughColumns(t, mock, "")
	expectMigrationObjects(mock, migrationConstraintsQuery, migration039Constraints, omitConstraint)
}

func expect039Success(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	expect039ThroughConstraints(t, mock, "")
	expectMigrationNames(mock, migrationIndexesQuery, migration039Indexes, "")
}

func TestInitMigration038Check_FailClosed(t *testing.T) {
	t.Run("nil database", func(t *testing.T) {
		setMigration038ForTest(t, true)
		if err := InitMigration038Check(nil); err == nil {
			t.Fatal("nil database was accepted")
		}
		if isMigration038Applied(nil) {
			t.Fatal("flag remained true after nil database")
		}
	})

	t.Run("ledger query error", func(t *testing.T) {
		setMigration038ForTest(t, true)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expectLedgerError(mock, migration038Version)

		if err := InitMigration038Check(db); err == nil {
			t.Fatal("ledger query error was accepted")
		}
		if isMigration038Applied(db) {
			t.Fatal("flag remained true after ledger query error")
		}
	})

	t.Run("catalog query error", func(t *testing.T) {
		setMigration038ForTest(t, true)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expectExactLedger(mock, migration038Version, true)
		mock.ExpectQuery(regexp.QuoteMeta(migrationColumnsQuery)).WillReturnError(errMigrationLedgerUnavailable)

		if err := InitMigration038Check(db); err == nil {
			t.Fatal("catalog query error was accepted")
		}
		if isMigration038Applied(db) {
			t.Fatal("flag remained true after catalog query error")
		}
	})

	t.Run("exact version absent", func(t *testing.T) {
		setMigration038ForTest(t, true)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expectExactLedger(mock, migration038Version, false)

		if err := InitMigration038Check(db); err == nil {
			t.Fatal("absent exact version was accepted")
		}
		if isMigration038Applied(db) {
			t.Fatal("flag remained true after absent version")
		}
	})

	t.Run("prefix-only row is not an exact match", func(t *testing.T) {
		setMigration038ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		// The expectation itself proves the query is parameterized by the exact
		// version, not a LIKE prefix.
		expectExactLedger(mock, migration038Version, false)

		if err := InitMigration038Check(db); err == nil {
			t.Fatal("absence of the exact version was accepted")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unexpected SQL: %v", err)
		}
	})

	t.Run("missing payment column", func(t *testing.T) {
		setMigration038ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expect038ThroughColumns(t, mock, "payments.principal_kobo")

		err = InitMigration038Check(db)
		if err == nil || !strings.Contains(err.Error(), "payments.principal_kobo") {
			t.Fatalf("missing column error = %v", err)
		}
		if isMigration038Applied(db) {
			t.Fatal("flag became true after missing column")
		}
	})

	t.Run("required NOT NULL property missing", func(t *testing.T) {
		setMigration038ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		rows := sqlmock.NewRows([]string{"relname", "attname", "attnotnull"})
		for _, name := range migration038PaymentColumns {
			notNull := name == "gross_amount_kobo" || name == "currency"
			rows.AddRow("payments", name, notNull)
		}
		for _, name := range migration038SettlementColumns {
			rows.AddRow("payment_settlements", name, false)
		}
		expectExactLedger(mock, migration038Version, true)
		expectMigrationColumns(mock, rows)

		err = InitMigration038Check(db)
		if err == nil || !strings.Contains(err.Error(), "principal_kobo (NOT NULL)") {
			t.Fatalf("NOT NULL error = %v", err)
		}
		if isMigration038Applied(db) {
			t.Fatal("flag became true after NOT NULL failure")
		}
	})

	t.Run("missing settlement column", func(t *testing.T) {
		setMigration038ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expect038ThroughColumns(t, mock, "payment_settlements.main_account_share_kobo")

		err = InitMigration038Check(db)
		if err == nil || !strings.Contains(err.Error(), "payment_settlements.main_account_share_kobo") {
			t.Fatalf("missing settlement column error = %v", err)
		}
	})

	t.Run("missing constraint", func(t *testing.T) {
		setMigration038ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expect038ThroughConstraints(t, mock, "payments.chk_payments_gross_equality")

		err = InitMigration038Check(db)
		if err == nil || !strings.Contains(err.Error(), "constraint payments.chk_payments_gross_equality") {
			t.Fatalf("missing constraint error = %v", err)
		}
	})

	t.Run("missing function", func(t *testing.T) {
		setMigration038ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expect038ThroughFunctions(t, mock, "trg_payments_sync_kobo")

		err = InitMigration038Check(db)
		if err == nil || !strings.Contains(err.Error(), "function trg_payments_sync_kobo") {
			t.Fatalf("missing function error = %v", err)
		}
	})

	t.Run("missing trigger", func(t *testing.T) {
		setMigration038ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expect038ThroughTriggers(t, mock, "payment_settlements.trg_payment_settlements_updated_at")

		err = InitMigration038Check(db)
		if err == nil || !strings.Contains(err.Error(), "trigger payment_settlements.trg_payment_settlements_updated_at") {
			t.Fatalf("missing trigger error = %v", err)
		}
	})

	t.Run("missing index", func(t *testing.T) {
		setMigration038ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expect038ThroughIndexes(t, mock, "idx_payment_settlements_ref")

		err = InitMigration038Check(db)
		if err == nil || !strings.Contains(err.Error(), "index idx_payment_settlements_ref") {
			t.Fatalf("missing index error = %v", err)
		}
	})

	t.Run("RLS disabled", func(t *testing.T) {
		setMigration038ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expect038ThroughIndexes(t, mock, "")
		expectMigrationRLS(mock, false)

		err = InitMigration038Check(db)
		if err == nil || !strings.Contains(err.Error(), "row-level security") {
			t.Fatalf("RLS error = %v", err)
		}
		if isMigration038Applied(db) {
			t.Fatal("flag became true after RLS failure")
		}
	})

	t.Run("success sets flag", func(t *testing.T) {
		setMigration038ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expect038Success(t, mock)

		if err := InitMigration038Check(db); err != nil {
			t.Fatalf("InitMigration038Check: %v", err)
		}
		if !isMigration038Applied(db) {
			t.Fatal("flag was not set after success")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unexpected SQL: %v", err)
		}
	})
}

func TestInitMigration039Check_FailClosed(t *testing.T) {
	t.Run("nil database", func(t *testing.T) {
		setMigration039ForTest(t, true)
		if err := InitMigration039Check(nil); err == nil {
			t.Fatal("nil database was accepted")
		}
		if isMigration039Applied(nil) {
			t.Fatal("flag remained true after nil database")
		}
	})

	t.Run("ledger query error", func(t *testing.T) {
		setMigration039ForTest(t, true)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expectLedgerError(mock, migration039Version)

		if err := InitMigration039Check(db); err == nil {
			t.Fatal("ledger query error was accepted")
		}
		if isMigration039Applied(db) {
			t.Fatal("flag remained true after ledger query error")
		}
	})

	t.Run("exact version absent", func(t *testing.T) {
		setMigration039ForTest(t, true)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expectExactLedger(mock, migration039Version, false)

		if err := InitMigration039Check(db); err == nil {
			t.Fatal("absent exact version was accepted")
		}
		if isMigration039Applied(db) {
			t.Fatal("flag remained true after absent version")
		}
	})

	t.Run("prefix-only row is not an exact match", func(t *testing.T) {
		setMigration039ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expectExactLedger(mock, migration039Version, false)

		if err := InitMigration039Check(db); err == nil {
			t.Fatal("absence of the exact version was accepted")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unexpected SQL: %v", err)
		}
	})

	t.Run("missing payment column", func(t *testing.T) {
		setMigration039ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expect039ThroughColumns(t, mock, "payments.idempotency_key")

		err = InitMigration039Check(db)
		if err == nil || !strings.Contains(err.Error(), "payments.idempotency_key") {
			t.Fatalf("missing column error = %v", err)
		}
		if isMigration039Applied(db) {
			t.Fatal("flag became true after missing column")
		}
	})

	t.Run("missing constraint", func(t *testing.T) {
		setMigration039ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expect039ThroughConstraints(t, mock, "payments.chk_payments_init_state")

		err = InitMigration039Check(db)
		if err == nil || !strings.Contains(err.Error(), "constraint payments.chk_payments_init_state") {
			t.Fatalf("missing constraint error = %v", err)
		}
	})

	t.Run("missing index", func(t *testing.T) {
		setMigration039ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expect039ThroughConstraints(t, mock, "")
		expectMigrationNames(mock, migrationIndexesQuery, migration039Indexes, "idx_payments_student_idempotency_key")

		err = InitMigration039Check(db)
		if err == nil || !strings.Contains(err.Error(), "index idx_payments_student_idempotency_key") {
			t.Fatalf("missing index error = %v", err)
		}
	})

	t.Run("success sets flag", func(t *testing.T) {
		setMigration039ForTest(t, false)
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()
		expect039Success(t, mock)

		if err := InitMigration039Check(db); err != nil {
			t.Fatalf("InitMigration039Check: %v", err)
		}
		if !isMigration039Applied(db) {
			t.Fatal("flag was not set after success")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unexpected SQL: %v", err)
		}
	})
}
