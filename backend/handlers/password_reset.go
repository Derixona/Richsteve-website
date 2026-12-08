package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"school-backend/email"
	"school-backend/helpers"
	"school-backend/middleware"
)

const (
	passwordResetTTL        = 30 * time.Minute
	passwordResetPerHour    = 3
	passwordResetBodyLimit  = 16 << 10
	passwordResetConcurrent = 8
	passwordResetWorkLimit  = 45 * time.Second
	// passwordResetGenericMessage is the ONLY answer a request gets, whether or
	// not the address belongs to anyone.
	passwordResetGenericMessage = "If that email address belongs to an account, a password reset link has been sent to it. The link works once and expires in 30 minutes."
)

// sendPasswordResetEmail is the mail seam.
var sendPasswordResetEmail = email.SendEmail

// resetRoleTables is the fixed map from a stored role to its table. The table name
// in the SQL below only ever comes from here.
var resetRoleTables = map[string]string{
	helpers.RoleStudent: "students",
	helpers.RoleTeacher: "teachers",
	helpers.RoleParent:  "parents",
}

// PasswordResetHandler is self-service password recovery (audit RSA-011).
//
// The environment-configured admin and admin-staff accounts are not covered: they
// have no email address on record, and a web-reachable way to take over the main
// administrator is not something to add by default. Their recovery is the operator
// replacing the hash in the environment.
type PasswordResetHandler struct {
	DB *sql.DB

	// slots bounds concurrent background work, so a flood of requests cannot turn
	// into a flood of bcrypt-free queries and outgoing mail.
	slots chan struct{}
	// runInBackground exists so a test can run the work inline.
	runInBackground func(func())
}

func NewPasswordResetHandler(db *sql.DB) *PasswordResetHandler {
	return &PasswordResetHandler{
		DB:              db,
		slots:           make(chan struct{}, passwordResetConcurrent),
		runInBackground: func(work func()) { go work() },
	}
}

func hashResetToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// RequestReset answers POST /password/forgot.
//
// Everything that depends on whether the account exists happens AFTER the response
// has been decided: the answer's content AND its timing are the same for a real
// address and a made-up one. Waiting for the mail provider inline would make a real
// address visibly slower, which is account enumeration by stopwatch.
func (h *PasswordResetHandler) RequestReset(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, passwordResetBodyLimit)
	var req struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Enter your email address.")
		return
	}
	address := strings.TrimSpace(req.Email)
	if address == "" || len(address) > 254 || !strings.Contains(address, "@") {
		writeJSONError(w, http.StatusBadRequest, "Enter your email address.")
		return
	}

	requestedIP := middleware.ClientAddress(r)
	select {
	case h.slots <- struct{}{}:
		h.runInBackground(func() {
			defer func() { <-h.slots }()
			ctx, cancel := context.WithTimeout(context.Background(), passwordResetWorkLimit)
			defer cancel()
			h.issueTokens(ctx, address, requestedIP)
		})
	default:
		log.Printf("password reset: busy; a request from %s was not processed", requestedIP)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"message": passwordResetGenericMessage})
}

type resetAccount struct {
	id, role, name string
}

// findResetAccounts returns the active accounts holding this address. Students,
// teachers and parents are separate tables, and one person may legitimately have
// an account in more than one of them. Each gets its own link.
func (h *PasswordResetHandler) findResetAccounts(ctx context.Context, address string) ([]resetAccount, error) {
	rows, err := h.DB.QueryContext(ctx, `
		SELECT id::text, 'student', full_name FROM students WHERE FALSE
		UNION ALL
		SELECT id::text, 'teacher', full_name FROM teachers WHERE LOWER(email) = LOWER($1)
		UNION ALL
		SELECT id::text, 'parent', full_name FROM parents WHERE LOWER(email) = LOWER($1) AND status <> 'inactive'
	`, address)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var accounts []resetAccount
	for rows.Next() {
		var a resetAccount
		if err := rows.Scan(&a.id, &a.role, &a.name); err != nil {
			return nil, err
		}
		accounts = append(accounts, a)
	}
	return accounts, rows.Err()
}

func (h *PasswordResetHandler) issueTokens(ctx context.Context, address, requestedIP string) {
	baseURL := helpers.PublicBaseURL()
	if baseURL == "" {
		log.Printf("password reset: APP_BASE_URL is not set; no link can be sent")
		return
	}
	accounts, err := h.findResetAccounts(ctx, address)
	if err != nil {
		log.Printf("password reset: account lookup failed: %v", err)
		return
	}
	for _, account := range accounts {
		h.issueToken(ctx, account, address, baseURL, requestedIP)
	}
}

