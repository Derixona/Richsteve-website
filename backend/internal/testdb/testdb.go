// Package testdb is the single gate every database-backed test goes through
// before it opens a connection.
//
// WHY THIS EXISTS (audit RSA-001). The application's live database used to be
// reachable from an ordinary `go test ./...` because a test could load .env and
// read DATABASE_URL. The rules enforced here are fail-closed:
//
//  1. A test database is only ever taken from an explicitly named, test-only
//     variable. DATABASE_URL and MIGRATION_DATABASE_URL are never test targets.
//     When the named variable is unset the test SKIPS.
//  2. The destination is parsed strictly. A DSN whose host cannot be decided
//     from its text (connection service, several hosts, unrecognised format) is
//     refused. An unreadable destination is never treated as local.
//  3. A DSN on the application's own database server, or on any host listed in
//     RCCU_PRODUCTION_DB_HOSTS, is refused even when remote testing is allowed.
//  4. A non-local host additionally requires RCCU_ALLOW_REMOTE_TEST_DB=1, an
//     explicit production host list, the production server's system_identifier,
//     and the pre-provisioned disposable-database sentinel.
//  5. Destructive tests (DDL/schema creation) require
//     RCCU_ALLOW_DESTRUCTIVE_DB_TESTS=1, a database name containing "test", and
//     the sentinel — including on loopback targets, because a loopback hostname
//     alone does not prove a database is disposable.
//  6. No .env file is ever read. Production safety metadata comes only from
//     explicit, non-secret process environment variables.
//
// Nothing here prints a DSN: error messages name hosts and variables only,
// never credentials.
package testdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"school-backend/internal/dsn"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	// EnvAllowRemote must be "1" to use a test database that is not on this
	// machine.
	EnvAllowRemote = "RCCU_ALLOW_REMOTE_TEST_DB"
	// EnvAllowDestructive must be "1" for tests that run DDL or create/drop
	// schemas.
	EnvAllowDestructive = "RCCU_ALLOW_DESTRUCTIVE_DB_TESTS"
	// EnvProductionHosts is a comma-separated list of hosts that must never be
	// used as a test database, in addition to hosts discovered from the process
	// environment's own DSNs. It is required for remote test targets.
	EnvProductionHosts = "RCCU_PRODUCTION_DB_HOSTS"
	// EnvProductionSystemIdentifier is the production PostgreSQL cluster's
	// system_identifier. It is required for remote test targets.
	EnvProductionSystemIdentifier = "RCCU_PRODUCTION_SYSTEM_IDENTIFIER"
	// EnvTestClusterAdminDSN is an optional privileged connection to the
	// disposable test cluster, used only to read system_identifier. It is never
	// used by the application runtime.
	EnvTestClusterAdminDSN = "RCCU_TEST_CLUSTER_ADMIN_DATABASE_URL"
	// EnvSentinelToken is the expected token in the pre-provisioned disposable
	// test database sentinel row.
	EnvSentinelToken = "RCCU_TEST_DB_SENTINEL_TOKEN"
	// EnvRequireClusterIdentity, when "1", requires server-observed cluster
	// identity even for local targets.
	EnvRequireClusterIdentity = "RCCU_REQUIRE_CLUSTER_IDENTITY"
	// SentinelTable is provisioned out of band in the disposable test database.
	// The guard only reads it; it never creates it.
	SentinelTable = "rccu_test_sentinel"
)

// Isolated returns the DSN held in envVar after the safety checks above. It
// skips the test when envVar is unset and fails it when the DSN is unsafe.
func Isolated(t testing.TB, envVar string) string {
	t.Helper()
	raw := checkAndSkip(t, envVar)

	if !dsn.IsLocal(raw) {
		requireRemoteMetadata(t)
		verifyTarget(t, raw, true, true)
		return raw
	}
	if os.Getenv(EnvRequireClusterIdentity) == "1" {
		verifyTarget(t, raw, false, true)
	}
	return raw
}

