package testdb

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const prodDSN = "postgresql://owner:secret@ep-quiet-sky-123456-pooler.eu-central-1.aws.neon.tech/school?sslmode=require"

func TestCheckDSNRefusesTheApplicationDatabase(t *testing.T) {
	cases := map[string]string{
		"identical":          prodDSN,
		"same host other db": "postgresql://u:p@ep-quiet-sky-123456-pooler.eu-central-1.aws.neon.tech/other",
		"direct vs pooled":   "postgresql://u:p@ep-quiet-sky-123456.eu-central-1.aws.neon.tech/school",
		"case differs":       "postgresql://u:p@EP-QUIET-SKY-123456-POOLER.eu-central-1.aws.neon.tech/school",
		"key value form":     "host=ep-quiet-sky-123456.eu-central-1.aws.neon.tech user=u dbname=x",
	}
	for name, dsn := range cases {
		t.Run(name, func(t *testing.T) {
			// allowRemote=true proves the production check does not depend on
			// the remote-host check.
			if err := CheckDSN(dsn, []string{prodDSN}, true, ""); err == nil {
				t.Fatalf("CheckDSN accepted a DSN on the production server")
			}
		})
	}
}

func TestCheckDSNRefusesListedProductionHosts(t *testing.T) {
	err := CheckDSN("postgres://u:p@db.school.example/x", nil, true, "other.example, db.school.example")
	if err == nil || !strings.Contains(err.Error(), EnvProductionHosts) {
		t.Fatalf("expected refusal naming %s, got %v", EnvProductionHosts, err)
	}
}

func TestCheckDSNRequiresOptInForRemoteHosts(t *testing.T) {
	remote := "postgres://u:p@ep-throwaway-999.eu-central-1.aws.neon.tech/test"
	if err := CheckDSN(remote, []string{prodDSN}, false, ""); err == nil {
		t.Fatal("remote host accepted without opt-in")
	}
	if err := CheckDSN(remote, []string{prodDSN}, true, ""); err != nil {
		t.Fatalf("remote throwaway host refused with opt-in: %v", err)
	}
}

func TestCheckDSNAcceptsLocalDatabases(t *testing.T) {
	for _, dsn := range []string{
		"postgres://test:test@localhost:5432/rccu_test?sslmode=disable",
		"postgres://test:test@127.0.0.1:5433/rccu_test",
		"postgres://test@[::1]:5432/rccu_test",
		"host=/tmp user=test dbname=rccu_test",
	} {
		if err := CheckDSN(dsn, []string{prodDSN}, false, ""); err != nil {
			t.Errorf("local DSN refused: %v", err)
		}
	}
}

func TestCheckDSNErrorsNeverContainCredentials(t *testing.T) {
	err := CheckDSN(prodDSN, []string{prodDSN}, true, "")
	if err == nil {
		t.Fatal("expected refusal")
	}
	if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "owner") {
		t.Fatalf("error message leaks credentials: %q", err)
	}
}

// TestIsolatedSkipsWhenUnset is the property that makes plain `go test ./...`
// safe: with no test-only variable, nothing connects anywhere -- even when
// DATABASE_URL is set.
func TestIsolatedSkipsWhenUnset(t *testing.T) {
	t.Setenv("DATABASE_URL", prodDSN)
	t.Setenv("RCCU_UNSET_TEST_DATABASE_URL", "")
	skipped := runInSubtest(t, func(tb testing.TB) { Isolated(tb, "RCCU_UNSET_TEST_DATABASE_URL") })
	if !skipped {
		t.Fatal("Isolated did not skip when its variable was unset")
	}
}

func TestIsolatedNeverAcceptsDATABASE_URL(t *testing.T) {
	failed := runInSubtestFailed(t, func(tb testing.TB) { Isolated(tb, "DATABASE_URL") })
	if !failed {
		t.Fatal("Isolated accepted DATABASE_URL as a test target")
	}
}

// ProductionTargets must use only explicit process environment variables. It
// must never open a .env file, even when one is present in the working tree.
func TestProductionTargetsUsesOnlyProcessEnvironment(t *testing.T) {
	t.Setenv("DATABASE_URL", prodDSN)
	t.Setenv("MIGRATION_DATABASE_URL", "postgres://m:m@migration.example/school")
	targets := ProductionTargets()
	if len(targets) != 2 {
		t.Fatalf("ProductionTargets returned %d targets, want 2", len(targets))
	}
	if targets[0] != prodDSN || targets[1] != "postgres://m:m@migration.example/school" {
		t.Fatalf("ProductionTargets returned unexpected targets")
	}
	t.Setenv("DATABASE_URL", "")
	t.Setenv("MIGRATION_DATABASE_URL", "")
	if got := ProductionTargets(); len(got) != 0 {
		t.Fatalf("ProductionTargets invented %d target(s) with nothing configured", len(got))
	}
}

