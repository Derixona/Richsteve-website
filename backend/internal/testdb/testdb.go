// Package testdb is the single gate every database-backed test goes through
// before it opens a connection.
//
// WHY THIS EXISTS (audit RSA-001). backend/.env names the school's LIVE Neon
// database. Tests used to fall back to it -- godotenv.Load("../.env") followed
// by os.Getenv("DATABASE_URL") -- so an ordinary `go test ./...` on a developer
// machine ran migration DDL inside transactions on production tables (taking
// ACCESS EXCLUSIVE locks for the length of the test) and created and dropped a
// schema on the production server.
//
// The rules enforced here are fail-closed:
//
//  1. A test database is only ever taken from an explicitly named, test-only
//     variable (e.g. RCCU_MIGRATION_TEST_DATABASE_URL). DATABASE_URL is never
//     read as a test target, and no .env file is ever loaded into the
//     environment. When the variable is unset the test SKIPS.
//  2. If the named DSN points at the same server as the application's own
//     DATABASE_URL -- taken from the process environment AND read (never
//     loaded) from any .env file found walking up from the working directory
//     -- or at any host listed in RCCU_PRODUCTION_DB_HOSTS, the test FAILS. A
//     misconfiguration must be loud, not silently skipped.
//  3. A non-local host additionally requires RCCU_ALLOW_REMOTE_TEST_DB=1, so a
//     cloud database (for example a Neon branch) is only used deliberately.
//  4. Tests that create/drop schemas or run DDL call Destructive, which also
//     requires RCCU_ALLOW_DESTRUCTIVE_DB_TESTS=1 and a database whose name
//     contains "test".
//  5. A DSN whose destination cannot be read from its text -- a connection
//     service, several hosts, two conflicting hosts -- is refused.
//
// Nothing here prints a DSN: error messages name hosts only, never credentials.
package testdb

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joho/godotenv"
)

const (
	// EnvAllowRemote must be "1" to use a test database that is not on this
	// machine.
	EnvAllowRemote = "RCCU_ALLOW_REMOTE_TEST_DB"
	// EnvAllowDestructive must be "1" for tests that run DDL or create/drop
	// schemas.
	EnvAllowDestructive = "RCCU_ALLOW_DESTRUCTIVE_DB_TESTS"
	// EnvProductionHosts is an optional comma-separated list of hosts that must
	// never be used as a test database, in addition to the ones discovered from
	// DATABASE_URL.
	EnvProductionHosts = "RCCU_PRODUCTION_DB_HOSTS"
)

// Isolated returns the DSN held in envVar after the safety checks above. It
// skips the test when envVar is unset and fails it when the DSN is unsafe.
func Isolated(t testing.TB, envVar string) string {
	t.Helper()
	if strings.EqualFold(strings.TrimSpace(envVar), "DATABASE_URL") {
		t.Fatalf("testdb: DATABASE_URL is the application's database and can never be a test target; use a dedicated *_TEST_DATABASE_URL variable")
	}
	dsn := strings.TrimSpace(os.Getenv(envVar))
	if dsn == "" {
		t.Skipf("set %s to a disposable PostgreSQL database to run this test (see docs/testing/SAFE_DATABASE_TESTING.md)", envVar)
	}
	if err := CheckDSN(dsn, ProductionDSNs(), os.Getenv(EnvAllowRemote) == "1", os.Getenv(EnvProductionHosts)); err != nil {
		t.Fatalf("testdb: refusing to use %s: %v", envVar, err)
	}
	return dsn
}

// Destructive is Isolated plus the explicit opt-in required for DDL and
// schema creation.
func Destructive(t testing.TB, envVar string) string {
	t.Helper()
	dsn := Isolated(t, envVar)
	if os.Getenv(EnvAllowDestructive) != "1" {
		t.Skipf("this test runs DDL; set %s=1 (and point %s at a throwaway database) to run it", EnvAllowDestructive, envVar)
	}
	if err := CheckDestructiveTarget(dsn); err != nil {
		t.Fatalf("testdb: refusing to use %s: %v", envVar, err)
	}
	return dsn
}