// Destructive is Isolated plus the explicit opt-in and sentinel required for
// DDL and schema creation. The sentinel is required even for loopback targets.
func Destructive(t testing.TB, envVar string) string {
	t.Helper()
	raw := checkAndSkip(t, envVar)

	if os.Getenv(EnvAllowDestructive) != "1" {
		t.Skipf("this test runs DDL; set %s=1 (and point %s at a throwaway database with a pre-provisioned %s row) to run it", EnvAllowDestructive, envVar, SentinelTable)
	}
	if err := CheckDestructiveTarget(raw); err != nil {
		t.Fatalf("testdb: refusing to use %s: %v", envVar, err)
	}

	remote := !dsn.IsLocal(raw)
	if remote {
		requireRemoteMetadata(t)
	}
	verifyTarget(t, raw, true, remote || os.Getenv(EnvRequireClusterIdentity) == "1")
	return raw
}

// checkAndSkip performs the checks that do not need a connection: the variable
// name is not an application DSN, the variable is set, and the destination is
// not a configured production server.
func checkAndSkip(t testing.TB, envVar string) string {
	t.Helper()
	if strings.EqualFold(strings.TrimSpace(envVar), "DATABASE_URL") ||
		strings.EqualFold(strings.TrimSpace(envVar), "MIGRATION_DATABASE_URL") {
		t.Fatalf("testdb: %s is an application database variable and can never be a test target; use a dedicated *_TEST_DATABASE_URL variable", envVar)
	}
	raw := strings.TrimSpace(os.Getenv(envVar))
	if raw == "" {
		t.Skipf("set %s to a disposable PostgreSQL database to run this test (see docs/testing/SAFE_DATABASE_TESTING.md)", envVar)
	}
	if err := CheckDSN(raw, ProductionTargets(), os.Getenv(EnvAllowRemote) == "1", os.Getenv(EnvProductionHosts)); err != nil {
		t.Fatalf("testdb: refusing to use %s: %v", envVar, err)
	}
	return raw
}