func TestIsolatedRejectsMigrationDatabaseURL(t *testing.T) {
	if !runInSubtestFailed(t, func(tb testing.TB) { Isolated(tb, "MIGRATION_DATABASE_URL") }) {
		t.Fatal("Isolated accepted MIGRATION_DATABASE_URL as a test target")
	}
}

// A valid pgx keyword/value DSN with whitespace around "=" must not be
// classified as local. Before the D01 correction this reached the test body as
// a local target and could connect to a remote database.
func TestWhitespaceKeywordValueRemoteDSNCannotPassLocalGuard(t *testing.T) {
	t.Setenv("RCCU_KV_REMOTE_TEST_DATABASE_URL", `host = remote.example dbname=acceptance_test`)
	t.Setenv(EnvAllowRemote, "")
	t.Setenv(EnvProductionHosts, "")
	if !runInSubtestFailed(t, func(tb testing.TB) { Isolated(tb, "RCCU_KV_REMOTE_TEST_DATABASE_URL") }) {
		t.Fatal("Isolated accepted a remote whitespace keyword/value DSN as local")
	}
}

func TestServiceDSNCannotPassLocalGuard(t *testing.T) {
	t.Setenv("RCCU_SERVICE_TEST_DATABASE_URL", `service = production dbname=acceptance_test`)
	if !runInSubtestFailed(t, func(tb testing.TB) { Isolated(tb, "RCCU_SERVICE_TEST_DATABASE_URL") }) {
		t.Fatal("Isolated accepted a service DSN as a local target")
	}
}

// Destructive must fail closed before opening a connection when the target is a
// remote whitespace keyword/value DSN.
func TestDestructiveRejectsWhitespaceRemoteDSN(t *testing.T) {
	t.Setenv("RCCU_DESTRUCTIVE_KV_TEST_DATABASE_URL", `host = remote.example dbname=acceptance_test`)
	t.Setenv(EnvAllowDestructive, "1")
	t.Setenv(EnvAllowRemote, "")
	t.Setenv(EnvProductionHosts, "")
	if !runInSubtestFailed(t, func(tb testing.TB) {
		Destructive(tb, "RCCU_DESTRUCTIVE_KV_TEST_DATABASE_URL")
	}) {
		t.Fatal("Destructive accepted a remote whitespace keyword/value DSN as local")
	}
}

// The guard itself must not contain any .env-reading code path.
func TestDatabaseTestHelperDoesNotTouchDotEnv(t *testing.T) {
	body, err := os.ReadFile("testdb.go")
	if err != nil {
		t.Fatalf("read testdb.go: %v", err)
	}
	for _, forbidden := range []string{".env", "godotenv", "filepath.", "os.Getwd", "ProductionDSNs"} {
		if strings.Contains(string(body), forbidden) {
			t.Fatalf("testdb.go still contains %q; production metadata must come only from process environment variables", forbidden)
		}
	}
}

// A remote target with no explicit production metadata must fail before any
// connection is attempted.
func TestRemoteTargetWithoutProductionMetadataFailsClosed(t *testing.T) {
	t.Setenv("RCCU_REMOTE_PROBE_TEST_DATABASE_URL", "postgres://u:p@db.example/test")
	t.Setenv(EnvAllowRemote, "1")
	t.Setenv(EnvProductionHosts, "")
	t.Setenv(EnvProductionSystemIdentifier, "")
	t.Setenv(EnvSentinelToken, "")
	if !runInSubtestFailed(t, func(tb testing.TB) { Isolated(tb, "RCCU_REMOTE_PROBE_TEST_DATABASE_URL") }) {
		t.Fatal("Isolated accepted a remote target without production safety metadata")
	}
}

// A DSN that looks local but whose destination is decided elsewhere must not be
// cleared by the local-host check.
func TestCheckDSNRefusesDestinationsItCannotRead(t *testing.T) {
	cases := map[string]string{
		"query host overrides authority": "postgres://u:p@localhost/rccu_test?host=ep-quiet-sky-123456.eu-central-1.aws.neon.tech",
		"service in url":                 "postgres://u:p@localhost/rccu_test?service=prod",
		"service in keyvalue":            "host=localhost service=prod dbname=rccu_test",
		"several hosts":                  "postgres://u:p@localhost,ep-quiet-sky-123456.eu-central-1.aws.neon.tech/rccu_test",
		"not a dsn":                      "ep-quiet-sky-123456.eu-central-1.aws.neon.tech",
	}
	for name, dsn := range cases {
		t.Run(name, func(t *testing.T) {
			if err := CheckDSN(dsn, []string{prodDSN}, true, ""); err == nil {
				t.Fatalf("CheckDSN cleared a DSN whose destination it cannot verify")
			}
		})
	}
}

