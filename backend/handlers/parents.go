package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"school-backend/services"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

type ParentHandler struct {
	DB *sql.DB
}

// GetParentDashboard loads the logged-in parent's dashboard data and the matching child's records.
// It receives the authenticated user ID from the request context and returns the parent, child,
// recent results, and payment history in one response.
//
// NOT ROUTED. Nothing serves this handler, and it has been verified rather than
// assumed: it is registered on no route in main.go (the /parent/* registrations
// there are register, all, avatar, {id} for GET and DELETE, {id}/children,
// link-child and unlink-child), it is called by no other code anywhere in the
// repository, and there is no dynamic dispatch that could reach it -- one router
// is built, and no handler is held in a map, a slice or a reflect.Value.
// /parent/dashboard is a PAGE route, served by PageHandler.ParentDashboard,
// which renders frontend/templates/parent/dashboard.html from
// parentDashboardView; no parent template makes an API call at all.
//
// The parent's own money figures do not come from here either. They come from
// services.OutstandingForStudent, which sums payments WHERE
// payment_status = 'success' AND approval_status = 'approved' -- the same rule
// every balance in the application uses.
//
// BEFORE THIS IS EVER WIRED UP, its payments query below needs the same fix
// PaymentHandler.GetAllPayment needed: it selects payment_succeed and does not
// select payment_status or approval_status, so its rows carry the gateway's
// answer and no way to tell a payment the school has accepted from one still
// waiting on the office, or one it refused. A client reading that list can only
// fall back to payment_succeed, which is how a settled-but-unapproved payment
// came to be displayed as paid in the first place.
//
// It is left as it is rather than fixed because it is unreachable: changing the
// query would alter no behaviour today, and an edit to a handler nothing calls
// is not a fix -- it is a second place for the rule to go stale. Wiring it up is
// the change that makes it live, and that change has to bring the two columns
// with it.
func (h *ParentHandler) GetParentDashboard(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var parent models.Parent
	if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, user_name, password_hashed, is_first_login, role, child_reg_number, created_at FROM parents WHERE id = $1", userID).Scan(
		&parent.ID,
		&parent.FullName,
		&parent.PhoneNumber,
		&parent.Email,
		&parent.UserName,
		&parent.PasswordHashed,
		&parent.IsFirstLogin,
		&parent.Role,
		&parent.ChildRegNumber,
		&parent.CreatedAt,
	); err != nil {
		writeJSONError(w, http.StatusNotFound, "Parent not found")
		return
	}

	var child models.Student
	if parent.ChildRegNumber != "" {
		if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, class, session, payment, reg_number, user_name, password_hashed, is_first_login, role, created_at FROM students WHERE reg_number = $1", parent.ChildRegNumber).Scan(
			&child.ID,
			&child.FullName,
			&child.PhoneNumber,
			&child.Email,
			&child.Class,
			&child.Session,
			&child.Payment,
			&child.RegNumber,
			&child.UserName,
			&child.PasswordHashed,
			&child.IsFirstLogin,
			&child.Role,
			&child.CreatedAt,
		); err != nil {
			// The child's records are left empty rather than failing the whole
			// dashboard, but the reason is logged: an empty child here is
			// otherwise indistinguishable from a parent who really has none.
			log.Printf("parent dashboard: could not load child %q: %v", parent.ChildRegNumber, err)
			child = models.Student{}
		}
	}

	// Both lists below must FAIL the request rather than come back short. A
	// scan error or a read that dies part way through used to `continue` (or be
	// discarded outright), so the parent was handed a truncated list with no
	// way to tell it apart from the whole of their record.
	results := make([]map[string]interface{}, 0)
	if parent.ChildRegNumber != "" {
		resultRows, err := h.DB.Query("SELECT subject, total_score, grade FROM results WHERE student_reg_number = $1 ORDER BY id DESC LIMIT 5", parent.ChildRegNumber)
		if err != nil {
			writeRowsError(w, "child's results", err)
			return
		}
		defer resultRows.Close()
		for resultRows.Next() {
			var subject, grade string
			var score float64
			if err := resultRows.Scan(&subject, &score, &grade); err != nil {
				writeRowsError(w, "child's results", err)
				return
			}
			results = append(results, map[string]interface{}{"subject": subject, "score": score, "grade": grade})
		}
		if err := resultRows.Err(); err != nil {
			writeRowsError(w, "child's results", err)
			return
		}
	}

	payments := make([]models.Payment, 0)
	if child.ID != 0 {
		paymentRows, err := h.DB.Query("SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, COALESCE(approved_by, ''), approved_at FROM payments WHERE student_id = $1 ORDER BY id DESC LIMIT 10", child.ID)
		if err != nil {
			writeRowsError(w, "child's payments", err)
			return
		}
		defer paymentRows.Close()
		for paymentRows.Next() {
			var payment models.Payment
			if err := paymentRows.Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.ApprovedBy, &payment.ApprovedAt); err != nil {
				writeRowsError(w, "child's payments", err)
				return
			}
			payments = append(payments, payment)
		}
		if err := paymentRows.Err(); err != nil {
			writeRowsError(w, "child's payments", err)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"parent":   parent,
		"child":    child,
		"results":  results,
		"payments": payments,
	})
}

