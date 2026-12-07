package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"school-backend/helpers"
	"school-backend/internal/dotenv"
	"school-backend/internal/dsn"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The two database configuration variables have deliberately different
// identities. A process that serves traffic gets the runtime DSN; a process
// that changes schema gets the migration DSN. Neither path falls back to the
// other (Checkpoint 4 C1).
const (
	EnvDatabaseURL          = "DATABASE_URL"
	EnvMigrationDatabaseURL = "MIGRATION_DATABASE_URL"
)

var dbPartNames = []string{"DB_USER", "DB_PASSWORD", "DB_HOST", "DB_PORT", "DB_NAME", "DB_SSLMODE"}

// buildDSNFromParts assembles a PostgreSQL connection string from discrete
// environment variables. This is a local-development convenience only: the
// caller must prove the resulting destination is loopback before using it.
func buildDSNFromParts() (string, bool) {
	user := os.Getenv("DB_USER")
	password := os.Getenv("DB_PASSWORD")
	host := os.Getenv("DB_HOST")
	port := os.Getenv("DB_PORT")
	name := os.Getenv("DB_NAME")

	if user == "" || host == "" || port == "" || name == "" {
		return "", false
	}

	sslMode := os.Getenv("DB_SSLMODE")
	if sslMode == "" {
		sslMode = "require"
	}

	userInfo := url.UserPassword(user, password)
	dsn := fmt.Sprintf("postgres://%s@%s:%s/%s?sslmode=%s", userInfo.String(), host, port, name, sslMode)
	return dsn, true
}

func anyDBPartsConfigured() bool {
	for _, name := range dbPartNames {
		if strings.TrimSpace(os.Getenv(name)) != "" {
			return true
		}
	}
	return false
}

// runtimeDSNFromEnv returns the web server's DSN. In a deployed environment it
// is DATABASE_URL and nothing else. A local development database may instead be
// assembled from DB_* — but only when APP_ENV explicitly names development or
// test AND the assembled DSN resolves to loopback. APP_ENV alone never makes a
// remote database eligible for the fallback.
func runtimeDSNFromEnv() (string, error) {
	runtimeURL := strings.TrimSpace(os.Getenv(EnvDatabaseURL))
	partsConfigured := anyDBPartsConfigured()

	if runtimeURL != "" {
		if partsConfigured {
			return "", errors.New("ambiguous database configuration: DATABASE_URL and DB_* variables are both set; unset the DB_* variables so the runtime identity has one configured target")
		}
		return runtimeURL, nil
	}

	if !helpers.IsLocalEnvironment() {
		if partsConfigured {
			return "", errors.New("database is not configured: DATABASE_URL is required in deployed environments; the DB_* fallback is disabled")
		}
		return "", errors.New("database is not configured: set DATABASE_URL")
	}

	if !partsConfigured {
		return "", errors.New("database is not configured: set DATABASE_URL, or complete the local-development DB_* variables")
	}

	localDSN, ok := buildDSNFromParts()
	if !ok {
		return "", errors.New("local-development DB_* database configuration is incomplete: set DB_HOST, DB_PORT, DB_USER and DB_NAME")
	}
	host, err := dsn.Host(localDSN)
	if err != nil {
		return "", fmt.Errorf("refusing local-development DB_* configuration because its destination cannot be verified: %v", err)
	}
	if !dsn.IsLocalHost(host) {
		return "", fmt.Errorf("refusing local-development DB_* fallback to non-loopback host %q: use DATABASE_URL explicitly for a remote database", host)
	}
	return localDSN, nil
}

// migrationDSNFromEnv returns the migration process's DSN. It is
// MIGRATION_DATABASE_URL and nothing else. Falling back to DATABASE_URL would
// silently lend the server's runtime credential to a schema-changing command.
func migrationDSNFromEnv() (string, error) {
	migrationURL := strings.TrimSpace(os.Getenv(EnvMigrationDatabaseURL))
	if migrationURL != "" {
		return migrationURL, nil
	}
	if strings.TrimSpace(os.Getenv(EnvDatabaseURL)) != "" {
		return "", errors.New("MIGRATION_DATABASE_URL is not set; refusing to use DATABASE_URL for a schema-changing migration command")
	}
	return "", errors.New("MIGRATION_DATABASE_URL is not set; the migration command requires a dedicated migration identity")
}

