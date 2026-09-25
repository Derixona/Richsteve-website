package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"school-backend/email"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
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
		Password       string `json:"password"`
		ChildRegNumber string `json:"child_reg_number"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.TrimSpace(req.Email)
	req.Password = strings.TrimSpace(req.Password)
	req.ChildRegNumber = strings.TrimSpace(req.ChildRegNumber)
	if req.FullName == "" || req.Email == "" || req.Password == "" || req.ChildRegNumber == "" {
		writeJSONError(w, http.StatusBadRequest, "Name, email, password, and child registration number are required")
		return
	}
	userName := req.Email
	var count int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM students WHERE reg_number = $1", req.ChildRegNumber).Scan(&count); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check child registration number")
		return
	}
	if count == 0 {
		writeJSONError(w, http.StatusBadRequest, "Child reg number not found")
		return
	}
	var existingParentCount int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM parents WHERE email = $1 OR user_name = $1", req.Email).Scan(&existingParentCount); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check parent details")
		return
	}
	if existingParentCount > 0 {
		writeJSONError(w, http.StatusConflict, "Parent email already registered")
		return
	}

	hashedPassword, err := helpers.HashPassword(req.Password)
	if err != nil {
		writePasswordHashError(w, err, "register parent")
		return
	}

	parent := models.Parent{
		FullName:       req.FullName,
		PhoneNumber:    req.PhoneNumber,
		Email:          req.Email,
		UserName:       userName,
		TempPassword:   req.Password,
		PasswordHashed: hashedPassword,
		IsFirstLogin:   true,
		Role:           "parent",
		ChildRegNumber: req.ChildRegNumber,
		CreatedAt:      time.Now(),
	}

	var parentID int
	if err := h.DB.QueryRow("INSERT INTO parents (full_name, phone_number, email, user_name, password_hashed, is_first_login, role, child_reg_number, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id",
		parent.FullName,
		parent.PhoneNumber,
		parent.Email,
		parent.UserName,
		parent.PasswordHashed,
		parent.IsFirstLogin,
		parent.Role,
		parent.ChildRegNumber,
		parent.CreatedAt,
	).Scan(&parentID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to register parent")
		return
	}
	parent.ID = parentID

	// Automatically link the parent to the child they registered with, so
	// the parent dashboard immediately shows real linked-child data instead
	// of requiring a separate manual linking step.
	if _, err := h.DB.Exec(
		"INSERT INTO parent_children (parent_id, student_id) SELECT $1, id FROM students WHERE reg_number = $2 ON CONFLICT (parent_id, student_id) DO NOTHING",
		parentID, parent.ChildRegNumber,
	); err != nil {
		log.Printf("Warning: failed to auto-link parent %d to child %q: %v", parentID, parent.ChildRegNumber, err)
	}

	if err := email.SendWelcomeEmailToParent(parent); err != nil {
		log.Printf("Warning: Could not send email to %s: %v", parent.Email, err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(struct {
			Message string `json:"message"`
		}{Message: "Account created but email could not be sent."})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Parent registered successfully"})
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
	if err := os.MkdirAll("frontend/static/uploads/parents", 0755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to prepare avatar storage")
		return
	}
	// The timestamp gives each upload its own URL so a replaced photo is not
	// masked by the browser's cached copy of the previous one.
	ext := strings.ToLower(filepath.Ext(header.Filename))
	filename := fmt.Sprintf("parent-%s-%d%s", userID, time.Now().Unix(), ext)
	path := filepath.Join("frontend/static/uploads/parents", filename)
	destination, err := os.Create(path)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to save avatar")
		return
	}
	defer destination.Close()
	if _, err := io.Copy(destination, file); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to save avatar")
		return
	}
	avatarPath := "/static/uploads/parents/" + filename
	if _, err := h.DB.Exec("UPDATE parents SET avatar_path = $1 WHERE id = $2", avatarPath, userID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to update avatar")
		return
	}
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

	result, err := h.DB.Exec("DELETE FROM parents WHERE id = $1", parentID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Unable to delete parent")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		writeJSONError(w, http.StatusNotFound, "Parent not found")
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

	rows, err := h.DB.Query(`
		SELECT s.id, s.full_name, s.reg_number, s.email, s.class, s.session, s.avatar_path
		FROM students s
		JOIN parent_children pc ON s.id = pc.student_id
		WHERE pc.parent_id = $1 AND s.is_active = TRUE
		ORDER BY s.full_name
	`, parentID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch children")
		return
	}
	defer rows.Close()

	type ChildInfo struct {
		ID         int     `json:"id"`
		FullName   string  `json:"full_name"`
		RegNumber  string  `json:"reg_number"`
		Email      string  `json:"email"`
		Class      string  `json:"class"`
		Session    string  `json:"session"`
		AvatarPath *string `json:"avatar_path"`
	}

	var children []ChildInfo
	for rows.Next() {
		var child ChildInfo
		if err := rows.Scan(&child.ID, &child.FullName, &child.RegNumber, &child.Email, &child.Class, &child.Session, &child.AvatarPath); err != nil {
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

// LinkParentToChild links a parent to a student
func (h *ParentHandler) LinkParentToChild(w http.ResponseWriter, r *http.Request) {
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
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM parents WHERE id = $1", req.ParentID).Scan(&parentCount); err != nil || parentCount == 0 {
		writeJSONError(w, http.StatusNotFound, "Parent not found")
		return
	}

	// Verify student exists
	var studentCount int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM students WHERE id = $1", req.StudentID).Scan(&studentCount); err != nil || studentCount == 0 {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}

	// Create relationship
	_, err := h.DB.Exec(
		"INSERT INTO parent_children (parent_id, student_id) VALUES ($1, $2) ON CONFLICT (parent_id, student_id) DO NOTHING",
		req.ParentID, req.StudentID,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to link parent to student")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Child linked successfully",
	})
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
