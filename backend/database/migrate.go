package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log"
	"sort"
	"strings"

	"school-backend/migrations"
)

// migrationLockID is an arbitrary but fixed application-wide identifier used
// with pg_advisory_xact_lock so that two server instances starting at the same
// time cannot apply the same migration concurrently.
const migrationLockID int64 = 8265104472301

// migrationLockTimeout bounds how long a migration may wait for a table lock.
const migrationLockTimeout = "15s"

// AppliedMigration describes one row of the schema_migrations bookkeeping table.
type AppliedMigration struct {
	Version   string
	Checksum  string
	AppliedAt string
}

// migrationFile is a single embedded .sql file awaiting application.
type migrationFile struct {
	version  string // file name, e.g. "001_core_tables.sql"
	body     string
	checksum string
	// rebaseline is the file's optional declaration that its content was edited
	// after the database applied it. The zero value means "no declaration".
	rebaseline rebaselineDeclaration
}

// rebaselineDirectivePrefix marks the declaration lines a rebaselined migration
// carries. Any line whose trimmed text starts with it is a declaration, and is
// excluded from the body checksum so a file can state its own body hash without
// the statement changing the value it states.
const rebaselineDirectivePrefix = "-- rebaselined-"

// rebaselineDeclaration records that a migration file was edited AFTER the
// database applied an earlier revision of it.
//
// WHY THIS EXISTS. Migrations are immutable once applied, because the database
// has already run those exact bytes and nothing re-checks that the schema they
// produced still matches the file. When a file is edited anyway, the recorded
// checksum stops matching the file and this package warns -- correctly, because
// the database may not be in the state the file now describes.
//
// Sometimes the warning is right but the ambiguity is unresolvable: the earlier
// revision was never committed anywhere, so its bytes cannot be recovered to
// compare against. A declaration is how that case is closed honestly rather than
// by editing schema_migrations (which would destroy the record of what was
// applied) or by deleting the file (which would destroy the record too).
//
// It names two checksums, and BOTH must line up before the warning is
// suppressed:
//
//   - appliedChecksum: the checksum schema_migrations actually holds for this
//     version. If the recorded value is anything else -- a third revision nobody
//     declared -- the warning still fires.
//   - bodyChecksum: sha256 of this file with the declaration lines removed. This
//     is what makes the declaration stop being valid the moment the file changes
//     again: editing anything else in the file changes the body hash, so a
//     rebaseline cannot be used to smuggle in a later edit.
//
// A declaration asserts only that the file's drift is accounted for. It does NOT
// assert that the live schema matches the file -- this package cannot know that.
// Whoever adds one is responsible for checking it, and the report for migration
// 014 records how that was checked.
type rebaselineDeclaration struct {
	appliedChecksum string
	bodyChecksum    string
}

// loadMigrations reads every embedded .sql migration, sorted by file name.
// The numeric prefixes (001_, 002_, ...) make lexical order the intended
// dependency order: 003 references students from 001, 009 references
// academic_sessions from 002, and so on.
func loadMigrations() ([]migrationFile, error) {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return nil, fmt.Errorf("read embedded migrations: %w", err)
	}

	files := make([]migrationFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		body, err := migrations.FS.ReadFile(entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		sum := sha256.Sum256(body)
		decl, declErr := parseRebaseline(string(body))
		if declErr != nil {
			// A half-written declaration must not be quietly treated as "no
			// declaration": that would look like the drift had been accounted for
			// when nothing had. Say so, and let the file fall through to the
			// ordinary drift warning below.
			log.Printf("migrations: %s carries an unreadable rebaseline declaration (%v); treating it as undeclared", entry.Name(), declErr)
		}
		files = append(files, migrationFile{
			version:    entry.Name(),
			body:       string(body),
			checksum:   hex.EncodeToString(sum[:]),
			rebaseline: decl,
		})
	}

	if len(files) == 0 {
		return nil, fmt.Errorf("no .sql migrations were embedded")
	}

	sort.Slice(files, func(i, j int) bool { return files[i].version < files[j].version })
	return files, nil
}

// parseRebaseline reads the optional rebaseline declarations out of a migration
// body.
//
// It reports an error only when the file carries SOME declaration lines but not
// both values a declaration needs. A file with no declaration lines is not an
// error: that is every migration except a rebaselined one.
func parseRebaseline(body string) (rebaselineDeclaration, error) {
	var (
		decl   rebaselineDeclaration
		sawAny bool
	)
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, rebaselineDirectivePrefix) {
			continue
		}
		sawAny = true
		key, value, ok := strings.Cut(strings.TrimPrefix(trimmed, rebaselineDirectivePrefix), ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "applied-checksum":
			decl.appliedChecksum = strings.TrimSpace(value)
		case "body-checksum":
			decl.bodyChecksum = strings.TrimSpace(value)
		}
	}

	if !sawAny {
		return rebaselineDeclaration{}, nil
	}
	if decl.appliedChecksum == "" || decl.bodyChecksum == "" {
		return rebaselineDeclaration{}, fmt.Errorf(
			"a rebaseline declaration needs both %sapplied-checksum and %sbody-checksum",
			rebaselineDirectivePrefix, rebaselineDirectivePrefix)
	}
	return decl, nil
}

