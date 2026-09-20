package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"net/mail"
	"school-backend/email"
	"strings"
)

type EmailHandler struct {
	DB *sql.DB
}

// emailMaxRecipientRunes bounds what can be handed to the mailer as an address.
//
// RFC 5321 caps a forward-path at 256 octets; 320 is the practical ceiling once
// a display name is allowed for. Anything longer is not an address, and passing
// it on only produces a confusing failure from the SMTP server.
const emailMaxRecipientRunes = 320

// validRecipient reports whether s is a single, syntactically valid email
// address.
//
// This is checked here rather than left to the SMTP server for three reasons.
// The mailer would otherwise reject it at send time with a driver error that
// this handler used to put in the response body; an address carrying a newline
// is exactly the shape used to try to smuggle extra SMTP headers, and rejecting
// it before the mailer is a second line of defence behind mail.v2's own
// encoding; and a typo answers instantly instead of after a 15-second SMTP
// timeout. net/mail.ParseAddress parses a full RFC 5322 address, so it rejects
// the embedded-comma and unquoted-display-name cases a naive split would let
// through.
func validRecipient(s string) bool {
	if s == "" || len(s) > emailMaxRecipientRunes {
		return false
	}
	addr, err := mail.ParseAddress(s)
	if err != nil {
		return false
	}
	// ParseAddress accepts "Name <a@b>" and returns the address part. The SMTP
	// envelope needs the address itself, and a display name here is more likely
	// to be an attempt at header injection than a real label on a form that
	// asks only for a recipient. Require the input to BE the address.
	return addr.Address == s && strings.Contains(addr.Address, "@")
}

func (h *EmailHandler) SendEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To      string `json:"to"`
		Subject string `json:"subject"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	req.To = strings.TrimSpace(req.To)
	req.Subject = strings.TrimSpace(req.Subject)
	req.Body = strings.TrimSpace(req.Body)
	if req.To == "" || req.Subject == "" || req.Body == "" {
		writeJSONError(w, http.StatusBadRequest, "To, subject and body are required")
		return
	}
	if !validRecipient(req.To) {
		writeJSONError(w, http.StatusBadRequest, "Please enter a single valid email address")
		return
	}
	if err := email.SendEmail(req.To, req.Subject, req.Body); err != nil {
		// The mailer's errors describe the SMTP conversation -- the host and
		// port it dialled, and on an authentication failure the username. None
		// of that belongs in an HTTP response, so it is logged here and the
		// caller is told only that the send did not happen. "Failed to send
		// email: <detail>" was the previous behaviour.
		log.Printf("send email to %s failed: %v", req.To, err)
		writeJSONError(w, http.StatusBadGateway,
			"The school's mail server could not send that message. Please try again.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Email sent successfully"})
}
