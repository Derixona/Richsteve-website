// Package dotenv is the only place production code loads a .env file.
//
// WHY IT EXISTS (audit RSA-001). backend/.env names the school's LIVE Neon
// database and live provider keys. godotenv.Load reads ".env" from the working
// directory, and `go test` runs each package with its working directory set to
// that package -- so for the root package of this module the working directory
// IS backend/. Any test that reached database.ConnectDB or email.SendEmail
// therefore quietly loaded production credentials into its own process.
//
// Load is a no-op inside a test binary. A test can only ever see configuration
// it set itself, and that holds no matter which code path it wanders into.
package dotenv

import (
	"bufio"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/joho/godotenv"
)

// IsTestBinary reports whether this process is a `go test` binary.
func IsTestBinary() bool {
	return testing.Testing()
}

// Load reads .env from the working directory into the environment, without
// overwriting variables that are already set. A missing file is not an error:
// a hosted deployment takes its configuration from the platform.
func Load() error {
	if IsTestBinary() {
		return nil
	}
	// Rescue bcrypt hashes BEFORE godotenv sees the file. godotenv expands
	// $VAR references in unquoted (and double-quoted) values, and a bcrypt
	// hash is full of dollars: "$2a$14$<salt><hash>" has its "$2a" and "$14"
	// segments expanded to empty strings, so ADMIN_PASSWORD_HASH arrives
	// truncated and unreadable -- no admin password can ever match it, and
	// the failure presents only as a generic "Invalid credentials" at login.
	// .env.example tells operators to paste the generated hash into exactly
	// that variable, unquoted, so this path is the documented one. Setting
	// the rescued values first works because godotenv.Load never overwrites
	// a variable that is already set; a value supplied by the platform
	// (Render dashboard, shell export) therefore still wins over the file.
	preserveBcryptHashValues(".env")
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// preserveBcryptHashValues reads path as plain text and sets, for every
// *_PASSWORD_HASH variable whose value is bcrypt-shaped, the literal value
// into the environment -- but only when the variable is not already set, so
// platform configuration always takes precedence over the file. A missing
// or unreadable file is not an error here: godotenv.Load reports the real
// problem afterwards.
func preserveBcryptHashValues(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	for k, v := range rawBcryptHashValues(f) {
		if _, present := os.LookupEnv(k); !present {
			_ = os.Setenv(k, v)
		}
	}
}

// rawBcryptHashValues extracts literal bcrypt hashes from .env content,
// keyed by variable name. It is deliberately a plain-text scan rather than
// a dotenv parse: parsing is the thing that mangles these values. Only
// values that are exactly bcrypt-shaped ($2a$/$2b$/$2y$, cost two digits,
// 60 characters in total, optionally wrapped in matching quotes) under a
// *_PASSWORD_HASH name are returned, so ordinary variables -- including
// ones that legitimately use $ expansion -- are untouched.
func rawBcryptHashValues(r *os.File) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	// Bcrypt hashes are short; the generous buffer is for neighbouring
	// long lines (connection strings), not for the hashes themselves.
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if len(value) >= 2 {
			first, last := value[0], value[len(value)-1]
			if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		if !strings.HasSuffix(key, "_PASSWORD_HASH") || !isBcryptHashShape(value) {
			continue
		}
		out[key] = value
	}
	return out
}

// isBcryptHashShape reports whether v is exactly a bcrypt password hash:
// "$2<a|b|y>$" + two cost digits + "$" + 53 chars of salt and hash (60 total).
func isBcryptHashShape(v string) bool {
	if len(v) != 60 || !strings.HasPrefix(v, "$2") {
		return false
	}
	if c := v[2]; c != 'a' && c != 'b' && c != 'y' {
		return false
	}
	if v[3] != '$' || v[6] != '$' {
		return false
	}
	for _, c := range []byte(v[4:6]) {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
