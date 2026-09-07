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
	"strings"
	"time"

	"github.com/gorilla/mux"
)

type TeacherHandler struct {
	DB *sql.DB
}

func (h *TeacherHandler) RegisterTeachers(w http.ResponseWriter, r *http.Request) {
	var teacher models.Teacher
	if err := json.NewDecoder(r.Body).Decode(&teacher); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	teacher.FullName = strings.TrimSpace(teacher.FullName)
	teacher.Email = strings.TrimSpace(teacher.Email)
	teacher.EmployeeRole = strings.TrimSpace(teacher.EmployeeRole)
	if teacher.EmployeeRole == "" {
		teacher.EmployeeRole = "Subject Teacher"
	}
	if teacher.FullName == "" || teacher.Email == "" || strings.TrimSpace(teacher.UserName) == "" || strings.TrimSpace(teacher.Subject) == "" {
		writeJSONError(w, http.StatusBadRequest, "Name, email, username, and subject are required")
		return
	}
	var count int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM teachers WHERE email = ?", teacher.Email).Scan(&count); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check email")
		return
	}
	if count > 0 {
		writeJSONError(w, http.StatusConflict, "Email already registered")
		return
	}
	empNumber := helpers.GenerateEmployeeNumber()
	tempPassword, err := helpers.GenerateTempPassword()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "password error")
		return
	}
	hashedPassword, err := helpers.HashPassword(tempPassword)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Password error")
		return
	}

	teacher.EmployeeNumber = empNumber
	teacher.PasswordHashed = hashedPassword
	teacher.IsFirstLogin = true
	teacher.Role = "teacher"
	teacher.CreatedAt = time.Now()
	if _, err := h.DB.Exec("INSERT INTO teachers (full_name, phone_number, email, employee_number, subject, employee_role, user_name, password_hashed, is_first_login, role, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", teacher.FullName, teacher.PhoneNumber, teacher.Email, teacher.EmployeeNumber, teacher.Subject, teacher.EmployeeRole, teacher.UserName, teacher.PasswordHashed, teacher.IsFirstLogin, teacher.Role, teacher.CreatedAt); err != nil {
		log.Printf("failed to register teacher %q: %v", teacher.Email, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to Register Teacher")
		return
	}
	if err := email.SendOneTimePassword(teacher, tempPassword); err != nil {
		fmt.Printf("Warning: Could not send email to %s: %v\n", teacher.Email, err)
		w.Header().Set("Content-type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(struct {
			Message string `json:"message"`
		}{Message: "Account created but email could not be sent."})
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Teacher registered successfully"})
}

func (h *TeacherHandler) GetAllTeachers(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query("SELECT id, full_name, phone_number, email, employee_number, subject, employee_role, user_name, password_hashed, is_first_login, is_present, role, created_at FROM teachers")
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Teacher not found")
		return
	}
	defer rows.Close()
	teachers := make([]models.Teacher, 0)
	for rows.Next() {
		var teacher models.Teacher
		if err := rows.Scan(&teacher.ID, &teacher.FullName, &teacher.PhoneNumber, &teacher.Email, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.UserName, &teacher.PasswordHashed, &teacher.IsFirstLogin, &teacher.IsPresent, &teacher.Role, &teacher.CreatedAt); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Unable to scan Teachers")
			return
		}
		teachers = append(teachers, teacher)
	}
	if err = rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed reading Teacher")
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(teachers)
}

