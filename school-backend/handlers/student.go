package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	//"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

type StudentHandler struct {
	DB *sql.DB
}

// RegisterStudent creates a new student account and sends a welcome email with the temporary password.
// It receives the registration form data, validates it, hashes the password, saves the new student,
// and returns the generated registration number.
func (h *StudentHandler) RegisterStudent(w http.ResponseWriter, r *http.Request) {

	var req struct {
		FullName    string `json:"full_name"`
		PhoneNumber string `json:"phone_number"`
		Email       string `json:"email"`
		UserName    string `json:"user_name"`
		Password    string `json:"password"`
		Class       string `json:"class"`
		Session     string `json:"session"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.TrimSpace(req.Email)
	req.Password = strings.TrimSpace(req.Password)
	req.UserName = strings.TrimSpace(req.UserName)
	req.Class = strings.TrimSpace(req.Class)
	req.Session = strings.TrimSpace(req.Session)
	if req.FullName == "" || req.Email == "" || req.Password == "" {
		writeJSONError(w, http.StatusBadRequest, "Name, email, and password are required")
		return
	}

	var count int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM students WHERE email = ?", req.Email).Scan(&count); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check email")
		return
	}
	if count > 0 {
		writeJSONError(w, http.StatusConflict, "Email already registered")
		return
	}

	registrationNumber := helpers.GenerateRegNumber()
	hashedPassword, err := helpers.HashPassword(req.Password)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Password error")
		return
	}

	if req.UserName == "" {
		req.UserName = req.Email
	}

	student := models.Student{
		FullName:       req.FullName,
		PhoneNumber:    req.PhoneNumber,
		Email:          req.Email,
		Class:          req.Class,
		Session:        req.Session,
		RegNumber:      registrationNumber,
		UserName:       req.UserName,
		TempPassword:   req.Password,
		PasswordHashed: hashedPassword,
		IsFirstLogin:   true,
		Role:           "student",
		CreatedAt:      time.Now(),
	}

	if _, err := h.DB.Exec("INSERT INTO students (full_name, phone_number, email, class, session, reg_number, user_name, password_hashed, is_first_login, role, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", student.FullName, student.PhoneNumber, student.Email, student.Class, student.Session, student.RegNumber, student.UserName, student.PasswordHashed, student.IsFirstLogin, student.Role, student.CreatedAt); err != nil {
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

func (h *StudentHandler) GetAllStudents(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query("SELECT id, full_name, phone_number, email, class, session, payment, reg_number, user_name, password_hashed, is_first_login, role, created_at FROM students")
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}
	defer rows.Close()
	students := make([]models.Student, 0)
	for rows.Next() {
		var student models.Student
		if err := rows.Scan(&student.ID, &student.FullName, &student.PhoneNumber, &student.Email, &student.Class, &student.Session, &student.Payment, &student.RegNumber, &student.UserName, &student.PasswordHashed, &student.IsFirstLogin, &student.Role, &student.CreatedAt); err != nil {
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
	var student models.Student
	if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, class, session, payment, reg_number, user_name, password_hashed, is_first_login, role, created_at FROM students WHERE id = ?", studentID).Scan(&student.ID, &student.FullName, &student.PhoneNumber, &student.Email, &student.Class, &student.Session, &student.Payment, &student.RegNumber, &student.UserName, &student.PasswordHashed, &student.IsFirstLogin, &student.Role, &student.CreatedAt); err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(student)
}

// UpdateStudent updates a student's own profile details after confirming their identity.
// It receives the updated profile fields and saves them only for the logged-in student account.
func (h *StudentHandler) UpdateStudent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FullName    string `json:"full_name"`
		UserName    string `json:"user_name"`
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
	if strings.TrimSpace(req.FullName) == "" || strings.TrimSpace(req.UserName) == "" || strings.TrimSpace(req.PhoneNumber) == "" {
		writeJSONError(w, http.StatusBadRequest, "Name, username, and phone number are required")
		return
	}

	result, err := h.DB.Exec("UPDATE students SET full_name=?, user_name=?, phone_number=? WHERE id = ?", strings.TrimSpace(req.FullName), strings.TrimSpace(req.UserName), strings.TrimSpace(req.PhoneNumber), userID)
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
	userID := mux.Vars(r)["id"]
	if userID == "" {
		userID = r.URL.Query().Get("id")
	}
	if userID == "" {
		writeJSONError(w, http.StatusBadRequest, "Student ID is required")
		return
	}

	result, err := h.DB.Exec("DELETE FROM students WHERE id=?", userID)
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
