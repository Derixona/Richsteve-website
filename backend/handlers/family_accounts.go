package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"school-backend/helpers"
	"school-backend/middleware"
)

// NormalizeParentPhone accepts Nigerian local numbers and international E.164.
func NormalizeParentPhone(raw string) (string, error) {
	var out strings.Builder
	for _, c := range strings.TrimSpace(raw) {
		if c >= '0' && c <= '9' || c == '+' {
			out.WriteRune(c)
		} else if !strings.ContainsRune(" ()-", c) {
			return "", fmt.Errorf("enter a valid phone number")
		}
	}
	s := out.String()
	if len(s) == 11 && strings.HasPrefix(s, "0") {
		s = "+234" + s[1:]
	} else if len(s) == 13 && strings.HasPrefix(s, "234") {
		s = "+" + s
	}
	if len(s) < 9 || len(s) > 16 || s[0] != '+' || s[1] == '0' {
		return "", fmt.Errorf("use a Nigerian phone number or international format, for example +2348012345678")
	}
	for _, c := range s[1:] {
		if c < '0' || c > '9' {
			return "", fmt.Errorf("enter a valid phone number")
		}
	}
	return s, nil
}

func ValidateParentPassword(password string) error {
	if utf8.RuneCountInString(password) < 8 || len(password) > 72 {
		return fmt.Errorf("password must have at least 8 characters and no more than 72 bytes")
	}
	var upper, lower, number, special bool
	for _, c := range password {
		switch {
		case unicode.IsUpper(c):
			upper = true
		case unicode.IsLower(c):
			lower = true
		case unicode.IsDigit(c):
			number = true
		case unicode.IsPunct(c) || unicode.IsSymbol(c):
			special = true
		}
	}
	if !upper || !lower || !number || !special {
		return fmt.Errorf("password must include uppercase, lowercase, a number and a special character")
	}
	return nil
}

func randomFamilyToken() (string, error) {
	var b [32]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}
func validOptionalEmail(raw string) bool {
	if raw == "" {
		return true
	}
	a, e := mail.ParseAddress(raw)
	return e == nil && a.Address == raw && len(raw) <= 150
}

func (h *ParentHandler) SelfRegister(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var req struct {
		FullName string `json:"full_name"`
		Email    string `json:"email"`
		Phone    string `json:"phone_number"`
		Password string `json:"password"`
		Confirm  string `json:"confirm_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, 400, "Invalid registration details")
		return
	}
	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	phone, err := NormalizeParentPhone(req.Phone)
	if err != nil {
		writeJSONError(w, 400, err.Error())
		return
	}
	if utf8.RuneCountInString(req.FullName) < 2 || len(req.FullName) > 150 || !validOptionalEmail(req.Email) {
		writeJSONError(w, 400, "Enter your full name and a valid email, or leave email blank")
		return
	}
	if err := ValidateParentPassword(req.Password); err != nil {
		writeJSONError(w, 400, err.Error())
		return
	}
	if req.Password != req.Confirm {
		writeJSONError(w, 400, "Passwords do not match")
		return
	}
	hash, err := helpers.HashPassword(req.Password)
	if err != nil {
		writePasswordHashError(w, err, "parent registration")
		return
	}
	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSONError(w, 500, "Registration unavailable")
		return
	}
	defer tx.Rollback()
	// Legacy shared/ambiguous phones were deliberately not backfilled into
	// phone_login. Do not create a duplicate person through that gap.
	var phoneExists bool
	digits := strings.TrimPrefix(phone, "+")
	local := digits
	if strings.HasPrefix(digits, "234") {
		local = "0" + strings.TrimPrefix(digits, "234")
	}
	if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM parents WHERE phone_login=$1 OR regexp_replace(phone_number,'[^0-9]','','g') IN ($2,$3))`, phone, digits, local).Scan(&phoneExists); err != nil {
		writeJSONError(w, 500, "Registration unavailable")
		return
	}
	if phoneExists {
		writeJSONError(w, 409, "An account already uses these details. Sign in, recover your password, or contact the school.")
		return
	}
	var id int
	err = tx.QueryRowContext(r.Context(), `INSERT INTO parents(full_name,email,phone_number,phone_login,user_name,password_hashed,is_first_login,role,is_active,status) VALUES($1,$2,$3,$3,$3,$4,FALSE,'parent',TRUE,'active') RETURNING id`, req.FullName, req.Email, phone, hash).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			writeJSONError(w, 409, "An account already uses these details. Sign in, recover your password, or contact the school.")
		} else {
			log.Printf("parent registration failed: %v", err)
			writeJSONError(w, 500, "Registration unavailable")
		}
		return
	}
	_, err = tx.ExecContext(r.Context(), `INSERT INTO family_account_audit(actor_id,action,parent_id) VALUES($1,'self_registered',$2)`, strconv.Itoa(id), id)
	if err != nil {
		writeJSONError(w, 500, "Registration unavailable")
		return
	}
	if err = tx.Commit(); err != nil {
		writeJSONError(w, 500, "Registration unavailable")
		return
	}
	message := "Account created. You can sign in now with your phone number or email. The school office will securely link your children."
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(201)
	json.NewEncoder(w).Encode(map[string]string{"message": message})
}