// rebaselineBodyChecksum is the sha256 of a migration body with every
// declaration line removed.
//
// Removing the declaration lines is what lets a file state its own body hash
// without that statement changing the value it states. It also means the hash
// covers the rest of the file exactly as applied: any other edit, however small,
// moves it.
func rebaselineBodyChecksum(body string) string {
	kept := make([]string, 0, 64)
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), rebaselineDirectivePrefix) {
			continue
		}
		kept = append(kept, line)
	}
	sum := sha256.Sum256([]byte(strings.Join(kept, "\n")))
	return hex.EncodeToString(sum[:])
}

// migrationDrift says how an already-applied migration's file compares to the
// checksum recorded when it was applied.
type migrationDrift int

const (
	driftNone        migrationDrift = iota // unchanged since it was applied
	driftRebaselined                       // edited, and the edit is declared and accounted for
	driftModified                          // edited, with nothing to account for the difference
)

// classifyAppliedMigration decides which of the three cases applies to a
// migration that schema_migrations already lists.
//
// It is a pure function of the file and the recorded checksum so the decision can
// be tested without a database, which matters because the interesting cases --
// a declaration that no longer matches, a recorded checksum nobody declared --
// are exactly the ones that must NOT be waved through.
func classifyAppliedMigration(file migrationFile, recordedChecksum string) migrationDrift {
	if recordedChecksum == file.checksum {
		return driftNone
	}
	// A declaration covers only the drift it names. The recorded checksum must be
	// the one declared, AND the file's body must still hash to the value declared
	// for it. Either mismatch is an undeclared edit, and warns.
	if file.rebaseline.appliedChecksum == "" ||
		recordedChecksum != file.rebaseline.appliedChecksum ||
		rebaselineBodyChecksum(file.body) != file.rebaseline.bodyChecksum {
		return driftModified
	}
	return driftRebaselined
}

// RunMigrations applies every migration that has not yet been recorded in the
// schema_migrations table, in file-name order.
//
// The whole run happens inside a single transaction guarded by a
// transaction-scoped advisory lock, so either every pending migration is
// applied or none of it is, and concurrent instances serialise cleanly. This
// is safe with Neon's connection pooler, which a session-scoped lock would
// not be.
//
// Every migration in this project is written to be idempotent
// (CREATE TABLE IF NOT EXISTS / ADD COLUMN IF NOT EXISTS / ON CONFLICT DO
// NOTHING), so re-applying one against a database that was previously set up
// by hand is non-destructive.
// RunMigrations applies every unapplied migration in migrations.FS, in
// order, inside a single transaction guarded by pg_advisory_xact_lock.
func RunMigrations(db *sql.DB) error {
	return RunMigrationsUpTo(db, "")
}

// RunMigrationsUpTo applies unapplied migrations in order, up to and including the specified
// target version (e.g. "025" or "025_parent_guardian_automation.sql").
//
// TARGETED EXECUTION ISOLATION (Phase 31.19 Requirement 12):
// When targetVersion is provided, any subsequent pending migrations (such as 026 and 027)
// are strictly halted and will NOT execute during target migration execution.
func RunMigrationsUpTo(db *sql.DB, targetVersion string) error {
	files, err := loadMigrations()
	if err != nil {
		return err
	}

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT        PRIMARY KEY,
			checksum   TEXT        NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		return fmt.Errorf("create schema_migrations table: %w", err)
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin migration transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op once the tx is committed

	// A migration that has to wait for a lock would otherwise queue every request behind
	// it, turning a brief change into an outage. Give up instead: the transaction rolls
	// back whole, the database is as it was, and the step can be retried.
	if _, err := tx.Exec(`SET LOCAL lock_timeout = '` + migrationLockTimeout + `'`); err != nil {
		return fmt.Errorf("set migration lock timeout: %w", err)
	}
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock($1)`, migrationLockID); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}

	applied := map[string]string{}
	rows, err := tx.Query(`SELECT version, checksum FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("read schema_migrations: %w", err)
	}
	for rows.Next() {
		var version, checksum string
		if err := rows.Scan(&version, &checksum); err != nil {
			rows.Close()
			return fmt.Errorf("scan schema_migrations: %w", err)
		}
		applied[version] = checksum
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate schema_migrations: %w", err)
	}
	rows.Close()

	pending := 0
	for _, file := range files {
		// Enforce target version boundary if specified
		if targetVersion != "" {
			trimmedTarget := strings.TrimSpace(targetVersion)
			filePrefix := strings.SplitN(file.version, "_", 2)[0]
			targetPrefix := strings.SplitN(trimmedTarget, "_", 2)[0]
			if filePrefix > targetPrefix && file.version > trimmedTarget {
				log.Printf("migrations: target boundary %s reached; stopping before %s", trimmedTarget, file.version)
				break
			}
		}

		if existing, ok := applied[file.version]; ok {
			switch classifyAppliedMigration(file, existing) {
			case driftRebaselined:
				// Not a warning, but not silence either: log it on every start so
				// the reconciliation stays visible. The file declares which
				// revision the database actually applied and still matches it
				// byte for byte, so this is accounting for known drift rather
				// than hiding it.
				log.Printf("migrations: %s was rebaselined after it was applied (applied checksum %s, file checksum %s; declared in the file). Its changes are already in the database and it is not re-run", file.version, existing[:12], file.checksum[:12])
			case driftModified:
				// Editing an already-applied migration means the database no
				// longer matches the file. Warn loudly rather than refusing to
				// boot: the correct fix is a new migration, not an edit.
				log.Printf("migrations: WARNING %s was modified after it was applied (recorded checksum %s, file checksum %s); add a new migration instead of editing an applied one", file.version, existing[:12], file.checksum[:12])
			}
			continue
		}

		log.Printf("migrations: applying %s", file.version)
		if _, err := tx.Exec(file.body); err != nil {
			return fmt.Errorf("apply migration %s: %w", file.version, err)
		}
		if _, err := tx.Exec(
			`INSERT INTO schema_migrations (version, checksum) VALUES ($1, $2)`,
			file.version, file.checksum,
		); err != nil {
			return fmt.Errorf("record migration %s: %w", file.version, err)
		}
		pending++
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migrations: %w", err)
	}

	if pending == 0 {
		log.Printf("migrations: database is up to date (%d applied)", len(files))
	} else {
		log.Printf("migrations: applied %d new migration(s); %d total", pending, len(files))
	}
	return nil
}