func (h *PasswordResetHandler) issueToken(ctx context.Context, account resetAccount, address, baseURL, requestedIP string) {
	// Per-account limit, on top of the per-address one on the route: nobody can use
	// this endpoint to fill somebody's inbox.
	var recent int
	if err := h.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM password_reset_tokens
		WHERE role = $1 AND user_id = $2 AND created_at > NOW() - INTERVAL '1 hour'
	`, account.role, account.id).Scan(&recent); err != nil {
		log.Printf("password reset: rate check failed for %s %s: %v", account.role, account.id, err)
		return
	}
	if recent >= passwordResetPerHour {
		log.Printf("password reset: %s %s has reached the hourly limit (request from %s)", account.role, account.id, requestedIP)
		return
	}

	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		log.Printf("password reset: could not generate a token: %v", err)
		return
	}
	token := hex.EncodeToString(raw[:])

	// Only the newest link works.
	if _, err := h.DB.ExecContext(ctx, `
		UPDATE password_reset_tokens SET invalidated_at = NOW()
		WHERE role = $1 AND user_id = $2 AND used_at IS NULL AND invalidated_at IS NULL
	`, account.role, account.id); err != nil {
		log.Printf("password reset: could not retire earlier links for %s %s: %v", account.role, account.id, err)
		return
	}
	if _, err := h.DB.ExecContext(ctx, `
		INSERT INTO password_reset_tokens (token_hash, user_id, role, requested_ip, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`, hashResetToken(token), account.id, account.role, requestedIP, time.Now().Add(passwordResetTTL)); err != nil {
		log.Printf("password reset: could not store a token for %s %s: %v", account.role, account.id, err)
		return
	}

	link := baseURL + "/reset-password?token=" + url.QueryEscape(token)
	body := fmt.Sprintf(
		"Dear %s,\n\nA password reset was requested for your Richsteve Academy %s account.\n\n"+
			"Open this link to choose a new password. It works once and expires in 30 minutes:\n%s\n\n"+
			"If you did not ask for this, you can ignore this message and your password will not change.\n\n"+
			"Regards,\nRichsteve Academy",
		account.name, account.role, link,
	)
	if err := sendPasswordResetEmail(address, "Reset your Richsteve Academy password", body); err != nil {
		// Not told to the requester, because that would reveal the account exists.
		// A link nobody received is retired rather than left live.
		log.Printf("password reset: email to %s %s could not be sent: %v", account.role, account.id, err)
		if _, dbErr := h.DB.ExecContext(ctx, `UPDATE password_reset_tokens SET invalidated_at = NOW() WHERE token_hash = $1`, hashResetToken(token)); dbErr != nil {
			log.Printf("password reset: could not retire an undelivered link: %v", dbErr)
		}
		return
	}
	log.Printf("password reset: link issued for %s %s (request from %s)", account.role, account.id, requestedIP)
}

// CompleteReset answers POST /password/reset.
//
// The token is consumed by a single conditional UPDATE, so of two simultaneous
// requests exactly one can win, and the password change, the consumption and the
// session revocation commit together or not at all.
func (h *PasswordResetHandler) CompleteReset(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, passwordResetBodyLimit)
	var req struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request")
		return
	}
	token := strings.TrimSpace(req.Token)
	newPassword := req.NewPassword
	if len(newPassword) < helpers.MinPasswordLength {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("Your new password must be at least %d characters.", helpers.MinPasswordLength))
		return
	}
	const invalidLink = "This reset link is invalid or has expired. Please request a new one."
	if token == "" {
		writeJSONError(w, http.StatusBadRequest, invalidLink)
		return
	}
	// Hash before touching the transaction: bcrypt is slow, and a row lock should
	// not wait on it.
	newHash, err := helpers.HashPassword(newPassword)
	if err != nil {
		writePasswordHashError(w, err, "reset password")
		return
	}

	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		log.Printf("password reset: begin failed: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Your password could not be changed. Please try again.")
		return
	}
	defer tx.Rollback() //nolint:errcheck

	var userID, role string
	err = tx.QueryRowContext(r.Context(), `
		UPDATE password_reset_tokens SET used_at = NOW()
		WHERE token_hash = $1 AND used_at IS NULL AND invalidated_at IS NULL AND expires_at > NOW()
		RETURNING user_id, role
	`, hashResetToken(token)).Scan(&userID, &role)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSONError(w, http.StatusBadRequest, invalidLink)
		return
	}
	if err != nil {
		log.Printf("password reset: token check failed: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Your password could not be changed. Please try again.")
		return
	}
	if role == "student" {
		writeJSONError(w, 410, "Student accounts are no longer used")
		return
	}
	if role == "parent" {
		if err := ValidateParentPassword(newPassword); err != nil {
			writeJSONError(w, 400, err.Error())
			return
		}
	}
	table, ok := resetRoleTables[role]
	if !ok {
		log.Printf("password reset: token carries unknown role %q", role)
		writeJSONError(w, http.StatusBadRequest, invalidLink)
		return
	}

	result, err := tx.ExecContext(r.Context(), "UPDATE "+table+" SET password_hashed = $1, is_first_login = FALSE WHERE id = $2", newHash, userID)
	if err != nil {
		log.Printf("password reset: update failed for %s %s: %v", role, userID, err)
		writeJSONError(w, http.StatusInternalServerError, "Your password could not be changed. Please try again.")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		writeJSONError(w, http.StatusBadRequest, invalidLink)
		return
	}
	// Reaching this link proves ownership of the address, exactly as activation does,
	// so a parent whose activation link expired recovers through here.
	if role == helpers.RoleParent {
		if _, err := tx.ExecContext(r.Context(), `UPDATE parents SET status = 'active', is_active = TRUE, activated_at = NOW() WHERE id = $1 AND status = 'pending_activation'`, userID); err != nil {
			log.Printf("password reset: activating parent %s failed: %v", userID, err)
			writeJSONError(w, http.StatusInternalServerError, "Your password could not be changed. Please try again.")
			return
		}
	}
	// Whoever had the old password is signed out everywhere.
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM sessions WHERE user_id = $1 AND role = $2`, userID, role); err != nil {
		log.Printf("password reset: session revocation failed for %s %s: %v", role, userID, err)
		writeJSONError(w, http.StatusInternalServerError, "Your password could not be changed. Please try again.")
		return
	}
	if err := tx.Commit(); err != nil {
		log.Printf("password reset: commit failed for %s %s: %v", role, userID, err)
		writeJSONError(w, http.StatusInternalServerError, "Your password could not be changed. Please try again.")
		return
	}
	log.Printf("password reset: completed for %s %s from %s", role, userID, middleware.ClientAddress(r))

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Your password has been changed. You can now sign in."})
}