func (h *ParentHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	token := r.URL.Query().Get("token")
	if len(token) != 64 {
		http.Error(w, "Invalid verification link. Contact the school office.", 400)
		return
	}
	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "Verification unavailable", 500)
		return
	}
	defer tx.Rollback()
	var id int
	err = tx.QueryRowContext(r.Context(), `UPDATE parent_email_verifications SET used_at=NOW() WHERE token_hash=$1 AND used_at IS NULL AND expires_at>NOW() RETURNING parent_id`, hashResetToken(token)).Scan(&id)
	if err != nil {
		http.Error(w, "This verification link is invalid or expired. Contact the school office.", 400)
		return
	}
	if _, err = tx.ExecContext(r.Context(), `UPDATE parents SET status='active',is_active=TRUE,activated_at=NOW() WHERE id=$1 AND status='pending_activation'`, id); err != nil {
		http.Error(w, "Verification unavailable", 500)
		return
	}
	if _, err = tx.ExecContext(r.Context(), `INSERT INTO family_account_audit(actor_id,action,parent_id) VALUES($1,'email_verified',$2)`, strconv.Itoa(id), id); err != nil {
		http.Error(w, "Verification unavailable", 500)
		return
	}
	if err = tx.Commit(); err != nil {
		http.Error(w, "Verification unavailable", 500)
		return
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, "/login?verified=1", http.StatusSeeOther)
}

