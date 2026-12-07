package database

import (
	"strings"
	"testing"

	"school-backend/handlers"
	"school-backend/services"
)

func TestMigration040_StartupCompatibility_PostgreSQL(t *testing.T) {
	t.Cleanup(func() { handlers.SetMigration040Active(false) })

	t.Run("outdated schema at 039 fails safely without running migrations", func(t *testing.T) {
		testDB, _ := isolatedSchemaDB(t)
		if err := RunMigrationsUpTo(testDB, "039"); err != nil {
			t.Fatalf("RunMigrationsUpTo 039: %v", err)
		}

		err := handlers.InitMigration040Check(testDB)
		if err == nil {
			t.Fatal("expected InitMigration040Check to fail on 039 schema")
		}
		if !strings.Contains(err.Error(), "040") || !strings.Contains(err.Error(), "-migrate") {
			t.Fatalf("expected actionable 040/-migrate error, got: %v", err)
		}
		if services.IsMigration040Active() {
			t.Fatal("expected services.IsMigration040Active() = false on outdated schema")
		}

		// Verify startup check never silently ran migration 040.
		pending, pErr := PendingMigrations(testDB)
		if pErr != nil {
			t.Fatalf("PendingMigrations: %v", pErr)
		}
		if len(pending) != 1 || !strings.HasPrefix(pending[0], "040_") {
			t.Fatalf("expected 040 to remain pending (no silent startup migration), got: %v", pending)
		}
	})

	t.Run("migrated schema through 040 passes and detects dropped function", func(t *testing.T) {
		testDB, _ := isolatedSchemaDB(t)
		if err := RunMigrations(testDB); err != nil {
			t.Fatalf("RunMigrations: %v", err)
		}

		if err := handlers.InitMigration040Check(testDB); err != nil {
			t.Fatalf("InitMigration040Check failed on migrated 040 schema: %v", err)
		}
		if !services.IsMigration040Active() {
			t.Fatal("expected services.IsMigration040Active() = true")
		}

		// Verify tampering/missing refund function is caught cleanly.
		if _, err := testDB.Exec(`DROP FUNCTION fn_create_refund_case(BIGINT, VARCHAR, VARCHAR, VARCHAR, BIGINT, BIGINT, BIGINT, BIGINT, VARCHAR, VARCHAR, TIMESTAMPTZ, CHAR, TEXT, VARCHAR, VARCHAR, JSONB)`); err != nil {
			t.Fatalf("drop fn_create_refund_case: %v", err)
		}
		err := handlers.InitMigration040Check(testDB)
		if err == nil {
			t.Fatal("expected InitMigration040Check to fail when fn_create_refund_case is missing")
		}
		if !strings.Contains(err.Error(), "fn_create_refund_case") {
			t.Fatalf("expected missing fn_create_refund_case in error, got: %v", err)
		}
		if services.IsMigration040Active() {
			t.Fatal("expected services.IsMigration040Active() = false after failed check")
		}
	})
}
