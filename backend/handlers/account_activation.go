package handlers

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"

	"school-backend/email"
	"school-backend/helpers"
	"school-backend/middleware"
)

// accountActivationTTL is how long a link works. Longer than a reset link, because
// this one is expected: families do not all read email the same day. An expired link
// is not a dead end, since "Forgot password?" sends a new way in to the same address.
const accountActivationTTL = 72 * time.Hour

// sendAccountEmail is the mail seam for messages that grant access to an account.
//
// It takes ONE recipient, the account's owner, and that is the point. These messages
// used to go through NotifyStudentAndParent, which also copied the body to any parent
// linked to the student: the student's one-time password included (RSA-033). A link
// that opens an account must never be sent to anyone else.
var sendAccountEmail = email.SendEmail

var errNoPublicBaseURL = errors.New("APP_BASE_URL is not set, so no link can be built")

// issueActivationLink retires any earlier link for the account and creates a new one,
// inside the caller's transaction, so it only exists if the caller commits.
func issueActivationLink(ctx context.Context, tx *sql.Tx, role, userID, requestedBy string) (string, error) {
	baseURL := helpers.PublicBaseURL()
	if baseURL == "" {
		return "", errNoPublicBaseURL
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw[:])
	if _, err := tx.ExecContext(ctx, `
		UPDATE account_activation_tokens SET invalidated_at = NOW()
		WHERE role = $1 AND user_id = $2 AND used_at IS NULL AND invalidated_at IS NULL
	`, role, userID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO account_activation_tokens (token_hash, user_id, role, requested_by, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`, hashResetToken(token), userID, role, requestedBy, time.Now().Add(accountActivationTTL)); err != nil {
		return "", err
	}
	return baseURL + "/activate?token=" + url.QueryEscape(token), nil
}

func activationInstructions(link string) string {
	return "Open this link to activate your account and choose your own password. " +
		"It works once and expires in 72 hours:\n" + link + "\n\n" +
		"If the link has expired, use \"Forgot password?\" on the sign-in page.\n\n" +
		"If you were not expecting this, please contact the school office."
}

// sendStaffOrParentActivation emails a new teacher or parent their link. The token
// commits only if the provider accepted the message.
func sendStaffOrParentActivation(ctx context.Context, db *sql.DB, role, accountLabel, userID, fullName, address, requestedBy string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	link, err := issueActivationLink(ctx, tx, role, userID, requestedBy)
	if err != nil {
		return err
	}
	if strings.TrimSpace(accountLabel) == "" {
		accountLabel = role
	}
	body := fmt.Sprintf("Dear %s,\n\nYour Richsteve Academy %s account has been created. Your username is this email address.\n\n%s\n\nRegards,\nRichsteve Academy",
		fullName, accountLabel, activationInstructions(link))
	if err := sendAccountEmail(strings.TrimSpace(address), "Activate your Richsteve Academy account", body); err != nil {
		return err
	}
	return tx.Commit()
}

// activationTargets is the fixed map from a stored role to its account table. The table
// name in the SQL below only ever comes from here.
var activationTargets = map[string]struct{ table, condition string }{
	helpers.RoleStudent: {"students", " AND status = 'active'"},
	helpers.RoleTeacher: {"teachers", ""},
	helpers.RoleParent:  {"parents", " AND status <> 'inactive'"},
}

// AccountActivationHandler completes activation and resends links.
type AccountActivationHandler struct {
	DB *sql.DB
}

func NewAccountActivationHandler(db *sql.DB) *AccountActivationHandler {
	return &AccountActivationHandler{DB: db}
}

const invalidActivationLink = "This activation link is invalid, has expired, or has already been used. Please use \"Forgot password?\" on the sign-in page, or contact the school office."

// CompleteActivation answers POST /account/activate.
//
// The token is consumed by one conditional UPDATE, so a replay or a simultaneous
// second request finds nothing. The password can only be set while the account still
// awaits its first login, so a leaked old link cannot take over an account in use.
// Every failure gives the same answer, revealing nothing about the account.
func (h *AccountActivationHandler) CompleteActivation(w http.ResponseWriter, r *http.Request) {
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
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("Your password must be at least %d characters.", helpers.MinPasswordLength))
		return
	}
	if token == "" {
		writeJSONError(w, http.StatusBadRequest, invalidActivationLink)
		return
	}
	newHash, err := helpers.HashPassword(newPassword)
	if err != nil {
		writePasswordHashError(w, err, "activate account")
		return
	}

	const failed = "Your account could not be activated. Please try again."
	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		log.Printf("event=activation_failed stage=begin error=%q", err)
		writeJSONError(w, http.StatusInternalServerError, failed)
		return
	}
	defer tx.Rollback() //nolint:errcheck

	var userID, role string
	err = tx.QueryRowContext(r.Context(), `
		UPDATE account_activation_tokens SET used_at = NOW()
		WHERE token_hash = $1 AND used_at IS NULL AND invalidated_at IS NULL AND expires_at > NOW()
		RETURNING user_id, role
	`, hashResetToken(token)).Scan(&userID, &role)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSONError(w, http.StatusBadRequest, invalidActivationLink)
		return
	}
	if err != nil {
		log.Printf("event=activation_failed stage=token error=%q", err)
		writeJSONError(w, http.StatusInternalServerError, failed)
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
	target, ok := activationTargets[role]
	if !ok {
		writeJSONError(w, http.StatusBadRequest, invalidActivationLink)
		return
	}
	result, err := tx.ExecContext(r.Context(),
		"UPDATE "+target.table+" SET password_hashed = $1, is_first_login = FALSE WHERE id = $2 AND is_first_login = TRUE"+target.condition,
		newHash, userID)
	if err != nil {
		log.Printf("event=activation_failed stage=account role=%s user=%s error=%q", role, userID, err)
		writeJSONError(w, http.StatusInternalServerError, failed)
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		// Already activated, or no longer an account that may be: the link is spent.
		writeJSONError(w, http.StatusBadRequest, invalidActivationLink)
		return
	}
	if role == helpers.RoleParent {
		if _, err := tx.ExecContext(r.Context(), `UPDATE parents SET status = 'active', is_active = TRUE, activated_at = NOW() WHERE id = $1 AND status = 'pending_activation'`, userID); err != nil {
			log.Printf("event=activation_failed stage=parent_status user=%s error=%q", userID, err)
			writeJSONError(w, http.StatusInternalServerError, failed)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		log.Printf("event=activation_failed stage=commit role=%s user=%s error=%q", role, userID, err)
		writeJSONError(w, http.StatusInternalServerError, failed)
		return
	}
	log.Printf("event=account_activated role=%s user=%s from=%s", role, userID, middleware.ClientAddress(r))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Your account is active. You can now sign in with your new password."})
}

// ResendActivation answers POST /account/{role}/{id}/resend-activation for the office:
// a new link for a teacher or parent who has not yet activated. It never touches a
// password, so it cannot be used to take an account over or lock someone out.
func (h *AccountActivationHandler) ResendActivation(w http.ResponseWriter, r *http.Request) {
	callerRole, _ := middleware.RoleFromContext(r)
	if callerRole != "admin" && callerRole != "staff" {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}
	callerID, _ := middleware.UserIDFromContext(r)
	role := mux.Vars(r)["role"]
	if role != helpers.RoleTeacher && role != helpers.RoleParent {
		writeJSONError(w, http.StatusBadRequest, "Only teacher and parent accounts are resent from here")
		return
	}
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid account")
		return
	}
	var fullName, address string
	err = h.DB.QueryRowContext(r.Context(), "SELECT full_name, email FROM "+activationTargets[role].table+" WHERE id = $1 AND is_first_login = TRUE", id).Scan(&fullName, &address)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSONError(w, http.StatusConflict, "This account is already activated, or does not exist.")
		return
	}
	if err != nil {
		log.Printf("event=activation_failed stage=lookup role=%s user=%d error=%q", role, id, err)
		writeJSONError(w, http.StatusInternalServerError, "The link could not be sent")
		return
	}
	accountLabel := role
	if role == helpers.RoleTeacher {
		var employeeRole string
		if err := h.DB.QueryRowContext(r.Context(), "SELECT COALESCE(employee_role, '') FROM teachers WHERE id = $1", id).Scan(&employeeRole); err == nil && strings.EqualFold(strings.TrimSpace(employeeRole), "admin staff") {
			accountLabel = "admin staff"
		}
	}
	if err := sendStaffOrParentActivation(r.Context(), h.DB, role, accountLabel, strconv.Itoa(id), fullName, address, callerID); err != nil {
		log.Printf("event=activation_email_failed role=%s user=%d error=%q", role, id, err)
		writeJSONError(w, http.StatusBadGateway, "The email could not be sent. Please check the email settings and try again.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "A new activation link has been sent. Any earlier link no longer works."})
}