func (h *TeacherHandler) GetTeacherByID(w http.ResponseWriter, r *http.Request) {
	teacherID := mux.Vars(r)["id"]
	if teacherID == "" {
		teacherID = r.URL.Query().Get("id")
	}
	if teacherID == "" {
		writeJSONError(w, http.StatusBadRequest, "Teacher ID is required")
		return
	}
	var teacher models.Teacher
	var lastPresentAt sql.NullTime
	if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, employee_number, subject, employee_role, user_name, password_hashed, is_first_login, is_present, last_present_at, avatar_path, role, created_at FROM teachers WHERE id = ?", teacherID).Scan(&teacher.ID, &teacher.FullName, &teacher.PhoneNumber, &teacher.Email, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.UserName, &teacher.PasswordHashed, &teacher.IsFirstLogin, &teacher.IsPresent, &lastPresentAt, &teacher.AvatarPath, &teacher.Role, &teacher.CreatedAt); err != nil {
		writeJSONError(w, http.StatusNotFound, "Teacher not found")
		return
	}
	if lastPresentAt.Valid {
		teacher.LastPresentAt = lastPresentAt.Time
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(teacher)
}

func (h *TeacherHandler) MarkAttendance(w http.ResponseWriter, r *http.Request) {
	teacherID := mux.Vars(r)["id"]
	if teacherID == "" {
		teacherID = r.URL.Query().Get("id")
	}
	if teacherID == "" {
		writeJSONError(w, http.StatusBadRequest, "Teacher ID is required")
		return
	}
	var req struct {
		IsPresent bool `json:"is_present"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	var exists bool
	if err := h.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM teachers WHERE id = ? AND role = 'teacher')", teacherID).Scan(&exists); err != nil || !exists {
		writeJSONError(w, http.StatusNotFound, "Teacher not found")
		return
	}
	today := time.Now().UTC().Format("2006-01-02")
	if req.IsPresent {
		_, err := h.DB.Exec("UPDATE teachers SET is_present = ?, last_present_at = ? WHERE id = ?", true, time.Now().UTC(), teacherID)
		if err == nil {
			_, err := h.DB.Exec("INSERT INTO teacher_attendance (teacher_id, attendance_date) VALUES (?, ?) ON DUPLICATE KEY UPDATE attendance_date = VALUES(attendance_date)", teacherID, today)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "Failed to mark attendance")
			}
		}
	} else {
		_, err := h.DB.Exec("UPDATE teachers SET is_present = ? WHERE id = ?", false, teacherID)
		if err == nil {
			_, err := h.DB.Exec("DELETE FROM teacher_attendance WHERE teacher_id = ? AND attendance_date = ?", teacherID, today)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "Failed to Delete Attendance")
			}
		}
		if err != nil {
			log.Printf("failed to update attendance for teacher %s: %v", teacherID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update attendance")
			return
		}
	}

	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Teacher attendance marked successfully"})
}

func (h *TeacherHandler) DeleteTeacherByID(w http.ResponseWriter, r *http.Request) {
	teacherID := mux.Vars(r)["id"]
	if teacherID == "" {
		teacherID = r.URL.Query().Get("id")
	}
	if teacherID == "" {
		writeJSONError(w, http.StatusBadRequest, "Teacher ID is required")
		return
	}
	result, err := h.DB.Exec("DELETE FROM teachers WHERE id=?", teacherID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Teacher not found")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		writeJSONError(w, http.StatusNotFound, "Teacher not found")
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Teacher deleted successfully"})
}

func (h *TeacherHandler) UpdateAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if err := r.ParseMultipartForm(5 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid avatar upload")
		return
	}
	file, header, err := r.FormFile("avatar")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Avatar file is required")
		return
	}
	defer file.Close()
	if header.Size > 5<<20 {
		writeJSONError(w, http.StatusBadRequest, "Avatar must be 5 MB or smaller")
		return
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" {
		writeJSONError(w, http.StatusBadRequest, "Avatar must be JPG, PNG, or WEBP")
		return
	}
	if err := os.MkdirAll("frontend/static/uploads/teachers", 0755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to prepare avatar storage")
		return
	}
	filename := "teacher-" + userID + ext
	path := filepath.Join("frontend/static/uploads/teachers", filename)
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
	avatarPath := "/static/uploads/teachers/" + filename
	if _, err := h.DB.Exec("UPDATE teachers SET avatar_path = ? WHERE id = ? AND role = 'teacher'", avatarPath, userID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to update avatar")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"avatar_path": avatarPath})
}