// ProductionTargets returns every DSN the application process itself is
// configured to use. It reads only explicit process environment variables; no
// .env file is opened or parsed.
func ProductionTargets() []string {
	var out []string
	for _, name := range []string{"DATABASE_URL", "MIGRATION_DATABASE_URL"} {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func productionHostList() []string {
	var out []string
	for _, h := range strings.Split(os.Getenv(EnvProductionHosts), ",") {
		if h = strings.TrimSpace(h); h != "" {
			out = append(out, h)
		}
	}
	return out
}

// CheckDSN reports why dsn is not a safe test target, or nil.
func CheckDSN(raw string, productionDSNs []string, allowRemote bool, extraProductionHosts string) error {
	host, err := dsn.Host(raw)
	if err != nil {
		return err
	}
	target := dsn.NormalizeHost(host)

	for _, prod := range productionDSNs {
		if strings.TrimSpace(prod) == strings.TrimSpace(raw) {
			return errors.New("it is identical to a configured application database DSN")
		}
		if ph, err := dsn.Host(prod); err == nil && dsn.NormalizeHost(ph) == target {
			return fmt.Errorf("host %q is a configured application database server", host)
		}
	}
	for _, h := range strings.Split(extraProductionHosts, ",") {
		if h = strings.TrimSpace(h); h != "" && dsn.NormalizeHost(h) == target {
			return fmt.Errorf("host %q is listed in %s", host, EnvProductionHosts)
		}
	}
	if !dsn.IsLocalHost(host) && !allowRemote {
		return fmt.Errorf("host %q is not local; set %s=1 to use a remote throwaway database deliberately", host, EnvAllowRemote)
	}
	return nil
}

// CheckDestructiveTarget is the additional bar a DSN must clear before DDL runs
// on it: its database has to be named as a test database. This is not what makes
// a target safe (a name proves nothing on its own -- the host checks and the
// sentinel do that work); it is one more thing a mistake has to get past.
func CheckDestructiveTarget(raw string) error {
	if !strings.Contains(strings.ToLower(dsn.DatabaseName(raw)), "test") {
		return errors.New(`the database name must contain "test" before DDL may run on it`)
	}
	return nil
}

func requireRemoteMetadata(t testing.TB) {
	t.Helper()
	var missing []string
	if len(productionHostList()) == 0 {
		missing = append(missing, EnvProductionHosts)
	}
	if strings.TrimSpace(os.Getenv(EnvProductionSystemIdentifier)) == "" {
		missing = append(missing, EnvProductionSystemIdentifier)
	}
	if strings.TrimSpace(os.Getenv(EnvSentinelToken)) == "" {
		missing = append(missing, EnvSentinelToken)
	}
	if len(missing) > 0 {
		t.Fatalf("testdb: remote test database requires explicit non-secret safety metadata; set %s", strings.Join(missing, ", "))
	}
}

// verifyTarget opens the disposable database once and checks the sentinel
// and/or cluster identity. It never creates the sentinel.
func verifyTarget(t testing.TB, raw string, requireSentinel, requireIdentity bool) {
	t.Helper()
	db, err := openProbe(raw)
	if err != nil {
		t.Fatalf("testdb: %v", err)
	}
	defer db.Close()

	if requireSentinel {
		verifySentinel(t, db)
	}

	adminRaw := strings.TrimSpace(os.Getenv(EnvTestClusterAdminDSN))
	needIdentity := requireIdentity || adminRaw != ""
	if !needIdentity {
		return
	}

	testIdentifier, idErr := readSystemIdentifier(db)
	if idErr != nil {
		t.Fatalf("testdb: could not read the disposable test cluster's system_identifier: %v; a remote target must be identity-verified (a test-only privileged connection may be supplied via %s)", idErr, EnvTestClusterAdminDSN)
	}

	productionIdentifier := strings.TrimSpace(os.Getenv(EnvProductionSystemIdentifier))
	if productionIdentifier != "" && testIdentifier == productionIdentifier {
		t.Fatalf("testdb: refusing to use a test database whose cluster system_identifier matches %s", EnvProductionSystemIdentifier)
	}
	if requireIdentity && productionIdentifier == "" && !dsn.IsLocal(raw) {
		t.Fatalf("testdb: remote test database requires %s for cluster-identity comparison", EnvProductionSystemIdentifier)
	}

	if adminRaw != "" {
		if err := CheckDSN(adminRaw, ProductionTargets(), true, os.Getenv(EnvProductionHosts)); err != nil {
			t.Fatalf("testdb: refusing the privileged test-cluster connection in %s: %v", EnvTestClusterAdminDSN, err)
		}
		adminDB, err := openProbe(adminRaw)
		if err != nil {
			t.Fatalf("testdb: %v", err)
		}
		defer adminDB.Close()
		adminIdentifier, err := readSystemIdentifier(adminDB)
		if err != nil {
			t.Fatalf("testdb: could not read system_identifier through %s: %v", EnvTestClusterAdminDSN, err)
		}
		if adminIdentifier != testIdentifier {
			t.Fatalf("testdb: %s reaches a different cluster than the test DSN", EnvTestClusterAdminDSN)
		}
	}
}

func verifySentinel(t testing.TB, db *sql.DB) {
	t.Helper()
	expected := strings.TrimSpace(os.Getenv(EnvSentinelToken))
	if expected == "" {
		t.Fatalf("testdb: destructive/remote tests require %s", EnvSentinelToken)
	}
	var token string
	if err := db.QueryRow(`SELECT token FROM public.` + SentinelTable + ` LIMIT 1`).Scan(&token); err != nil {
		t.Fatalf("testdb: disposable test database sentinel %s is missing or unreadable; provision it out of band before running this test", SentinelTable)
	}
	if strings.TrimSpace(token) != expected {
		t.Fatalf("testdb: disposable test database sentinel does not match %s", EnvSentinelToken)
	}
}

func readSystemIdentifier(db *sql.DB) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var identifier string
	if err := db.QueryRowContext(ctx, `SELECT system_identifier::text FROM pg_control_system()`).Scan(&identifier); err != nil {
		return "", err
	}
	return identifier, nil
}

func openProbe(raw string) (*sql.DB, error) {
	db, err := sql.Open("pgx", raw)
	if err != nil {
		return nil, errors.New("could not create a connection handle for the disposable test database")
	}
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, errors.New("could not connect to the disposable test database (connection details withheld)")
	}
	return db, nil
}