// Staff verifies identity off-line; no child's identifiers are accepted as proof.
func (h *ParentHandler) VerifyAccount(w http.ResponseWriter, r *http.Request) {
	if !middleware.IsAdminOrAdminStaff(r) {
		writeJSONError(w, 403, "Forbidden")
		return
	}
	var q struct {
		ParentID int    `json:"parent_id"`
		Confirm  bool   `json:"identity_confirmed"`
		Note     string `json:"note"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if json.NewDecoder(r.Body).Decode(&q) != nil || q.ParentID < 1 || !q.Confirm || len(strings.TrimSpace(q.Note)) < 10 || len(q.Note) > 500 {
		writeJSONError(w, 400, "Confirm identity and enter a verification note of 10–500 characters")
		return
	}
	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSONError(w, 500, "Verification unavailable")
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(r.Context(), `UPDATE parents SET status='active',is_active=TRUE,activated_at=NOW() WHERE id=$1 AND status='pending_activation' AND is_first_login=FALSE`, q.ParentID)
	if err != nil {
		writeJSONError(w, 500, "Verification unavailable")
		return
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		writeJSONError(w, 409, "Account is already active, disabled, or still needs password setup")
		return
	}
	actor, _ := middleware.UserIDFromContext(r)
	if _, err = tx.ExecContext(r.Context(), `INSERT INTO family_account_audit(actor_id,action,parent_id,note) VALUES($1,'office_verified',$2,$3)`, actor, q.ParentID, q.Note); err != nil {
		writeJSONError(w, 500, "Verification unavailable")
		return
	}
	if tx.Commit() != nil {
		writeJSONError(w, 500, "Verification unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Parent verified. Link children only after checking their relationship."})
}

// Office-assisted recovery returns a short-lived link only to authorised staff.
// It never changes the password itself; the parent chooses their password.
func (h *ParentHandler) IssueOfficeReset(w http.ResponseWriter, r *http.Request) {
	if !middleware.IsAdminOrAdminStaff(r) {
		writeJSONError(w, 403, "Forbidden")
		return
	}
	var q struct {
		ParentID int    `json:"parent_id"`
		Confirm  bool   `json:"identity_confirmed"`
		Note     string `json:"note"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil || q.ParentID < 1 || !q.Confirm || len(strings.TrimSpace(q.Note)) < 10 || len(q.Note) > 500 {
		writeJSONError(w, 400, "Verify identity and record a note before initiating recovery")
		return
	}
	base := helpers.PublicBaseURL()
	if base == "" {
		writeJSONError(w, 503, "Account recovery is not configured")
		return
	}
	token, err := randomFamilyToken()
	if err != nil {
		writeJSONError(w, 500, "Recovery unavailable")
		return
	}
	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSONError(w, 500, "Recovery unavailable")
		return
	}
	defer tx.Rollback()
	var active bool
	if tx.QueryRowContext(r.Context(), `SELECT is_active AND status='active' FROM parents WHERE id=$1 FOR UPDATE`, q.ParentID).Scan(&active) != nil || !active {
		writeJSONError(w, 409, "Only verified active accounts can use this recovery process")
		return
	}
	id := strconv.Itoa(q.ParentID)
	if _, err = tx.ExecContext(r.Context(), `UPDATE password_reset_tokens SET invalidated_at=NOW() WHERE role='parent' AND user_id=$1 AND used_at IS NULL`, id); err != nil {
		writeJSONError(w, 500, "Recovery unavailable")
		return
	}
	if _, err = tx.ExecContext(r.Context(), `INSERT INTO password_reset_tokens(token_hash,user_id,role,requested_ip,expires_at) VALUES($1,$2,'parent',$3,$4)`, hashResetToken(token), id, middleware.ClientAddress(r), time.Now().Add(15*time.Minute)); err != nil {
		writeJSONError(w, 500, "Recovery unavailable")
		return
	}
	actor, _ := middleware.UserIDFromContext(r)
	if _, err = tx.ExecContext(r.Context(), `INSERT INTO family_account_audit(actor_id,action,parent_id,note) VALUES($1,'office_reset_issued',$2,$3)`, actor, q.ParentID, q.Note); err != nil {
		writeJSONError(w, 500, "Recovery unavailable")
		return
	}
	if tx.Commit() != nil {
		writeJSONError(w, 500, "Recovery unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Deliver privately to the verified parent. Expires in 15 minutes. Do not retain a copy.", "reset_url": base + "/reset-password?token=" + url.QueryEscape(token)})
}

func RetiredStudentAccess(w http.ResponseWriter, r *http.Request) {
	writeJSONError(w, http.StatusGone, "Student accounts are no longer used. Parents should register and contact the office to link their children.")
}

func portalRoleForRequest(r *http.Request) string {
	role, _ := middleware.RoleFromContext(r)
	if role == "staff" {
		return "staff"
	}
	return "admin"
}

// ParentSettings reuses the common account controls, never the retired student profile.
func (h *PageHandler) ParentSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := h.currentParent(r)
	if !ok {
		http.Error(w, "Parent not found", http.StatusNotFound)
		return
	}
	h.render(w, r, nil, "", map[string]interface{}{"Title": "Account", "Role": "parent", "UserName": p.FullName})
}
