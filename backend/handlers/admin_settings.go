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

// adminAccount describes the signed-in admin-type account. Admin and admin
// staff both authenticate against environment-configured credentials with an
// optional database override (see helpers.EffectiveAdminPasswordHash), so
// every settings action needs the same three pieces of information.
type adminAccount struct {
	// contextID is the user ID carried on the token: "admin" or
	// "admin_staff". It is what dashboardProfile uses to look the avatar up,
	// so avatars are keyed by it.
	contextID string
	// envID is the configured login ID (ADMIN_ID / ADMIN_STAFF_ID). The
	// password override is keyed by it because that is the key the login
	// handler checks.
	envID string
	// baselineHash is the environment-configured password hash.
	baselineHash string
}

// envPasswordHash reads a password hash from the environment, accepting the
// base64 form as a fallback (hashes contain "$" characters that some hosting
// dashboards mangle).
func envPasswordHash(plainKey, base64Key string) string {
	if hash := strings.TrimSpace(os.Getenv(plainKey)); hash != "" {
		return hash
	}
	if b64 := strings.TrimSpace(os.Getenv(base64Key)); b64 != "" {
		if decoded, err := base64.StdEncoding.DecodeString(b64); err == nil {
			return strings.TrimSpace(string(decoded))
		}
	}
	return ""
}

// currentAdminAccount resolves the signed-in admin/admin-staff account from
// the request. It returns false for every other caller, and for an admin-type
// caller whose credentials are not configured.
func currentAdminAccount(r *http.Request) (adminAccount, bool) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		return adminAccount{}, false
	}
	role, _ := middleware.RoleFromContext(r)

	switch {
	case role == "admin" && userID == "admin":
		return adminAccount{
			contextID:    "admin",
			envID:        strings.TrimSpace(os.Getenv("ADMIN_ID")),
			baselineHash: envPasswordHash("ADMIN_PASSWORD_HASH", "ADMIN_PASSWORD_HASH_B64"),
		}, true
	case role == "staff" && userID == "admin_staff":
		return adminAccount{
			contextID:    "admin_staff",
			envID:        strings.TrimSpace(os.Getenv("ADMIN_STAFF_ID")),
			baselineHash: envPasswordHash("ADMIN_STAFF_PASSWORD_HASH", "ADMIN_STAFF_PASSWORD_HASH_B64"),
		}, true
	}
	return adminAccount{}, false
}

// GetAdminProfile returns the admin's profile information
func (h *AdminSettingsHandler) GetAdminProfile(w http.ResponseWriter, r *http.Request) {
	account, ok := currentAdminAccount(r)
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "Only admin accounts can access this")
		return
	}

	role, _ := middleware.RoleFromContext(r)
	var avatar string
	_ = h.DB.QueryRow("SELECT COALESCE(avatar_path, '') FROM admin_credentials WHERE account_id = $1", account.contextID).Scan(&avatar)
	if strings.TrimSpace(avatar) == "" {
		avatar = defaultAvatar
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"role":        role,
		"id":          account.contextID,
		"avatar_path": avatar,
	})
}