func TestCheckDSNFollowsPGHOSTWhenTheDSNNamesNoHost(t *testing.T) {
	t.Setenv("PGHOST", "ep-quiet-sky-123456.eu-central-1.aws.neon.tech")
	for _, dsn := range []string{"postgres:///rccu_test", "dbname=rccu_test user=u"} {
		if err := CheckDSN(dsn, []string{prodDSN}, true, ""); err == nil {
			t.Errorf("hostless DSN %q was cleared while PGHOST points at production", dsn)
		}
	}
}

func TestCheckDestructiveTargetRequiresATestDatabaseName(t *testing.T) {
	for _, dsn := range []string{"postgres://u:p@localhost/school", "postgres://u:p@localhost/", "host=localhost dbname=neondb"} {
		if err := CheckDestructiveTarget(dsn); err == nil {
			t.Errorf("destructive target %q accepted", dsn)
		}
	}
	for _, dsn := range []string{"postgres://u:p@localhost/rccu_test", "host=localhost dbname=TEST_school"} {
		if err := CheckDestructiveTarget(dsn); err != nil {
			t.Errorf("destructive target %q refused: %v", dsn, err)
		}
	}
}

func TestDestructiveRefusesAProductionNamedDatabase(t *testing.T) {
	t.Setenv("RCCU_LOCAL_TEST_DATABASE_URL", "postgres://t:t@localhost/neondb")
	t.Setenv(EnvAllowDestructive, "1")
	if !runInSubtestFailed(t, func(tb testing.TB) { Destructive(tb, "RCCU_LOCAL_TEST_DATABASE_URL") }) {
		t.Fatal("Destructive accepted a database not named as a test database")
	}
}

// TestNoTestCanReachAnApplicationDatabase scans every test file in the module.
// The rules above only protect the tests that go through them; this is what
// stops a new test from quietly going around them.
func TestNoTestCanReachAnApplicationDatabase(t *testing.T) {
	root := filepath.Join("..", "..")
	forbidden := map[string]string{
		`godotenv.Load(`:                     "tests may not load .env into the environment",
		`godotenv.Overload(`:                 "tests may not load .env into the environment",
		`godotenv.Read(`:                     "database test helpers may not read .env files",
		`ProductionDSNs(`:                    "production targets must come from process environment variables only",
		`Getenv("DATABASE_URL")`:             "tests may not read the application's DATABASE_URL",
		`LookupEnv("DATABASE_URL")`:          "tests may not read the application's DATABASE_URL",
		`sql.Open("pgx", os.Getenv`:          "tests must obtain DSNs through testdb",
		`dsn := os.Getenv(`:                  "tests must obtain DSNs through testdb",
		`dsn := strings.TrimSpace(os.Getenv`: "tests must obtain DSNs through testdb",
	}
	self, err := filepath.Abs("testdb_test.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		if abs == self {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		checked++
		for i, line := range strings.Split(string(body), "\n") {
			code, _, _ := strings.Cut(line, "//")
			for pattern, why := range forbidden {
				if strings.Contains(code, pattern) {
					t.Errorf("%s:%d: %s (found %s)", path, i+1, why, pattern)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 50 {
		t.Fatalf("scanned only %d test files; the walk is not covering the module", checked)
	}
}

func TestDestructiveRequiresExplicitOptIn(t *testing.T) {
	t.Setenv("RCCU_LOCAL_TEST_DATABASE_URL", "postgres://t:t@localhost/rccu_test")
	t.Setenv(EnvAllowDestructive, "")
	if !runInSubtest(t, func(tb testing.TB) { Destructive(tb, "RCCU_LOCAL_TEST_DATABASE_URL") }) {
		t.Fatal("Destructive ran without the opt-in")
	}
}

// --- helpers: run fn against a recorder so Skip/Fatal do not end this test ---

type recorder struct {
	testing.TB
	skipped, failed bool
}

func (r *recorder) Helper()               {}
func (r *recorder) Skipf(string, ...any)  { r.skipped = true; panic(stop{}) }
func (r *recorder) Skip(...any)           { r.skipped = true; panic(stop{}) }
func (r *recorder) Fatalf(string, ...any) { r.failed = true; panic(stop{}) }
func (r *recorder) Fatal(...any)          { r.failed = true; panic(stop{}) }

type stop struct{}

func run(t *testing.T, fn func(testing.TB)) *recorder {
	r := &recorder{TB: t}
	func() {
		defer func() {
			if v := recover(); v != nil {
				if _, ok := v.(stop); !ok {
					panic(v)
				}
			}
		}()
		fn(r)
	}()
	return r
}

func runInSubtest(t *testing.T, fn func(testing.TB)) bool       { return run(t, fn).skipped }
func runInSubtestFailed(t *testing.T, fn func(testing.TB)) bool { return run(t, fn).failed }