func (h *ParentHandler) GetParentByID(w http.ResponseWriter, r *http.Request) {
	parentID := mux.Vars(r)["id"]
	if parentID == "" {
		parentID = r.URL.Query().Get("id")
	}
	if parentID == "" {
		writeJSONError(w, http.StatusBadRequest, "Parent ID is required")
		return
	}
	if !canAccessParent(r, parentID) {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}

	var parent models.Parent
	if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, user_name, password_hashed, is_first_login, role, child_reg_number, created_at FROM parents WHERE id = $1", parentID).Scan(
		&parent.ID,
		&parent.FullName,
		&parent.PhoneNumber,
		&parent.Email,
		&parent.UserName,
		&parent.PasswordHashed,
		&parent.IsFirstLogin,
		&parent.Role,
		&parent.ChildRegNumber,
		&parent.CreatedAt,
	); err != nil {
		writeJSONError(w, http.StatusNotFound, "Parent not found")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(parent)
}

func (h *ParentHandler) GetAllParents(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query("SELECT id, full_name, phone_number, email, user_name, password_hashed, is_first_login, role, child_reg_number, created_at FROM parents")
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Parents not found")
		return
	}
	defer rows.Close()

	parents := make([]models.Parent, 0)
	for rows.Next() {
		var parent models.Parent
		if err := rows.Scan(
			&parent.ID,
			&parent.FullName,
			&parent.PhoneNumber,
			&parent.Email,
			&parent.UserName,
			&parent.PasswordHashed,
			&parent.IsFirstLogin,
			&parent.Role,
			&parent.ChildRegNumber,
			&parent.CreatedAt,
		); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Unable to scan parents")
			return
		}
		parents = append(parents, parent)
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Error reading parents")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(parents)
}

