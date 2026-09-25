package handlers

import (
	"log"
	"net/http"
)

// writeRowsError answers a result set that could not be read to the end.
//
// WHY A PARTIAL LIST IS NOT AN OPTION. `for rows.Next()` stops for two reasons:
// the set is exhausted, or the read failed. Only rows.Err() tells them apart,
// and until it was checked the list endpoints below answered 200 with whatever
// they had managed to read -- so a connection lost half way through produced a
// class roster, a fee list or a promotion sheet that was short by an unknown
// amount and said nothing about it. That is the same wrong-answer-that-looks-
// complete the attendance page guards against (a failed query there answers 500
// rather than "No records found"), and it matters more here: an admin promotes
// the students they can see.
//
// The scan-error branches had the same shape for the same reason: `log.Printf;
// continue` dropped the row and carried on. A row that cannot be read is a bug
// in the query or the schema, not a row to skip.
//
// Every one of these handlers writes its response AFTER the loop, so failing
// here still has a clean status code to send.
func writeRowsError(w http.ResponseWriter, what string, err error) {
	log.Printf("Error reading %s: %v", what, err)
	writeJSONError(w, http.StatusInternalServerError, "Could not read the "+what)
}