// autoMigrateEnabled reports whether migrations should run during ConnectDB.
//
// ZERO AUTOMATIC STARTUP MIGRATION POLICY (Phase 31.19 Requirement 4):
// Automatic migration execution during ordinary application startup is strictly disabled.
// Even if AUTO_MIGRATE=true is accidentally configured in environment variables, ordinary
// web server boots will NEVER run database migrations. Migrations require an explicit,
// separately invoked authorized operation: go run . -migrate (or ./school-backend -migrate).
func autoMigrateEnabled() bool {
	return false
}

// VerifySchemaCurrent is the boot check for a deployed server. It is read-only,
// and it is what replaces schema changes at startup: a release whose migrations
// have not been applied refuses to start, so the platform keeps the previous
// instance serving instead of the new code failing request by request against a
// schema it does not understand. The error names versions and nothing else.
func VerifySchemaCurrent(db *sql.DB) error {
	pending, err := PendingMigrations(db)
	if err != nil {
		return fmt.Errorf("could not read the migration ledger: %w", err)
	}
	if len(pending) > 0 {
		return fmt.Errorf("%d database migration(s) have not been applied: %s; apply them with the authorized migration step before starting this release",
			len(pending), strings.Join(pending, ", "))
	}
	return nil
}

// migrationQueryer is the read-only slice of *sql.DB / *sql.Tx used by the
// migration-ledger query. Keeping it as an interface lets the status command
// run the exact same SQL inside a read-only transaction.
type migrationQueryer interface {
	QueryRow(query string, args ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
}

// PendingMigrations inspects embedded migrations and reports the versions that have
// not yet been applied to the database, without executing any schema mutations.
func PendingMigrations(db *sql.DB) ([]string, error) {
	return pendingMigrations(db)
}

// PendingMigrationsReadOnly is the -migrate-status path. It reads the ledger
// inside a READ ONLY transaction and always rolls that transaction back, so a
// status command cannot write even if a future query is added by mistake.
func PendingMigrationsReadOnly(ctx context.Context, db *sql.DB) ([]string, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin read-only migration status transaction: %w", err)
	}
	pending, queryErr := pendingMigrations(tx)
	if rollbackErr := tx.Rollback(); rollbackErr != nil && queryErr == nil {
		return nil, fmt.Errorf("roll back migration status transaction: %w", rollbackErr)
	}
	return pending, queryErr
}

func pendingMigrations(q migrationQueryer) ([]string, error) {
	files, err := loadMigrations()
	if err != nil {
		return nil, err
	}

	applied := make(map[string]bool)
	var exists bool
	// to_regclass resolves through the search path, so this asks about the same
	// table the SELECT below reads. Filtering information_schema by name alone
	// would also match a schema_migrations in some other schema.
	err = q.QueryRow(`SELECT to_regclass('schema_migrations') IS NOT NULL`).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("check schema_migrations existence: %w", err)
	}

	if exists {
		rows, err := q.Query(`SELECT version FROM schema_migrations`)
		if err != nil {
			return nil, fmt.Errorf("read schema_migrations: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				return nil, fmt.Errorf("scan schema_migrations: %w", err)
			}
			applied[v] = true
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("iterate schema_migrations: %w", err)
		}
	}

	var pending []string
	for _, f := range files {
		if !applied[f.version] {
			pending = append(pending, f.version)
		}
	}
	return pending, nil
}
