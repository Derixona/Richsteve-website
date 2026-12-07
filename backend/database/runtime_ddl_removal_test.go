package database

import (
	"os"
	"strings"
	"testing"
)

// TestRuntimeStartupPerformsNoDDL is the static guard for Checkpoint 4 C1's
// removal of runtime schema creation. The test fails if a startup path starts
// calling an Ensure* helper again, if those helpers reintroduce DDL, or if the
// old environment-controlled fallback switch comes back.
func TestRuntimeStartupPerformsNoDDL(t *testing.T) {
	files := map[string][]string{
		"db.go": {
			"EnsureSessionTable",
			"EnsureAdminCredentialsTable",
			"EnsureAcademicManagementTables",
			"RuntimeSchemaFallbackEnabled",
			"CREATE TABLE",
			"ALTER TABLE",
		},
		"../main.go": {
			"EnsureSessionTable",
			"EnsureAdminCredentialsTable",
			"EnsureAcademicManagementTables",
			"RuntimeSchemaFallbackEnabled",
		},
		"../helpers/token.go": {
			"EnsureSessionTable",
			"RuntimeSchemaFallbackEnabled",
			"CREATE TABLE",
			"ALTER TABLE",
		},
		"../helpers/admin_credentials.go": {
			"EnsureAdminCredentialsTable",
			"RuntimeSchemaFallbackEnabled",
			"CREATE TABLE",
			"ALTER TABLE",
		},
		"../helpers/deployment_config.go": {
			"RuntimeSchemaFallbackEnabled",
			"DISABLE_RUNTIME_SCHEMA_FALLBACK",
		},
		"../helpers/academic_management.go": {
			"EnsureAcademicManagementTables",
			"RuntimeSchemaFallbackEnabled",
			"CREATE TABLE",
			"ALTER TABLE",
		},
	}
	for path, forbidden := range files {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for _, needle := range forbidden {
			if strings.Contains(string(body), needle) {
				t.Errorf("%s still contains %q; runtime startup must not create or alter schema", path, needle)
			}
		}
	}
}

// TestMigrationsRemainResponsibleForSchema proves the migration command still
// owns schema creation and is the only path that executes migration files.
func TestMigrationsRemainResponsibleForSchema(t *testing.T) {
	body, err := os.ReadFile("migrate.go")
	if err != nil {
		t.Fatalf("read migrate.go: %v", err)
	}
	for _, required := range []string{
		"func RunMigrations",
		"CREATE TABLE IF NOT EXISTS schema_migrations",
		"tx.Exec(file.body)",
	} {
		if !strings.Contains(string(body), required) {
			t.Errorf("migrate.go no longer contains %q", required)
		}
	}
}