// UpdateAdminAvatar handles avatar upload for the admin and admin-staff
// accounts. Those accounts have no row in students/teachers/parents, so the
// picture is stored on their admin_credentials row -- the same row
// dashboardProfile reads when it builds the sidebar profile card.
func (h *AdminSettingsHandler) UpdateAdminAvatar(w http.ResponseWriter, r *http.Request) {
	account, ok := currentAdminAccount(r)
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "Only admin accounts can access this")
		return
	}

	// Parse form
	capAvatarUploadBody(w, r)
	if err := r.ParseMultipartForm(maxAvatarUploadBytes); err != nil {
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
	filename := fmt.Sprintf("%s_%d_%s", account.contextID, time.Now().Unix(), sanitizeFilename(handler.Filename))
	uploadDir := "./frontend/static/uploads/avatars"
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to create upload directory")
		return
	}

	destPath := filepath.Join(uploadDir, filename)

	// Save file
	dst, err := os.Create(destPath)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to save file")
		return
	}
	defer dst.Close()

	if _, err := io.Copy(dst, file); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to write file")
		return
	}

	// Persist the path so the picture actually survives the request. This
	// previously only wrote a log line, which is why an uploaded admin avatar
	// never appeared in the sidebar. password_hashed is left empty when the
	// row is created here: an empty override means "no override", so the
	// environment-configured password keeps working (see
	// helpers.EffectiveAdminPasswordHash).
	avatarPath := "/static/uploads/avatars/" + filename
	if _, err := h.DB.Exec(`
		INSERT INTO admin_credentials (account_id, password_hashed, avatar_path, updated_at)
		VALUES ($1, '', $2, NOW())
		ON CONFLICT (account_id) DO UPDATE SET avatar_path = EXCLUDED.avatar_path, updated_at = NOW()
	`, account.contextID, avatarPath); err != nil {
		log.Printf("Warning: admin avatar saved to disk but not recorded: %v", err)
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

// ChangeAdminPassword lets the admin and admin-staff accounts change their
// own password. The new hash is stored as an override in admin_credentials so
// it takes effect on the next login.
func (h *AdminSettingsHandler) ChangeAdminPassword(w http.ResponseWriter, r *http.Request) {
	account, ok := currentAdminAccount(r)
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "Only admin accounts can access this")
		return
	}

	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
		// old_password is the field name used by /change-password, so a form
		// written against either endpoint works here.
		OldPassword string `json:"old_password"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	req.CurrentPassword = strings.TrimSpace(req.CurrentPassword)
	if req.CurrentPassword == "" {
		req.CurrentPassword = strings.TrimSpace(req.OldPassword)
	}
	req.NewPassword = strings.TrimSpace(req.NewPassword)
	req.ConfirmPassword = strings.TrimSpace(req.ConfirmPassword)
	// Confirmation is optional so callers that already matched the two fields
	// in the browser are not forced to send it twice.
	if req.ConfirmPassword == "" {
		req.ConfirmPassword = req.NewPassword
	}

	if req.CurrentPassword == "" || req.NewPassword == "" {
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

	if account.envID == "" || account.baselineHash == "" {
		writeJSONError(w, http.StatusInternalServerError, "This account is not configured")
		return
	}

	// Verify current password against whichever hash is authoritative right
	// now: a previously-saved override, or the environment baseline.
	effectiveHash := helpers.EffectiveAdminPasswordHash(h.DB, account.envID, account.baselineHash)
	if !helpers.CheckPasswordMatch(effectiveHash, req.CurrentPassword) {
		writeJSONError(w, http.StatusUnauthorized, "Current password is incorrect")
		return
	}

	newHash, err := helpers.HashPassword(req.NewPassword)
	if err != nil {
		writePasswordHashError(w, err, "change admin password")
		return
	}

	// Persist the override durably so this change actually takes effect on
	// the next login -- previously this only logged the request and the
	// environment-configured password kept working, which was misleading.
	if err := helpers.SetAdminPasswordOverride(h.DB, account.envID, newHash); err != nil {
		log.Printf("failed to save password override for %s: %v", account.contextID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to save new password")
		return
	}

	log.Printf("%s password changed by request at %s", account.contextID, time.Now().Format(time.RFC3339))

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
	capAvatarUploadBody(w, r)
	if err := r.ParseMultipartForm(maxAvatarUploadBytes); err != nil {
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

// ValidateAvatarFile checks if uploaded file is a valid image.
//
// It always leaves the reader rewound to the start, because every caller
// streams the same file to disk immediately afterwards. Without the rewind the
// sniffing done here (512 bytes) and image.DecodeConfig (the image header)
// would already have been consumed, and io.Copy would write a header-less,
// unopenable file.
func validateAvatarFile(file multipart.File, filename string) error {
	// Whatever happens below, hand the caller a reader positioned at byte 0.
	defer file.Seek(0, io.SeekStart)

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
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("failed to read file")
	}
	if _, _, err := image.DecodeConfig(file); err != nil {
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
	capAvatarUploadBody(w, r)
	if err := r.ParseMultipartForm(maxAvatarUploadBytes); err != nil {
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
