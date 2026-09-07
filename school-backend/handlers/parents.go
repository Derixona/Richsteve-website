package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"school-backend/email"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"strconv"
	"strings"
	"time"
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
	if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, user_name, password_hashed, is_first_login, role, child_reg_number, created_at FROM parents WHERE id = ?", userID).Scan(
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
		if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, class, session, payment, reg_number, user_name, password_hashed, is_first_login, role, created_at FROM students WHERE reg_number = ?", parent.ChildRegNumber).Scan(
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
			child = models.Student{}
		}
	}

	results := make([]map[string]interface{}, 0)
	if parent.ChildRegNumber != "" {
		resultRows, err := h.DB.Query("SELECT subject, score, grade FROM results WHERE student_reg_number = ? ORDER BY id DESC LIMIT 5", parent.ChildRegNumber)
		if err == nil {
			defer resultRows.Close()
			for resultRows.Next() {
				var subject, grade string
				var score float64
				if err := resultRows.Scan(&subject, &score, &grade); err != nil {
					continue
				}
				results = append(results, map[string]interface{}{"subject": subject, "score": score, "grade": grade})
			}
			_ = resultRows.Err()
		}
	}

	payments := make([]models.Payment, 0)
	if child.ID != 0 {
		paymentRows, err := h.DB.Query("SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, approved_by, approved_at FROM payments WHERE student_id = ? ORDER BY id DESC LIMIT 10", child.ID)
		if err == nil {
			defer paymentRows.Close()
			for paymentRows.Next() {
				var payment models.Payment
				if err := paymentRows.Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.ApprovedBy, &payment.ApprovedAt); err != nil {
					continue
				}
				payments = append(payments, payment)
			}
			_ = paymentRows.Err()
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
	parentID := r.URL.Query().Get("id")
	if parentID == "" {
		writeJSONError(w, http.StatusBadRequest, "Parent ID is required")
		return
	}

	var parent models.Parent
	if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, user_name, password_hashed, is_first_login, role, child_reg_number, created_at FROM parents WHERE id = ?", parentID).Scan(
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

func (h *ParentHandler) RegisterParent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FullName       string `json:"full_name"`
		PhoneNumber    string `json:"phone_number"`
		Email          string `json:"email"`
		UserName       string `json:"user_name"`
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
	req.UserName = strings.TrimSpace(req.UserName)
	req.ChildRegNumber = strings.TrimSpace(req.ChildRegNumber)
	if req.FullName == "" || req.Email == "" || req.Password == "" || req.ChildRegNumber == "" {
		writeJSONError(w, http.StatusBadRequest, "Name, email, password, and child registration number are required")
		return
	}
	if req.UserName == "" {
		req.UserName = req.Email
	}
	var count int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM students WHERE reg_number = ?", req.ChildRegNumber).Scan(&count); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check child registration number")
		return
	}
	if count == 0 {
		writeJSONError(w, http.StatusBadRequest, "Child reg number not found")
		return
	}
	var existingParentCount int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM parents WHERE email = ? OR user_name = ?", req.Email, req.UserName).Scan(&existingParentCount); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check parent details")
		return
	}
	if existingParentCount > 0 {
		writeJSONError(w, http.StatusConflict, "Parent email or username already registered")
		return
	}

	hashedPassword, err := helpers.HashPassword(req.Password)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Password error")
		return
	}

	parent := models.Parent{
		FullName:       req.FullName,
		PhoneNumber:    req.PhoneNumber,
		Email:          req.Email,
		UserName:       req.UserName,
		TempPassword:   req.Password,
		PasswordHashed: hashedPassword,
		IsFirstLogin:   true,
		Role:           "parent",
		ChildRegNumber: req.ChildRegNumber,
		CreatedAt:      time.Now(),
	}

	if _, err := h.DB.Exec("INSERT INTO parents (full_name, phone_number, email, user_name, password_hashed, is_first_login, role, child_reg_number, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		parent.FullName,
		parent.PhoneNumber,
		parent.Email,
		parent.UserName,
		parent.PasswordHashed,
		parent.IsFirstLogin,
		parent.Role,
		parent.ChildRegNumber,
		parent.CreatedAt,
	); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to register parent")
		return
	}

	if err := email.SendWelcomeEmailToParent(parent); err != nil {
		fmt.Printf("Warning: Could not send email to %s: %v\n", parent.Email, err)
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

func (h *ParentHandler) DeleteParent(w http.ResponseWriter, r *http.Request) {
	parentID := r.URL.Query().Get("id")
	if parentID == "" {
		writeJSONError(w, http.StatusBadRequest, "Parent ID is required")
		return
	}

	if _, err := h.DB.Exec("DELETE FROM parents WHERE id = ?", parentID); err != nil {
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
	parentID := r.URL.Query().Get("id")
	if parentID == "" {
		writeJSONError(w, http.StatusBadRequest, "Parent ID is required")
		return
	}

	rows, err := h.DB.Query(`
		SELECT s.id, s.full_name, s.reg_number, s.email, s.class, s.session, s.avatar_path
		FROM students s
		JOIN parent_children pc ON s.id = pc.student_id
		WHERE pc.parent_id = ? AND s.is_active = 1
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
			continue
		}
		children = append(children, child)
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
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM parents WHERE id = ?", req.ParentID).Scan(&parentCount); err != nil || parentCount == 0 {
		writeJSONError(w, http.StatusNotFound, "Parent not found")
		return
	}

	// Verify student exists
	var studentCount int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM students WHERE id = ?", req.StudentID).Scan(&studentCount); err != nil || studentCount == 0 {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}

	// Create relationship
	_, err := h.DB.Exec(
		"INSERT IGNORE INTO parent_children (parent_id, student_id) VALUES (?, ?)",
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
		"DELETE FROM parent_children WHERE parent_id = ? AND student_id = ?",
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
