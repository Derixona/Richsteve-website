package database

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func clearDatabaseEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		EnvDatabaseURL, EnvMigrationDatabaseURL,
		"DB_USER", "DB_PASSWORD", "DB_HOST", "DB_PORT", "DB_NAME", "DB_SSLMODE",
		"APP_ENV",
	} {
		t.Setenv(key, "")
	}
}

func completeLocalDBParts(t *testing.T, host string) {
	t.Helper()
	t.Setenv("DB_HOST", host)
	t.Setenv("DB_PORT", "5432")
	t.Setenv("DB_USER", "local-user")
	t.Setenv("DB_PASSWORD", "local-secret-value")
	t.Setenv("DB_NAME", "testdb")
	t.Setenv("DB_SSLMODE", "disable")
}

func TestRuntimeDSNUsesDatabaseURLOnly(t *testing.T) {
	clearDatabaseEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv(EnvDatabaseURL, "postgres://runtime-user:runtime-secret@db.example/school")
	t.Setenv(EnvMigrationDatabaseURL, "postgres://migrator-user:migrator-secret@migration.example/school")

	got, err := runtimeDSNFromEnv()
	if err != nil {
		t.Fatalf("runtimeDSNFromEnv: %v", err)
	}
	if got != "postgres://runtime-user:runtime-secret@db.example/school" {
		t.Fatalf("runtime DSN did not come from DATABASE_URL")
	}
	if strings.Contains(got, "migrator-secret") {
		t.Fatal("runtime DSN leaked the migration credential")
	}
}

func TestRuntimeDoesNotFallBackToMigrationDSN(t *testing.T) {
	clearDatabaseEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv(EnvMigrationDatabaseURL, "postgres://migrator:super-secret@migration.example/school")

	_, err := runtimeDSNFromEnv()
	if err == nil {
		t.Fatal("runtime accepted a migration-only configuration")
	}
	if !strings.Contains(err.Error(), EnvDatabaseURL) {
		t.Fatalf("error does not name DATABASE_URL: %v", err)
	}
	if strings.Contains(err.Error(), "super-secret") {
		t.Fatal("error exposed the migration password")
	}
}

func TestDeployedRuntimeRejectsDBParts(t *testing.T) {
	clearDatabaseEnv(t)
	t.Setenv("APP_ENV", "production")
	completeLocalDBParts(t, "127.0.0.1")

	_, err := runtimeDSNFromEnv()
	if err == nil {
		t.Fatal("deployed runtime accepted the DB_* fallback")
	}
	if !strings.Contains(err.Error(), "DB_*") {
		t.Fatalf("error does not explain the DB_* fallback rejection: %v", err)
	}
}

func TestLocalRuntimeAcceptsLoopbackDBParts(t *testing.T) {
	clearDatabaseEnv(t)
	t.Setenv("APP_ENV", "development")
	completeLocalDBParts(t, "127.0.0.1")

	got, err := runtimeDSNFromEnv()
	if err != nil {
		t.Fatalf("local loopback DB_* was refused: %v", err)
	}
	if !strings.Contains(got, "127.0.0.1") {
		t.Fatalf("local DSN does not name the loopback host")
	}
}

func TestLocalRuntimeRefusesRemoteDBParts(t *testing.T) {
	clearDatabaseEnv(t)
	t.Setenv("APP_ENV", "development")
	completeLocalDBParts(t, "db.example")

	_, err := runtimeDSNFromEnv()
	if err == nil {
		t.Fatal("local DB_* fallback accepted a remote host")
	}
	if !strings.Contains(err.Error(), "non-loopback") {
		t.Fatalf("error does not explain the non-loopback refusal: %v", err)
	}
	if strings.Contains(err.Error(), "local-secret-value") {
		t.Fatal("error exposed the local database password")
	}
}

func TestRuntimeRejectsMixedDatabaseConfiguration(t *testing.T) {
	clearDatabaseEnv(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv(EnvDatabaseURL, "postgres://u:p@127.0.0.1/testdb")
	completeLocalDBParts(t, "127.0.0.1")

	_, err := runtimeDSNFromEnv()
	if err == nil {
		t.Fatal("runtime accepted both DATABASE_URL and DB_*")
	}
	if !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("error does not explain the ambiguous configuration: %v", err)
	}
}

func TestMigrationDSNUsesMigrationVariableOnly(t *testing.T) {
	clearDatabaseEnv(t)
	t.Setenv(EnvDatabaseURL, "postgres://runtime-user:runtime-secret@db.example/school")
	t.Setenv(EnvMigrationDatabaseURL, "postgres://migrator-user:migrator-secret@migration.example/school")

	got, err := migrationDSNFromEnv()
	if err != nil {
		t.Fatalf("migrationDSNFromEnv: %v", err)
	}
	if got != "postgres://migrator-user:migrator-secret@migration.example/school" {
		t.Fatal("migration DSN did not come from MIGRATION_DATABASE_URL")
	}
}

