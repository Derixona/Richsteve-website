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

// TestRawBcryptHashValuesRescuesHashesGodotenvWouldExpand is the regression
// test for the mangled-admin-hash defect: an unquoted bcrypt hash in .env
// (the form .env.example documents) must survive verbatim, while ordinary
// variables -- including ones using $ expansion legitimately -- are ignored.
func TestRawBcryptHashValuesRescuesHashesGodotenvWouldExpand(t *testing.T) {
	const hash = "$2a$14$AbCdEfGhIjKlMnOpQrStuv0123456789ABCDEFGHIJKLMNOPQRSTU" // 60 chars
	if len(hash) != 60 {
		t.Fatalf("fixture hash is %d chars, want 60", len(hash))
	}
	content := "ADMIN_PASSWORD_HASH=" + hash + "\n" +
		"ADMIN_STAFF_PASSWORD_HASH='" + hash + "'\n" +
		"DATABASE_URL=postgresql://u:p@h/db?x=$2a\n" +
		"OTHER_TOKEN=$2a$14$tooshort\n" +
		"BROKEN_PASSWORD_HASH=$2a$14$short\n"
	f, err := os.OpenFile(filepath.Join(t.TempDir(), ".env"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(content); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	got := rawBcryptHashValues(f)
	if got["ADMIN_PASSWORD_HASH"] != hash {
		t.Errorf("unquoted hash rescued as %q, want the literal hash", got["ADMIN_PASSWORD_HASH"])
	}
	if got["ADMIN_STAFF_PASSWORD_HASH"] != hash {
		t.Errorf("single-quoted hash rescued as %q, want the literal hash", got["ADMIN_STAFF_PASSWORD_HASH"])
	}
	if _, ok := got["DATABASE_URL"]; ok {
		t.Error("a non-hash variable was rescued")
	}
	if _, ok := got["OTHER_TOKEN"]; ok {
		t.Error("a *_PASSWORD_HASH-less name was rescued")
	}
	if _, ok := got["BROKEN_PASSWORD_HASH"]; ok {
		t.Error("a truncated hash-shaped value was rescued")
	}
	if !isBcryptHashShape(hash) || isBcryptHashShape("$2a$14$short") || isBcryptHashShape("$2z$14$"+hash[7:]) {
		t.Error("isBcryptHashShape misjudged a fixture")
	}
}
