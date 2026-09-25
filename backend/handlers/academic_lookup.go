package handlers

import (
	"errors"
	"log"
	"net/http"

	"school-backend/helpers"
)

// writeAcademicLookupError answers a failure from one of the school-configuration
// lookups -- helpers.ActiveAcademicSession, ActiveTerm, IsOfficialClass,
// OfficialClasses -- or from a handler helper built on the same shape, such as
// (*ResultHandler).resultContextNames.
//
// Those lookups can fail in two ways that are not the same kind of thing and
// must not be reported the same way:
//
//   - the school has not configured what was asked for, or the caller named a
//     class/session/term that does not exist. The caller can act on that, and
//     the message says what to do, so it goes out as a 400.
//   - the lookup could not be run at all: the database is unreachable, a column
//     is missing, the pool is exhausted. That is this server's fault, so it is
//     a 500 with a fixed message. The cause is not lost -- helpers.lookupFailed
//     logged it, with its full driver text, where the failure happened.
//
// The distinction is carried by helpers.ErrAcademicLookup. Before it existed,
// every one of these call sites did `writeJSONError(w, 400, err.Error())`,
// which answered a database outage with a 400 and put pgx's description of the
// connection into the response body. `context` is what the log line says this
// attempt was, e.g. "initialize payment: active session lookup".
func writeAcademicLookupError(w http.ResponseWriter, err error, context string) {
	if errors.Is(err, helpers.ErrAcademicLookup) {
		log.Printf("%s failed: %v", context, err)
		writeJSONError(w, http.StatusInternalServerError,
			"Could not read the school's academic configuration. Please try again.")
		return
	}
	writeJSONError(w, http.StatusBadRequest, err.Error())
}
