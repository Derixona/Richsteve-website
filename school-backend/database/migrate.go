package database

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log"
	"os"
	"sort"
	"strings"

	"school-backend/migrations"
)

// migrationLockID is an arbitrary but fixed application-wide identifier used
// with pg_advisory_xact_lock so that two server instances starting at the same
// time cannot apply the same migration concurrently.
const migrationLockID int64 = 8265104472301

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
		files = append(files, migrationFile{
			version:  entry.Name(),
			body:     string(body),
			checksum: hex.EncodeToString(sum[:]),
		})
	}

	if len(files) == 0 {
		return nil, fmt.Errorf("no .sql migrations were embedded")
	}

	sort.Slice(files, func(i, j int) bool { return files[i].version < files[j].version })
	return files, nil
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
func RunMigrations(db *sql.DB) error {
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
		if existing, ok := applied[file.version]; ok {
			if existing != file.checksum {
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
// It defaults to true -- a server whose schema is missing is not usefully
// "up" -- but can be turned off with AUTO_MIGRATE=false for deployments that
// apply migrations as a separate release step.
func autoMigrateEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("AUTO_MIGRATE"))) {
	case "false", "0", "no", "off":
		return false
	default:
		return true
	}
}