func TestMigrationDoesNotFallBackToDatabaseURL(t *testing.T) {
	clearDatabaseEnv(t)
	t.Setenv(EnvDatabaseURL, "postgres://runtime-user:runtime-secret@db.example/school")

	_, err := migrationDSNFromEnv()
	if err == nil {
		t.Fatal("migration accepted DATABASE_URL as a fallback")
	}
	if !strings.Contains(err.Error(), EnvMigrationDatabaseURL) {
		t.Fatalf("error does not name MIGRATION_DATABASE_URL: %v", err)
	}
	if strings.Contains(err.Error(), "runtime-secret") {
		t.Fatal("error exposed the runtime password")
	}
}

func TestMigrationRequiresItsOwnVariable(t *testing.T) {
	clearDatabaseEnv(t)
	_, err := migrationDSNFromEnv()
	if err == nil {
		t.Fatal("migration started with no migration DSN")
	}
	if !strings.Contains(err.Error(), EnvMigrationDatabaseURL) {
		t.Fatalf("error does not name MIGRATION_DATABASE_URL: %v", err)
	}
}

func TestDSNIsLocalHandlesURLAndKeyValueFormats(t *testing.T) {
	cases := map[string]bool{
		"postgres://u:p@127.0.0.1:5432/testdb": true,
		"postgres://u:p@[::1]:5432/testdb":     true,
		"host=127.0.0.1 port=5432 dbname=x":    true,
		"host=/tmp port=5433 dbname=x":         true,
		"postgres://u:p@db.example/testdb":     false,
		"host=db.example dbname=x":             false,
		"not-a-dsn":                            false,
	}
	for raw, want := range cases {
		if got := DSNIsLocal(raw); got != want {
			t.Errorf("DSNIsLocal(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestTestBinaryConnectionPathRefusesUnverifiableAndRemoteDSNs(t *testing.T) {
	cases := []string{
		"postgres://u:p@db.example/testdb",
		"host=db.example dbname=testdb",
		"service=prod dbname=testdb",
		"not-a-dsn",
	}
	for _, raw := range cases {
		if err := refuseRemoteDatabaseInTestBinary(raw); err == nil {
			t.Errorf("test-binary connection path accepted %q", raw)
		}
	}
	for _, raw := range []string{
		"postgres://u:p@127.0.0.1:5432/testdb",
		"host=/tmp port=5433 dbname=testdb",
	} {
		if err := refuseRemoteDatabaseInTestBinary(raw); err != nil {
			t.Errorf("test-binary connection path refused local DSN %q: %v", raw, err)
		}
	}
}

// TestLocalityRejectsWhitespaceRemoteKeywordValueDSN is the C1-D01 regression
// for the migration gate: a valid pgx keyword/value DSN with whitespace around
// "=" must never be treated as a local target.
func TestLocalityRejectsWhitespaceRemoteKeywordValueDSN(t *testing.T) {
	clearDatabaseEnv(t)
	cases := []struct {
		name string
		raw  string
	}{
		{"spaces around both assignments", `host = remote.example dbname=school`},
		{"space after equals", `host= remote.example dbname=school`},
		{"space before equals", `host =remote.example dbname=school`},
		{"service", `service = production dbname=school`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if DSNIsLocal(tc.raw) {
				t.Fatal("remote/service DSN was classified local")
			}
		})
	}
}

func TestTestBinaryGuardRejectsWhitespaceRemoteKeywordValueDSN(t *testing.T) {
	cases := []string{
		`host = remote.example dbname=testdb`,
		`host= remote.example dbname=testdb`,
		`host =remote.example dbname=testdb`,
		`service = production dbname=testdb`,
	}
	for _, raw := range cases {
		if err := refuseRemoteDatabaseInTestBinary(raw); err == nil {
			t.Error("test-binary connection path accepted a remote/service keyword/value DSN")
		}
	}
}

// TestMigrationStatusReadOnlyTransaction proves the status path runs inside a
// transaction and issues only SELECTs (sqlmock fails on an unexpected Exec).
func TestMigrationStatusReadOnlyTransaction(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT to_regclass\('schema_migrations'\) IS NOT NULL`).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`SELECT version FROM schema_migrations`).
		WillReturnRows(sqlmock.NewRows([]string{"version"}))
	mock.ExpectRollback()

	pending, err := PendingMigrationsReadOnly(context.Background(), db)
	if err != nil {
		t.Fatalf("PendingMigrationsReadOnly: %v", err)
	}
	if len(pending) == 0 {
		t.Fatal("expected the empty ledger to report pending migrations")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected SQL in status path: %v", err)
	}
}

// TestMigrationStatusUsesMigrationDSNAndReadOnlyTx is a source-level assertion
// for the pieces sqlmock cannot observe: main must open the migration DSN for
// status, and the status helper must request a READ ONLY transaction.
func TestMigrationStatusUsesMigrationDSNAndReadOnlyTx(t *testing.T) {
	migrateBody, err := os.ReadFile("migrate.go")
	if err != nil {
		t.Fatalf("read migrate.go: %v", err)
	}
	if !strings.Contains(string(migrateBody), "sql.TxOptions{ReadOnly: true}") {
		t.Fatal("migration status does not request a READ ONLY transaction")
	}
	mainBody, err := os.ReadFile("../main.go")
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	if !strings.Contains(string(mainBody), "database.OpenMigrationDB()") {
		t.Fatal("main does not open the migration DSN")
	}
	if !strings.Contains(string(mainBody), "PendingMigrationsReadOnly") {
		t.Fatal("main does not use the read-only migration status path")
	}
}
