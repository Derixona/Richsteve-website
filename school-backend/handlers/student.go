package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"

	"strings"
	"time"

	"github.com/gorilla/mux"
)

type StudentHandler struct {
	DB *sql.DB
}

// RegisterStudent creates a new student account and sends a welcome email with the temporary password.
//
// By design there is NO username field: the login identity is the
// student's email address or generated registration number, and the
// registration number itself is generated automatically from a durable
// database sequence. The academic session is never typed in by hand -- it
// is always the school's current active session. The class must be one of
// the school's official classes (Primary 1-6, JSS 1-3, SS 1-3).
func (h *StudentHandler) RegisterStudent(w http.ResponseWriter, r *http.Request) {

	var req struct {
		FullName    string `json:"full_name"`
		PhoneNumber string `json:"phone_number"`
		Email       string `json:"email"`
		Password    string `json:"password"`
		Class       string `json:"class"`
		Gender      string `json:"gender"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.TrimSpace(req.Email)
	req.Password = strings.TrimSpace(req.Password)
	req.Class = strings.TrimSpace(req.Class)
	req.Gender = strings.ToLower(strings.TrimSpace(req.Gender))
	if req.FullName == "" || req.Email == "" || req.Password == "" || req.Class == "" {
		writeJSONError(w, http.StatusBadRequest, "Name, email, class, and password are required")
		return
	}
	if req.Gender != "" && req.Gender != "male" && req.Gender != "female" {
		writeJSONError(w, http.StatusBadRequest, "Gender must be male or female")
		return
	}

	// The class must come from the school-controlled class list -- never an
	// arbitrary, freely-typed value.
	okClass, err := helpers.IsOfficialClass(h.DB, req.Class)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to validate class")
		return
	}
	if !okClass {
		writeJSONError(w, http.StatusBadRequest, "Class must be one of the school's official classes")
		return
	}

	// The academic session is never typed in manually -- it is always the
	// school's current active session.
	_, sessionName, err := helpers.ActiveAcademicSession(h.DB)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	var count int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM students WHERE email = $1", req.Email).Scan(&count); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check email")
		return
	}
	if count > 0 {
		writeJSONError(w, http.StatusConflict, "Email already registered")
		return
	}

	hashedPassword, err := helpers.HashPassword(req.Password)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Password error")
		return
	}

	student := models.Student{
		FullName:       req.FullName,
		PhoneNumber:    req.PhoneNumber,
		Email:          req.Email,
		Class:          req.Class,
		Session:        sessionName,
		Gender:         req.Gender,
		UserName:       req.Email, // login identity is the email; no separate username is collected
		TempPassword:   req.Password,
		PasswordHashed: hashedPassword,
		IsFirstLogin:   true,
		Role:           "student",
		Status:         models.StudentStatusActive,
		CreatedAt:      time.Now(),
	}

	// Registration numbers come from a durable Postgres sequence. On the
	// astronomically unlikely chance of a collision with a pre-existing
	// (e.g. legacy/manually seeded) reg_number, retry with a fresh one
	// instead of failing the whole registration.
	const maxAttempts = 5
	var insertErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		regNumber, genErr := helpers.GenerateRegNumber(h.DB)
		if genErr != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to generate registration number")
			return
		}
		student.RegNumber = regNumber

		_, insertErr = h.DB.Exec(
			"INSERT INTO students (full_name, phone_number, email, class, session, reg_number, user_name, password_hashed, is_first_login, role, status, gender, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)",
			student.FullName, student.PhoneNumber, student.Email, student.Class, student.Session, student.RegNumber, student.UserName, student.PasswordHashed, student.IsFirstLogin, student.Role, student.Status, nullableString(student.Gender), student.CreatedAt,
		)
		if insertErr == nil {
			break
		}
		if !isUniqueViolation(insertErr) {
			break
		}
	}
	if insertErr != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to register student")
		return
	}

	welcomeBody := fmt.Sprintf("Dear %s,\n\nWelcome to Richsteve Academy!\nReg Number: %s\nTemporary Password: %s\n\nPlease login and change your password.\n\nRegards,\nRichsteve Academy", student.FullName, student.RegNumber, req.Password)
	if err := helpers.NotifyStudentAndParent(h.DB, student, "Welcome to Richsteve Academy", welcomeBody); err != nil {
		fmt.Printf("Warning: Could not send welcome notification: %v\n", err)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(struct {
		RegNumber string `json:"reg_number"`
		Message   string `json:"message"`
	}{RegNumber: student.RegNumber, Message: "Student registered successfully"})
}

// nullableString returns nil for an empty string so optional text columns
// are stored as SQL NULL instead of an empty string.
func nullableString(s string) interface{} {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

// isUniqueViolation reports whether err is a Postgres unique-constraint
// violation (SQLSTATE 23505), covering both the pgx and lib/pq driver error
// shapes used across this codebase.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "23505") || strings.Contains(strings.ToLower(err.Error()), "duplicate key")
}

func (h *StudentHandler) GetAllStudents(w http.ResponseWriter, r *http.Request) {
	// Only active students are returned by default; graduated, inactive, and
	// transferred students have their own dedicated views.
	rows, err := h.DB.Query("SELECT id, full_name, phone_number, email, class, session, payment, reg_number, user_name, password_hashed, is_first_login, role, status, COALESCE(gender, ''), created_at, COALESCE(avatar_path, '') FROM students WHERE status = 'active' ORDER BY full_name")
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}
	defer rows.Close()
	students := make([]models.Student, 0)
	for rows.Next() {
		var student models.Student
		if err := rows.Scan(&student.ID, &student.FullName, &student.PhoneNumber, &student.Email, &student.Class, &student.Session, &student.Payment, &student.RegNumber, &student.UserName, &student.PasswordHashed, &student.IsFirstLogin, &student.Role, &student.Status, &student.Gender, &student.CreatedAt, &student.AvatarPath); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Unable to scan student")
			return
		}
		students = append(students, student)
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Error reading Student")
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(students)
}

func (h *StudentHandler) GetStudentByID(w http.ResponseWriter, r *http.Request) {
	studentID := mux.Vars(r)["id"]
	if studentID == "" {
		studentID = r.URL.Query().Get("id")
	}
	if studentID == "" {
		writeJSONError(w, http.StatusBadRequest, "Student ID is required")
		return
	}
	if !canAccessStudent(h.DB, r, studentID) {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}
	var student models.Student
	if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, class, session, payment, reg_number, user_name, password_hashed, is_first_login, role, status, COALESCE(gender, ''), created_at FROM students WHERE id = $1", studentID).Scan(&student.ID, &student.FullName, &student.PhoneNumber, &student.Email, &student.Class, &student.Session, &student.Payment, &student.RegNumber, &student.UserName, &student.PasswordHashed, &student.IsFirstLogin, &student.Role, &student.Status, &student.Gender, &student.CreatedAt); err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(student)
}

// UpdateStudent updates a student's own profile details after confirming their identity.
// It receives the updated profile fields and saves them only for the logged-in student account.
// There is no username field to update -- the login identity is the email address.
func (h *StudentHandler) UpdateStudent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FullName    string `json:"full_name"`
		PhoneNumber string `json:"phone_number"`
	}

	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if strings.TrimSpace(req.FullName) == "" || strings.TrimSpace(req.PhoneNumber) == "" {
		writeJSONError(w, http.StatusBadRequest, "Name and phone number are required")
		return
	}

	result, err := h.DB.Exec("UPDATE students SET full_name=$1, phone_number=$2 WHERE id = $3", strings.TrimSpace(req.FullName), strings.TrimSpace(req.PhoneNumber), userID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to update student")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}

	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Student updated successfully"})
}

func (h *StudentHandler) DeleteStudent(w http.ResponseWriter, r *http.Request) {
	// The route is already wrapped in RequireAnyRole("admin"), but we re-check
	// the role from the verified token here too. Defence in depth: a future
	// change to the route wiring can't silently open deletion up to staff,
	// teachers, students, or parents. Deleting a student record is
	// irreversible, so it stays a main-admin-only action.
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can delete a student")
		return
	}
	userID := mux.Vars(r)["id"]
	if userID == "" {
		userID = r.URL.Query().Get("id")
	}
	if userID == "" {
		writeJSONError(w, http.StatusBadRequest, "Student ID is required")
		return
	}

	result, err := h.DB.Exec("DELETE FROM students WHERE id=$1", userID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Unable to delete student")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Student deleted successfully"})
}
