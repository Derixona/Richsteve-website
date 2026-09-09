package handlers

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"strings"
	"time"
)

type AdminSettingsHandler struct {
	DB *sql.DB
}

// NewAdminSettingsHandler creates a new admin settings handler
func NewAdminSettingsHandler(db *sql.DB) *AdminSettingsHandler {
	return &AdminSettingsHandler{DB: db}
}

// GetAdminProfile returns the admin's profile information
func (h *AdminSettingsHandler) GetAdminProfile(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID != "admin" {
		writeJSONError(w, http.StatusUnauthorized, "Only admin can access this")
		return
	}

	// For admin, we don't store full profile in DB, but we can return basic info
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"role": "admin",
		"id":   userID,
	})
}

// UpdateAdminAvatar handles avatar upload for admin
func (h *AdminSettingsHandler) UpdateAdminAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID != "admin" {
		writeJSONError(w, http.StatusUnauthorized, "Only admin can access this")
		return
	}

	// Parse form
	if err := r.ParseMultipartForm(5 * 1024 * 1024); err != nil { // 5MB max
		writeJSONError(w, http.StatusBadRequest, "File too large or invalid form")
		return
	}

	file, handler, err := r.FormFile("avatar")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "No file provided")
		return
	}
	defer file.Close()

	// Validate file
	if err := validateAvatarFile(file, handler.Filename); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Generate safe filename
	filename := fmt.Sprintf("admin_%d_%s", time.Now().Unix(), sanitizeFilename(handler.Filename))
	uploadDir := "./frontend/static/uploads/avatars"
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to create upload directory")
		return
	}

	filepath := filepath.Join(uploadDir, filename)

	// Save file
	dst, err := os.Create(filepath)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to save file")
		return
	}
	defer dst.Close()

	if _, err := io.Copy(dst, file); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to write file")
		return
	}

	// Store path in environment or log (admin profile stored in env, not DB)
	log.Printf("Admin avatar updated: %s", filepath)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":     "Avatar updated successfully",
		"avatar_path": "/static/uploads/avatars/" + filename,
	})
}

// ChangeAdminPassword allows admin to change their password
func (h *AdminSettingsHandler) ChangeAdminPassword(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID != "admin" {
		writeJSONError(w, http.StatusUnauthorized, "Only admin can access this")
		return
	}

	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	req.CurrentPassword = strings.TrimSpace(req.CurrentPassword)
	req.NewPassword = strings.TrimSpace(req.NewPassword)
	req.ConfirmPassword = strings.TrimSpace(req.ConfirmPassword)

	if req.CurrentPassword == "" || req.NewPassword == "" || req.ConfirmPassword == "" {
		writeJSONError(w, http.StatusBadRequest, "All fields are required")
		return
	}

	if req.NewPassword != req.ConfirmPassword {
		writeJSONError(w, http.StatusBadRequest, "New passwords do not match")
		return
	}

	if len(req.NewPassword) < 6 {
		writeJSONError(w, http.StatusBadRequest, "Password must be at least 6 characters")
		return
	}

	// Resolve the admin account's baseline hash from the environment. The
	// account is identified by ADMIN_ID (not the context user ID, which is
	// always the literal string "admin" for session-tracking purposes) so
	// this matches the key used by the login handler's override lookup.
	adminID := strings.TrimSpace(os.Getenv("ADMIN_ID"))
	baselineHash := strings.TrimSpace(os.Getenv("ADMIN_PASSWORD_HASH"))
	if baselineHash == "" {
		if b64 := strings.TrimSpace(os.Getenv("ADMIN_PASSWORD_HASH_B64")); b64 != "" {
			if decoded, err := base64.StdEncoding.DecodeString(b64); err == nil {
				baselineHash = strings.TrimSpace(string(decoded))
			}
		}
	}
	if adminID == "" || baselineHash == "" {
		writeJSONError(w, http.StatusInternalServerError, "Admin account is not configured")
		return
	}

	// Verify current password against whichever hash is authoritative right
	// now: a previously-saved override, or the environment baseline.
	effectiveHash := helpers.EffectiveAdminPasswordHash(h.DB, adminID, baselineHash)
	if !helpers.CheckPasswordMatch(effectiveHash, req.CurrentPassword) {
		writeJSONError(w, http.StatusUnauthorized, "Current password is incorrect")
		return
	}

	newHash, err := helpers.HashPassword(req.NewPassword)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to hash new password")
		return
	}

	// Persist the override durably so this change actually takes effect on
	// the next login -- previously this only logged the request and the
	// environment-configured password kept working, which was misleading.
	if err := helpers.SetAdminPasswordOverride(h.DB, adminID, newHash); err != nil {
		log.Printf("failed to save admin password override: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to save new password")
		return
	}

	log.Printf("Admin password changed by request at %s", time.Now().Format(time.RFC3339))

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Password changed successfully. Please log in with your new password.",
	})
}

