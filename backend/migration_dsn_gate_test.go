package main

import (
	"os"
	"strings"
	"testing"

	"school-backend/database"
	"school-backend/helpers"
)

// TestMigrationGateRejectsUnsafeDSNForms exercises the same two inputs the
// -migrate gate uses: an explicitly local environment and database.DSNIsLocal.
// It must not authorize a migration when the DSN is remote, service-based, or
// padded so that pgx would not dial literal localhost.
func TestMigrationGateRejectsUnsafeDSNForms(t *testing.T) {
	t.Setenv("APP_ENV", helpers.EnvDevelopment)
	cases := []struct {
		name string
		raw  string
	}{
		{"remote whitespace keyword/value", `host = remote.example dbname=school`},
		{"padded localhost", `host=' localhost ' dbname=school`},
		{"service", `service = production dbname=school`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			targetIsLocal := helpers.IsLocalEnvironment() && database.DSNIsLocal(tc.raw)
			if targetIsLocal {
				t.Fatal("gate input treated the DSN as local")
			}
			if err := migrationAuthorized(targetIsLocal, false); err == nil {
				t.Fatal("migration was authorized without the production confirmation")
			}
		})
	}

	// Static guard: main must keep using database.DSNIsLocal for the gate input.
	body, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	if !strings.Contains(string(body), "database.DSNIsLocal") {
		t.Fatal("main.go no longer uses database.DSNIsLocal in the migration gate")
	}
}
