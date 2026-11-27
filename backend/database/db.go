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

	_ "github.com/jackc/pgx/v5/stdlib"
)

// buildDSNFromParts assembles a PostgreSQL connection string from discrete
// environment variables. This is kept as a fallback for local development
// setups that prefer DB_HOST/DB_USER/etc. over a single DATABASE_URL.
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

// resolveDSN returns the PostgreSQL connection string to use, preferring
// DATABASE_URL (the standard way to connect to Neon) and falling back to
// discrete DB_* variables for local setups.
func resolveDSN() (string, error) {
	if dsn := strings.TrimSpace(os.Getenv("DATABASE_URL")); dsn != "" {
		return dsn, nil
	}

	if dsn, ok := buildDSNFromParts(); ok {
		return dsn, nil
	}

	return "", fmt.Errorf("database is not configured: set DATABASE_URL (recommended for Neon) or DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME")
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

// OpenDB opens and pings a connection pool and does NOTHING else: no migration
// and no schema fallback. It is what -migrate-status uses, because a command that
// reports on a production database must not be able to change it (audit RSA-006).
func OpenDB() (*sql.DB, error) {
	if err := dotenv.Load(); err != nil {
		return nil, fmt.Errorf("failed loading .env file: %w", err)
	}

	dsn, err := resolveDSN()
	if err != nil {
		return nil, err
	}
	if err := refuseRemoteDatabaseInTestBinary(dsn); err != nil {
		return nil, err
	}

	db, err := sql.Open("pgx", dsn)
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
		return nil, fmt.Errorf("can't establish connection to PostgreSQL: %w", err)
	}
	return db, nil
}

// refuseRemoteDatabaseInTestBinary means that even a DATABASE_URL exported in a
// developer's shell cannot connect a test binary to a remote server through the
// production connection path. Tests that need a database use internal/testdb.
func refuseRemoteDatabaseInTestBinary(dsn string) error {
	if !dotenv.IsTestBinary() {
		return nil
	}
	host := "localhost"
	if strings.Contains(dsn, "://") {
		// An unparseable URL falls through as local on purpose: the driver will
		// reject it, and that rejection is what TestMalformedDatabaseURL checks.
		if u, err := url.Parse(dsn); err == nil && u.Hostname() != "" {
			host = u.Hostname()
		}
	}
	if host != "localhost" && host != "127.0.0.1" && host != "::1" {
		return errors.New("refusing to connect a test binary to a non-local database through ConnectDB")
	}
	return nil
}

// ConnectDB opens a connection pool to the PostgreSQL database (Neon or any
// other PostgreSQL-compatible server), verifies connectivity, and prepares
// the session table used for authentication tokens.
//
// The server's own path. Schema changes never happen here in production:
// migrations are a separate, explicit `-migrate` step, and the Ensure* fallbacks
// below only run DDL in an explicitly local environment
// (helpers.RuntimeSchemaFallbackEnabled).
func ConnectDB() (*sql.DB, error) {
	db, err := OpenDB()
	if err != nil {
		return nil, err
	}

	helpers.SetSessionDB(db)
	if err := helpers.EnsureSessionTable(); err != nil {
		db.Close()
		return nil, fmt.Errorf("can't prepare session store: %w", err)
	}
	if err := helpers.EnsureAdminCredentialsTable(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("can't prepare admin credentials store: %w", err)
	}
	if err := helpers.EnsureAcademicManagementTables(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("can't prepare academic management store: %w", err)
	}

	return db, nil
}