// RegisterParent creates a new parent account. There is NO username field
// -- the login identity is the parent's email address.
func (h *ParentHandler) RegisterParent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FullName       string `json:"full_name"`
		PhoneNumber    string `json:"phone_number"`
		Email          string `json:"email"`
		ChildRegNumber string `json:"child_reg_number"`

		// SMSConsent is the office ticking the consent box on the guardian's
		// behalf. It is absent from the JSON unless ticked, and an absent field
		// decodes to false, so a client that does not know about this field --
		// including every existing one -- opts out rather than in.
		SMSConsent bool `json:"sms_consent"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.TrimSpace(req.Email)
	req.ChildRegNumber = strings.TrimSpace(req.ChildRegNumber)
	if req.FullName == "" || req.Email == "" || req.ChildRegNumber == "" {
		writeJSONError(w, http.StatusBadRequest, "Name, email, and child registration number are required")
		return
	}
	userName := req.Email

	// The child must exist before anything is written: both branches below need
	// their students.id, and a registration naming a number no student holds is
	// a typo rather than an account to create.
	var childID int
	if err := h.DB.QueryRow("SELECT id FROM students WHERE reg_number = $1", req.ChildRegNumber).Scan(&childID); err != nil {
		if err == sql.ErrNoRows {
			writeJSONError(w, http.StatusBadRequest, "Child reg number not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to check child registration number")
		return
	}

	parentService := services.NewParentService(h.DB)

	// AN EXISTING PARENT IS REUSED, NOT DUPLICATED.
	//
	// parents.email and parents.user_name are both UNIQUE, so one parent cannot
	// hold two accounts -- and this lookup used to answer "Parent email already
	// registered" with 409 and stop there, which left the office unable to
	// register a SECOND child for a parent already on file. One parent may have
	// any number of children; the relationship lives in parent_children, which is
	// a many-to-many table, so the correct answer for a parent who already exists
	// is to link the new child to that account.
	//
	// Reusing the account is also what keeps that parent's login working: nothing on
	// the existing row changes except the new parent_children link, so the children already linked to it
	// are untouched.
	var existingParentID int
	err := h.DB.QueryRow("SELECT id FROM parents WHERE email = $1 OR user_name = $1", req.Email).Scan(&existingParentID)
	if err != nil && err != sql.ErrNoRows {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check parent details")
		return
	}

	if existingParentID != 0 {
		alreadyLinked, err := parentService.VerifyParentChildRelationship(existingParentID, childID)
		if err != nil {
			log.Printf("failed to check whether parent %d is already linked to child %d: %v", existingParentID, childID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to check the existing parent's children")
			return
		}
		if !alreadyLinked {
			// Idempotent by construction, so a duplicate registration of the same
			// verified pair is a no-op rather than an error.
			callerID, _ := middleware.UserIDFromContext(r)
			if err := parentService.LinkVerifiedParentToStudent(existingParentID, childID, callerID); err != nil {
				log.Printf("failed to link child %d to existing parent %d: %v", childID, existingParentID, err)
				writeJSONError(w, http.StatusInternalServerError, "Failed to link the child to the existing parent")
				return
			}
		}
		log.Printf("parent registration for %q reused existing parent %d and linked child %q (new link: %t)",
			req.Email, existingParentID, req.ChildRegNumber, !alreadyLinked)

		// 200, not 201: no account was created, and saying otherwise would tell
		// the office there is a new parent to chase when there is not. The
		// message names the account that was reused for the same reason.
		message := fmt.Sprintf("Child %s is already linked to the parent account for %s.", req.ChildRegNumber, req.Email)
		if !alreadyLinked {
			message = fmt.Sprintf("Child %s linked to the existing parent account for %s. That account's login and password were left unchanged.",
				req.ChildRegNumber, req.Email)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(struct {
			Message  string `json:"message"`
			ParentID int    `json:"parent_id"`
			Created  bool   `json:"created"`
			Linked   bool   `json:"linked"`
		}{Message: message, ParentID: existingParentID, Created: false, Linked: !alreadyLinked})
		return
	}

	// The office no longer chooses a parent's password, and none is emailed. The account
	// is sealed with a secret nobody knows until the parent activates it from the link
	// sent to their own address. A "password" in the request is ignored.
	sealedPassword, err := helpers.GenerateTempPassword()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to secure the account")
		return
	}
	hashedPassword, err := helpers.HashPassword(sealedPassword)
	if err != nil {
		writePasswordHashError(w, err, "register parent")
		return
	}

	parent := models.Parent{
		FullName:       req.FullName,
		PhoneNumber:    req.PhoneNumber,
		Email:          req.Email,
		UserName:       userName,
		PasswordHashed: hashedPassword,
		IsFirstLogin:   true,
		Role:           "parent",
		ChildRegNumber: req.ChildRegNumber,
		CreatedAt:      time.Now(),
		SMSConsent:     req.SMSConsent,
	}

	var parentID int
	if err := h.DB.QueryRow("INSERT INTO parents (full_name, phone_number, email, user_name, password_hashed, is_first_login, role, child_reg_number, created_at, sms_consent) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id",
		parent.FullName,
		parent.PhoneNumber,
		parent.Email,
		parent.UserName,
		parent.PasswordHashed,
		parent.IsFirstLogin,
		parent.Role,
		parent.ChildRegNumber,
		parent.CreatedAt,
		parent.SMSConsent,
	).Scan(&parentID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to register parent")
		return
	}
	parent.ID = parentID

	// Automatically link the parent to the child they registered with, so
	// the parent dashboard immediately shows real linked-child data instead
	// of requiring a separate manual linking step.
	//
	// A failure here FAILS the request rather than being logged and stepped over.
	// The old code logged a warning and returned 201 "Parent registered
	// successfully", which put a green success box in front of the office for a
	// parent whose dashboard would then say no child was linked -- a failed link
	// presented as success, and the parent-facing symptom it produces is
	// indistinguishable from the school never having linked them at all. Retrying
	// the same registration now heals it: the email is on file by then, so the
	// branch above links the child to the account that exists.
	callerID, _ := middleware.UserIDFromContext(r)
	// Only the office reaches this route, and registering a parent from a student's
	// record is the office stating it has verified the relationship.
	if err := parentService.LinkVerifiedParentToStudent(parentID, childID, callerID); err != nil {
		log.Printf("parent %d was created but linking child %d (%s) failed: %v", parentID, childID, parent.ChildRegNumber, err)
		writeJSONError(w, http.StatusInternalServerError,
			"The parent account was created, but linking the child to it failed. Please submit the same registration again.")
		return
	}

	if err := sendStaffOrParentActivation(r.Context(), h.DB, helpers.RoleParent, strconv.Itoa(parentID), parent.FullName, parent.Email, callerID); err != nil {
		log.Printf("event=activation_email_failed role=parent user=%d error=%q", parentID, err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(struct {
			Message  string `json:"message"`
			ParentID int    `json:"parent_id"`
		}{Message: "Account created, but the activation email could not be sent. Please resend it.", ParentID: parentID})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Parent registered. An activation link has been emailed to them."})
}

// DeleteParent removes a parent account. This is a destructive action, so it
// is restricted to the MAIN ADMIN only -- admin staff can create parents but
// must never delete them. The route is already wrapped in RequireRole("admin"),
// but the role is re-checked here too (defence in depth) so a future route
// change cannot silently open deletion up to staff.
//
// UpdateAvatar stores a parent's profile photo, mirroring the student, teacher,
// and admin uploads (same 5 MB ceiling and same validateAvatarFile check:
// extension, sniffed MIME type, and a real image decode).
//
// Parents reach the first-login setup card just like every other role, and the
// parents table has carried an avatar_path column since migrations/013, but no
// route ever wrote to it -- so the card's "Upload Profile Picture" step had no
// endpoint to call and silently did nothing for parents alone.
func (h *ParentHandler) UpdateAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	capAvatarUploadBody(w, r)
	if err := r.ParseMultipartForm(maxAvatarUploadBytes); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid avatar upload")
		return
	}
	file, header, err := r.FormFile("avatar")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Avatar file is required")
		return
	}
	defer file.Close()
	if header.Size > maxAvatarUploadBytes {
		writeJSONError(w, http.StatusBadRequest, "Avatar must be 5 MB or smaller")
		return
	}
	if err := validateAvatarFile(file, header.Filename); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	// The timestamp gives each upload its own URL so a replaced photo is not
	// masked by the browser's cached copy of the previous one.
	ext := strings.ToLower(filepath.Ext(header.Filename))
	filename := fmt.Sprintf("parent-%s-%d%s", userID, time.Now().Unix(), ext)

	// StoreUpload decides the backing store; see upload_storage.go. It writes
	// to the SAME place AvatarHandler reads from, which is what a hand-written
	// directory literal here got wrong.
	avatarPath, err := StoreUpload(r.Context(), "parents", filename, file)
	if err != nil {
		log.Printf("parent avatar upload failed for %s: %v", userID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to save avatar")
		return
	}
	previousAvatar := currentAvatarPath(h.DB, "SELECT COALESCE(avatar_path, '') FROM parents WHERE id = $1", userID)
	if _, err := h.DB.Exec("UPDATE parents SET avatar_path = $1 WHERE id = $2", avatarPath, userID); err != nil {
		deleteUploadQuietly(r.Context(), avatarPath)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update avatar")
		return
	}
	deleteUploadQuietly(r.Context(), previousAvatar)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"avatar_path": avatarPath})
}

// NOTE: the parent's row is removed, and its parent_children links cascade
// away with it (see migrations/003). Student records, results, and payments
// are NOT touched -- those belong to the student, not the parent -- so no
// historical academic data is destroyed by removing a parent account.
func (h *ParentHandler) DeleteParent(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can delete a parent")
		return
	}

	// The ID comes from the URL (DELETE /parent/123), not a query string. The
	// previous code read r.URL.Query().Get("id"), which is always empty for
	// this route, so deleting a parent could never succeed.
	parentID := mux.Vars(r)["id"]
	if parentID == "" {
		parentID = r.URL.Query().Get("id")
	}
	if parentID == "" {
		writeJSONError(w, http.StatusBadRequest, "Parent ID is required")
		return
	}

	id, err := strconv.Atoi(parentID)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Parent ID must be a positive number")
		return
	}
	parentID = strconv.Itoa(id)

	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Unable to delete parent")
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), "DELETE FROM parents WHERE id = $1", parentID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Unable to delete parent")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		writeJSONError(w, http.StatusNotFound, "Parent not found")
		return
	}

	// Account removal and session revocation must commit together. Role scoping
	// preserves student/teacher sessions with the same numeric account ID.
	if _, err := tx.ExecContext(r.Context(), "DELETE FROM sessions WHERE user_id = $1 AND role = 'parent'", parentID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Unable to delete parent")
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Unable to delete parent")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Parent deleted successfully"})
}

// GetParentChildren retrieves all children linked to a parent
func (h *ParentHandler) GetParentChildren(w http.ResponseWriter, r *http.Request) {
	parentID := mux.Vars(r)["id"]
	if parentID == "" {
		parentID = r.URL.Query().Get("id")
	}
	if parentID == "" {
		writeJSONError(w, http.StatusBadRequest, "Parent ID is required")
		return
	}
	if !canAccessParent(r, parentID) {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}

	// The office sees every link and its status, so it can verify one. A parent sees only
	// what has been verified: an unverified link grants nothing.
	onlyVerified := ""
	if role, _ := middleware.RoleFromContext(r); role != "admin" && role != "staff" {
		onlyVerified = " AND pc.verification_status = 'verified'"
	}
	rows, err := h.DB.Query(`
		SELECT s.id, s.full_name, s.reg_number, s.email, s.class, s.session, s.avatar_path, pc.verification_status
		FROM students s
		JOIN parent_children pc ON s.id = pc.student_id
		WHERE pc.parent_id = $1 AND s.is_active = TRUE`+onlyVerified+`
		ORDER BY s.full_name
	`, parentID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch children")
		return
	}
	defer rows.Close()

	type ChildInfo struct {
		ID                 int     `json:"id"`
		FullName           string  `json:"full_name"`
		RegNumber          string  `json:"reg_number"`
		Email              string  `json:"email"`
		Class              string  `json:"class"`
		Session            string  `json:"session"`
		AvatarPath         *string `json:"avatar_path"`
		VerificationStatus string  `json:"verification_status"`
	}

	var children []ChildInfo
	for rows.Next() {
		var child ChildInfo
		if err := rows.Scan(&child.ID, &child.FullName, &child.RegNumber, &child.Email, &child.Class, &child.Session, &child.AvatarPath, &child.VerificationStatus); err != nil {
			writeRowsError(w, "linked children", err)
			return
		}
		children = append(children, child)
	}
	if err := rows.Err(); err != nil {
		writeRowsError(w, "linked children", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(children)
}

// LinkParentToChild links an existing student to an existing parent.
//
// ADMIN AND ADMIN STAFF ONLY. The route is already guarded, and this re-checks
// anyway: attaching a student to a parent account is a change to who can see
// that child's results and payments, and it must not rest on one line of route
// registration staying correct. A parent reaching this would be attaching a
// child to somebody.
//
// IT ADDS ONE ROW TO parent_children AND NOTHING ELSE. No parent account is
// created, no existing parent is duplicated, no password is touched, and the
// student's own record is not modified. It goes through the same ParentService
// that RegisterParent uses, against the same table every other part of this
// application reads a parent-child relationship from, so there is exactly one
// mechanism for this and this endpoint is not a second one.
func (h *ParentHandler) LinkParentToChild(w http.ResponseWriter, r *http.Request) {
	role, ok := middleware.RoleFromContext(r)
	if !ok || (role != "admin" && role != "staff") {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}

	var req struct {
		ParentID  int `json:"parent_id"`
		StudentID int `json:"student_id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.ParentID == 0 || req.StudentID == 0 {
		writeJSONError(w, http.StatusBadRequest, "Parent ID and Student ID are required")
		return
	}

	// Verify parent exists
	var parentCount int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM parents WHERE id = $1", req.ParentID).Scan(&parentCount); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check the parent")
		return
	}
	if parentCount == 0 {
		writeJSONError(w, http.StatusNotFound, "Parent not found")
		return
	}

	// Verify student exists, and is one the children list will actually show.
	//
	// is_active mirrors the filter GetParentChildren reads with. Without it,
	// linking a graduated or transferred student answers "linked successfully"
	// and then displays nothing, which is indistinguishable from the add having
	// failed -- the same silent-success problem the duplicate below had.
	var studentCount int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM students WHERE id = $1 AND is_active = TRUE", req.StudentID).Scan(&studentCount); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check the student")
		return
	}
	if studentCount == 0 {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}

	parentService := services.NewParentService(h.DB)

	// ALREADY LINKED IS AN ANSWER, NOT A SUCCESS.
	//
	// The insert below is idempotent (ON CONFLICT DO NOTHING), so a duplicate
	// used to fall through to "Child linked successfully" having written
	// nothing. The admin was told it worked, the child count did not move, and
	// the only clue was the absence of the thing they had just been told they
	// had done. Reporting the conflict is what makes the second click
	// distinguishable from the first.
	//
	// 409 rather than 400: the request is well formed and both IDs are real.
	// What conflicts is the state of the database, not the request.
	alreadyLinked, err := parentService.VerifyParentChildRelationship(req.ParentID, req.StudentID)
	if err != nil {
		log.Printf("failed to check whether parent %d is already linked to student %d: %v", req.ParentID, req.StudentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to check the existing link")
		return
	}
	if alreadyLinked {
		writeJSONError(w, http.StatusConflict, "This child is already linked to this parent.")
		return
	}

	callerID, _ := middleware.UserIDFromContext(r)
	if err := parentService.LinkVerifiedParentToStudent(req.ParentID, req.StudentID, callerID); err != nil {
		log.Printf("failed to link student %d to parent %d: %v", req.StudentID, req.ParentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to link parent to student")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":    "Child linked successfully",
		"parent_id":  req.ParentID,
		"student_id": req.StudentID,
	})
}

