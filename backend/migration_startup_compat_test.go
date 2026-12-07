package main

import (
	"os"
	"strings"
	"testing"
)

// TestStartupMigrationChecksAreFatalBeforeWorkers is a database-independent
// source assertion for the startup ordering. The handler tests prove the checks
// return errors; this test proves main() checks those errors before the workers,
// router, and HTTP server are created. A full main() integration test would need
// a database and is intentionally not performed here.
func TestStartupMigrationChecksAreFatalBeforeWorkers(t *testing.T) {
	body, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	source := string(body)
	for _, want := range []string{
		"if err := handlers.InitMigration038Check(db); err != nil {",
		"if err := handlers.InitMigration039Check(db); err != nil {",
		"if err := handlers.InitMigration040Check(db); err != nil {",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("main.go does not fail closed on %q", want)
		}
	}

	check038 := strings.Index(source, "handlers.InitMigration038Check(db)")
	check039 := strings.Index(source, "handlers.InitMigration039Check(db)")
	check040 := strings.Index(source, "handlers.InitMigration040Check(db)")
	worker := strings.Index(source, "sms.StartWorker(db)")
	router := strings.Index(source, "newRouter(db)")
	if check038 < 0 || check039 < 0 || check040 < 0 || worker < 0 || router < 0 {
		t.Fatal("startup ordering markers were not found")
	}
	if check038 > worker || check039 > worker || check040 > worker ||
		check038 > router || check039 > router || check040 > router {
		t.Fatal("migration compatibility checks do not precede workers and router initialization")
	}

	// The 040 check must not be wrapped in a local-environment warning branch.
	verify := strings.Index(source, "database.VerifySchemaCurrent(db)")
	if verify < 0 || verify < check040 {
		t.Fatal("VerifySchemaCurrent marker not found after the 040 check")
	}
	block := source[check040:verify]
	if strings.Contains(block, "IsLocalEnvironment") || strings.Contains(block, "Warning") {
		t.Fatal("migration 040 failure still has a local warning/continue path")
	}
}