// UpdateStudentAvatar handles avatar upload for students
func (h *AdminSettingsHandler) UpdateStudentAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	// Verify the user is a student
	var studentID int
	if err := h.DB.QueryRow("SELECT id FROM students WHERE id = $1", userID).Scan(&studentID); err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}

	// Parse form
	if err := r.ParseMultipartForm(5 * 1024 * 1024); err != nil { // 5MB max
		writeJSONError(w, http.StatusBadRequest, "File too large or invalid form")
		return
	}

	file, handler, err := r.FormFile("avatar")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "No file provided")
		return
	}
	defer file.Close()

	// Validate file
	if err := validateAvatarFile(file, handler.Filename); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Generate safe filename
	filename := fmt.Sprintf("student_%d_%d_%s", studentID, time.Now().Unix(), sanitizeFilename(handler.Filename))
	uploadDir := "./frontend/static/uploads/avatars"
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to create upload directory")
		return
	}

	filepath := filepath.Join(uploadDir, filename)

	// Save file
	dst, err := os.Create(filepath)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to save file")
		return
	}
	defer dst.Close()

	if _, err := io.Copy(dst, file); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to write file")
		return
	}

	// Update database with avatar path
	avatarPath := "/static/uploads/avatars/" + filename
	if _, err := h.DB.Exec("UPDATE students SET avatar_path = $1 WHERE id = $2", avatarPath, studentID); err != nil {
		log.Printf("Warning: Avatar saved but failed to update database: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update profile")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":     "Avatar updated successfully",
		"avatar_path": avatarPath,
	})
}

// ValidateAvatarFile checks if uploaded file is a valid image
func validateAvatarFile(file multipart.File, filename string) error {
	// Check file extension
	ext := strings.ToLower(filepath.Ext(filename))
	validExts := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true}
	if !validExts[ext] {
		return fmt.Errorf("invalid file type; only JPG, PNG, and GIF are allowed")
	}

	// Read file content to verify it's actually an image
	fileContent := make([]byte, 512)
	if n, err := file.Read(fileContent); err != nil && err != io.EOF {
		return fmt.Errorf("failed to read file")
	} else {
		fileContent = fileContent[:n]
	}

	// Verify MIME type
	mimeType := http.DetectContentType(fileContent)
	validMimes := map[string]bool{
		"image/jpeg": true,
		"image/png":  true,
		"image/gif":  true,
	}
	if !validMimes[mimeType] {
		return fmt.Errorf("file content is not a valid image")
	}

	// Verify it's actually decodable as an image
	file.Seek(0, 0) // Reset file pointer
	_, _, err := image.DecodeConfig(file)
	if err != nil {
		return fmt.Errorf("file is not a valid image")
	}

	return nil
}

// SanitizeFilename removes potentially dangerous characters from filename
func sanitizeFilename(filename string) string {
	filename = filepath.Base(filename) // Remove any path components
	// Replace dangerous characters
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
	)
	return replacer.Replace(filename)
}

// GetTeacherProfile returns the teacher's profile information
func (h *AdminSettingsHandler) GetTeacherProfile(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var teacher models.Teacher
	if err := h.DB.QueryRow(
		"SELECT id, full_name, email, phone_number, subject, employee_role, avatar_path FROM teachers WHERE id = $1",
		userID,
	).Scan(&teacher.ID, &teacher.FullName, &teacher.Email, &teacher.PhoneNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.AvatarPath); err != nil {
		writeJSONError(w, http.StatusNotFound, "Teacher not found")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(teacher)
}

// UpdateTeacherAvatar handles avatar upload for teachers
func (h *AdminSettingsHandler) UpdateTeacherAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	// Verify the user is a teacher
	var teacherID int
	if err := h.DB.QueryRow("SELECT id FROM teachers WHERE id = $1", userID).Scan(&teacherID); err != nil {
		writeJSONError(w, http.StatusNotFound, "Teacher not found")
		return
	}

	// Parse form
	if err := r.ParseMultipartForm(5 * 1024 * 1024); err != nil { // 5MB max
		writeJSONError(w, http.StatusBadRequest, "File too large or invalid form")
		return
	}

	file, handler, err := r.FormFile("avatar")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "No file provided")
		return
	}
	defer file.Close()

	// Validate file
	if err := validateAvatarFile(file, handler.Filename); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Generate safe filename
	filename := fmt.Sprintf("teacher_%d_%d_%s", teacherID, time.Now().Unix(), sanitizeFilename(handler.Filename))
	uploadDir := "./frontend/static/uploads/avatars"
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to create upload directory")
		return
	}

	filepath := filepath.Join(uploadDir, filename)

	// Save file
	dst, err := os.Create(filepath)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to save file")
		return
	}
	defer dst.Close()

	if _, err := io.Copy(dst, file); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to write file")
		return
	}

	// Update database with avatar path
	avatarPath := "/static/uploads/avatars/" + filename
	if _, err := h.DB.Exec("UPDATE teachers SET avatar_path = $1 WHERE id = $2", avatarPath, teacherID); err != nil {
		log.Printf("Warning: Avatar saved but failed to update database: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update profile")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":     "Avatar updated successfully",
		"avatar_path": avatarPath,
	})
}