// VerifyParentLink is the office confirming a link that already exists but was never
// verified, which is every link made before this release. Until it is verified the parent
// cannot see that child. Who verified it, and when, is recorded on the link.
func (h *ParentHandler) VerifyParentLink(w http.ResponseWriter, r *http.Request) {
	role, ok := middleware.RoleFromContext(r)
	if !ok || (role != "admin" && role != "staff") {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}
	callerID, _ := middleware.UserIDFromContext(r)
	var req struct {
		ParentID  int `json:"parent_id"`
		StudentID int `json:"student_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ParentID <= 0 || req.StudentID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Parent ID and Student ID are required")
		return
	}
	result, err := h.DB.Exec(`
		UPDATE parent_children SET verification_status = 'verified', verified_at = NOW(), verified_by = $1
		WHERE parent_id = $2 AND student_id = $3 AND verification_status <> 'verified'`,
		callerID, req.ParentID, req.StudentID)
	if err != nil {
		log.Printf("verifying the link of parent %d and student %d failed: %v", req.ParentID, req.StudentID, err)
		writeJSONError(w, http.StatusInternalServerError, "The link could not be verified")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		writeJSONError(w, http.StatusNotFound, "There is no unverified link between this parent and student")
		return
	}
	log.Printf("event=parent_link_verified by=%q parent=%d student=%d", callerID, req.ParentID, req.StudentID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Relationship verified. This parent can now see the child."})
}

// UnlinkParentFromChild removes the parent-child relationship
func (h *ParentHandler) UnlinkParentFromChild(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ParentID  int `json:"parent_id"`
		StudentID int `json:"student_id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.ParentID == 0 || req.StudentID == 0 {
		writeJSONError(w, http.StatusBadRequest, "Parent ID and Student ID are required")
		return
	}

	result, err := h.DB.Exec(
		"DELETE FROM parent_children WHERE parent_id = $1 AND student_id = $2",
		req.ParentID, req.StudentID,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to unlink parent from student")
		return
	}

	affected, err := result.RowsAffected()
	if err != nil || affected == 0 {
		writeJSONError(w, http.StatusNotFound, "Relationship not found")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Child unlinked successfully",
	})
}

// parseUserID safely extracts the current user ID from the request context for access checks.
func parseUserID(r *http.Request) string {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		return ""
	}
	if userID == "" {
		return ""
	}
	_, err := strconv.Atoi(userID)
	if err != nil && userID != "admin" && userID != "admin_staff" {
		return ""
	}
	return userID
}