// DSNIsLocal reports whether a DSN's strict, text-derived destination is
// loopback. Unreadable destinations are not local.
func DSNIsLocal(raw string) bool {
	return dsn.IsLocal(raw)
}

// parseEnvInt reads an integer environment variable, falling back to defaultVal
// if unset, invalid, or less than minVal.
func parseEnvInt(key string, defaultVal int, minVal int) int {
	valStr := strings.TrimSpace(os.Getenv(key))
	if valStr == "" {
		return defaultVal
	}
	n, err := strconv.Atoi(valStr)
	if err != nil || n < minVal {
		return defaultVal
	}
	return n
}

// parseEnvDuration reads a duration environment variable (e.g. "5m", "30s"),
// falling back to defaultVal if unset, invalid, or non-positive.
func parseEnvDuration(key string, defaultVal time.Duration) time.Duration {
	valStr := strings.TrimSpace(os.Getenv(key))
	if valStr == "" {
		return defaultVal
	}
	d, err := time.ParseDuration(valStr)
	if err != nil || d <= 0 {
		return defaultVal
	}
	return d
}

// openDB opens and pings a connection pool and does NOTHING else: no migration
// and no schema fallback. The DSN is supplied by a role-specific resolver so
// runtime and migration commands cannot share credentials by accident.
func openDB(resolve func() (string, error)) (*sql.DB, error) {
	if err := dotenv.Load(); err != nil {
		return nil, fmt.Errorf("failed loading .env file: %w", err)
	}

	rawDSN, err := resolve()
	if err != nil {
		return nil, err
	}
	if err := refuseRemoteDatabaseInTestBinary(rawDSN); err != nil {
		return nil, err
	}

	db, err := sql.Open("pgx", rawDSN)
	if err != nil {
		return nil, fmt.Errorf("can't create handle for future connection: %w", err)
	}

	maxOpen := parseEnvInt("DB_MAX_OPEN_CONNS", 5, 1)
	maxIdle := parseEnvInt("DB_MAX_IDLE_CONNS", 2, 0)
	if maxIdle > maxOpen {
		maxIdle = maxOpen
	}
	connMaxLifetime := parseEnvDuration("DB_CONN_MAX_LIFETIME", 5*time.Minute)
	connMaxIdleTime := parseEnvDuration("DB_CONN_MAX_IDLE_TIME", 2*time.Minute)

	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)
	db.SetConnMaxLifetime(connMaxLifetime)
	db.SetConnMaxIdleTime(connMaxIdleTime)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		// Do not wrap the driver error: pgx can include host/user/database
		// details from the DSN. The variable name is the actionable part.
		return nil, errors.New("can't establish connection to PostgreSQL: check the configured database DSN and network access")
	}
	return db, nil
}

// OpenRuntimeDB opens the web server's database handle. It reads DATABASE_URL
// only in a deployed environment. It never reads MIGRATION_DATABASE_URL and
// never provisions schema.
func OpenRuntimeDB() (*sql.DB, error) {
	return openDB(runtimeDSNFromEnv)
}

// OpenMigrationDB opens the migration process's database handle. It reads
// MIGRATION_DATABASE_URL only and never falls back to DATABASE_URL.
func OpenMigrationDB() (*sql.DB, error) {
	return openDB(migrationDSNFromEnv)
}

// refuseRemoteDatabaseInTestBinary means that even a DATABASE_URL exported in a
// developer's shell cannot connect a test binary to a remote server through the
// production connection path. Tests that need a database use internal/testdb.
// A DSN whose destination cannot be determined is refused, not treated as local.
func refuseRemoteDatabaseInTestBinary(rawDSN string) error {
	if !dotenv.IsTestBinary() {
		return nil
	}
	host, err := dsn.Host(rawDSN)
	if err != nil {
		return fmt.Errorf("refusing to connect a test binary through the application database path: %v", err)
	}
	if !dsn.IsLocalHost(host) {
		return errors.New("refusing to connect a test binary to a non-local database through the application database path")
	}
	return nil
}

// ConnectDB opens the runtime connection pool and installs it as the session
// store. It performs no DDL: schema creation belongs exclusively to the
// separately authorized -migrate command. A database with no applied migrations
// is rejected by main's VerifySchemaCurrent check rather than silently created.
func ConnectDB() (*sql.DB, error) {
	db, err := OpenRuntimeDB()
	if err != nil {
		return nil, err
	}
	helpers.SetSessionDB(db)
	return db, nil
}
