package dotenv

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadIsInertInsideATestBinary is the regression test for the worst path in
// RSA-001: a .env sitting in the working directory must not reach the
// environment of a test process, even when production code asks for it.
func TestLoadIsInertInsideATestBinary(t *testing.T) {
	dir := t.TempDir()
	const name = "RCCU_DOTENV_REGRESSION_PROBE"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(name+"=loaded\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	if err := Load(); err != nil {
		t.Fatalf("Load returned an error: %v", err)
	}
	if got, present := os.LookupEnv(name); present {
		t.Fatalf("Load copied .env into a test process (%s=%q)", name, got)
	}
	if !IsTestBinary() {
		t.Fatal("IsTestBinary must be true under go test")
	}
}
