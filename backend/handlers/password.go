package handlers

import (
	"errors"
	"log"
	"net/http"

	"golang.org/x/crypto/bcrypt"
)

// bcryptMaxPasswordBytes is the length bcrypt itself accepts. It hashes at most
// the first 72 bytes of its input, and x/crypto refuses anything longer with
// bcrypt.ErrPasswordTooLong rather than silently truncating.
const bcryptMaxPasswordBytes = 72

// writePasswordHashError answers a failed helpers.HashPassword call on a
// password that came from the request.
//
// The two failures it separates are not the same kind of thing:
//
//   - the password is longer than bcrypt accepts. That is the caller's input,
//     so it is a 400 -- and it has to SAY so. Stored passwords are checked
//     against the same limit at login, so a password over it can never be
//     logged into afterwards; letting it be stored would lock the account out
//     of the account it was just set on.
//   - bcrypt itself failed: no memory, or a cost the machine cannot run. That
//     is this server's fault, so it is a 500 with a fixed message, and the
//     cause is logged where it happened.
//
// Before this, the same failure was answered four different ways across the
// four handlers that hash a caller-supplied password: 500 "Failed to secure
// your new password", 500 "Failed to hash new password", and 400 "Password
// error" -- the last of which named neither the field nor the problem. `action`
// is what the log line says was being attempted, e.g. "change password".
func writePasswordHashError(w http.ResponseWriter, err error, action string) {
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		log.Printf("%s: refused a password longer than %d bytes", action, bcryptMaxPasswordBytes)
		writeJSONError(w, http.StatusBadRequest,
			"Password must be 72 characters or fewer")
		return
	}
	log.Printf("%s: hashing the password failed: %v", action, err)
	writeJSONError(w, http.StatusInternalServerError, "Failed to secure the password")
}