// ProductionDSNs returns every DSN the application itself would use: the
// process DATABASE_URL and the DATABASE_URL in each .env file found from the
// working directory upward. Files are READ with godotenv.Read, which does not
// modify the environment.
func ProductionDSNs() []string {
	var out []string
	if v := strings.TrimSpace(os.Getenv("DATABASE_URL")); v != "" {
		out = append(out, v)
	}
	dir, err := os.Getwd()
	if err != nil {
		return out
	}
	for i := 0; i < 6; i++ {
		for _, name := range []string{".env", filepath.Join("backend", ".env")} {
			path := filepath.Join(dir, name)
			if vals, err := godotenv.Read(path); err == nil {
				if v := strings.TrimSpace(vals["DATABASE_URL"]); v != "" {
					out = append(out, v)
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return out
}

// CheckDSN reports why dsn is not a safe test target, or nil.
func CheckDSN(dsn string, productionDSNs []string, allowRemote bool, extraProductionHosts string) error {
	host, err := dsnHost(dsn)
	if err != nil {
		return err
	}
	target := normalizeHost(host)

	for _, prod := range productionDSNs {
		if strings.TrimSpace(prod) == strings.TrimSpace(dsn) {
			return errors.New("it is identical to the application's DATABASE_URL")
		}
		if ph, err := dsnHost(prod); err == nil && normalizeHost(ph) == target {
			return fmt.Errorf("host %q is the application's own database server (DATABASE_URL)", host)
		}
	}
	for _, h := range strings.Split(extraProductionHosts, ",") {
		if h = strings.TrimSpace(h); h != "" && normalizeHost(h) == target {
			return fmt.Errorf("host %q is listed in %s", host, EnvProductionHosts)
		}
	}
	if !isLocalHost(host) && !allowRemote {
		return fmt.Errorf("host %q is not local; set %s=1 to use a remote throwaway database deliberately", host, EnvAllowRemote)
	}
	return nil
}

// dsnHost extracts the host a DSN will really connect to, or refuses a DSN whose
// destination cannot be decided from its text. Every refusal here is
// fail-closed: a DSN the guard cannot read is a DSN the guard cannot clear.
func dsnHost(dsn string) (string, error) {
	dsn = strings.TrimSpace(dsn)
	host := ""
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return "", errors.New("DSN is not a valid URL")
		}
		query := u.Query()
		if query.Get("service") != "" || query.Get("servicefile") != "" {
			return "", errors.New("DSN names a connection service, so its host cannot be checked")
		}
		host = u.Hostname()
		// A host= query parameter takes precedence over the authority section in
		// the driver, so it must not be ignored here.
		if h := query.Get("host"); h != "" {
			if host != "" && !strings.EqualFold(host, h) {
				return "", errors.New("DSN names two different hosts")
			}
			host = h
		}
	} else if strings.Contains(dsn, "=") {
		for _, field := range strings.Fields(dsn) {
			k, v, ok := strings.Cut(field, "=")
			if !ok {
				continue
			}
			switch strings.ToLower(k) {
			case "host":
				host = strings.Trim(v, `'"`)
			case "service", "servicefile":
				return "", errors.New("DSN names a connection service, so its host cannot be checked")
			}
		}
	} else {
		return "", errors.New("DSN is in an unrecognised format")
	}

	// With no host in the DSN the driver falls back to these variables, which is
	// a way to reach a remote server from a DSN that looks local.
	if host == "" {
		if os.Getenv("PGSERVICE") != "" || os.Getenv("PGSERVICEFILE") != "" {
			return "", errors.New("PGSERVICE is set, so the DSN's host cannot be checked")
		}
		host = strings.TrimSpace(os.Getenv("PGHOST"))
	}
	if host == "" {
		host = "localhost"
	}
	if strings.Contains(host, ",") {
		return "", errors.New("DSN names several hosts; use exactly one")
	}
	return host, nil
}

// dsnDatabase extracts the database name from a DSN, or "" when it names none.
func dsnDatabase(dsn string) string {
	dsn = strings.TrimSpace(dsn)
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return ""
		}
		if name := u.Query().Get("database"); name != "" {
			return name
		}
		if name := u.Query().Get("dbname"); name != "" {
			return name
		}
		return strings.TrimPrefix(u.Path, "/")
	}
	for _, field := range strings.Fields(dsn) {
		if k, v, ok := strings.Cut(field, "="); ok && (strings.EqualFold(k, "dbname") || strings.EqualFold(k, "database")) {
			return strings.Trim(v, `'"`)
		}
	}
	return ""
}

// CheckDestructiveTarget is the additional bar a DSN must clear before DDL runs
// on it: its database has to be named as a test database. This is not what makes
// a target safe (a name proves nothing on its own -- the host checks in CheckDSN
// do that work); it is one more thing a mistake has to get past.
func CheckDestructiveTarget(dsn string) error {
	if !strings.Contains(strings.ToLower(dsnDatabase(dsn)), "test") {
		return errors.New(`the database name must contain "test" before DDL may run on it`)
	}
	return nil
}

// normalizeHost folds case and treats a Neon pooled endpoint
// (ep-x-pooler.region...) as the same server as its direct endpoint
// (ep-x.region...).
func normalizeHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	first, rest, found := strings.Cut(host, ".")
	first = strings.TrimSuffix(first, "-pooler")
	if found {
		return first + "." + rest
	}
	return first
}

func isLocalHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" || strings.HasPrefix(h, "/") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}
	return false
}
