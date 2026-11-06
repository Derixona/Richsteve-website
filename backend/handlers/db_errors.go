package handlers

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

// isMissingSchema reports whether err means a table or column does not exist:
// a migration this release depends on has not been applied. Callers answer 503,
// because retrying later (after the migration) is the right thing to do and a
// 200 would be a lie.
func isMissingSchema(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "42P01" || pgErr.Code == "42703"
	}
	return false
}

// isBodyTooLarge reports whether a read failed at a MaxBytesReader limit.
func isBodyTooLarge(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}
