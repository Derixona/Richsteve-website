package handlers

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"strconv"
	"strings"
	//"unicode"
)

type AuthHandler struct {
	DB *sql.DB
}

type LoginRequest struct {
	Role     string `json:"role"`
	ID       string `json:"id"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// Login authenticates a student, teacher, parent, or admin account and returns a session token.
// It receives the login request body, checks the matching user record, validates the password,
// creates a token, and sets it as an HTTP-only cookie for later requests.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var creds LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&creds); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	creds.Role = strings.ToLower(strings.TrimSpace(creds.Role))
	creds.ID = strings.TrimSpace(creds.ID)
	creds.Email = strings.TrimSpace(creds.Email)
	creds.Password = strings.TrimSpace(creds.Password)
	identifier := creds.Email
	if identifier == "" {
		identifier = creds.ID
	}
	if creds.Password == "" || identifier == "" {
		writeJSONError(w, http.StatusBadRequest, "Email or ID and password are required")
		return
	}

	if creds.Role == "" {
		creds.Role = "student"
	}

	var userID string
	var authenticatedRole string
	var userName string
	var err error

	switch creds.Role {
	case "student":
		var student models.Student
		// status is fetched alongside the credentials so a self-registered
		// account that the school office has not yet approved can be stopped
		// here. See the pending check below.
		var studentStatus string
		// LOWER() on BOTH sides makes the lookup case-insensitive: a student
		// who types their email or registration number with different
		// capitalisation than it was stored with still logs in, instead of
		// getting a misleading "invalid credentials" error. identifier was
		// already trimmed above.
		if err = h.DB.QueryRow("SELECT id, full_name, password_hashed, role, status FROM students WHERE LOWER(email) = LOWER($1) OR LOWER(reg_number) = LOWER($1)", identifier).Scan(&student.ID, &student.FullName, &student.PasswordHashed, &student.Role, &studentStatus); err != nil || !helpers.CheckPasswordMatch(student.PasswordHashed, creds.Password) {
			writeJSONError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}
		if strings.ToLower(strings.TrimSpace(student.Role)) != "student" && strings.ToLower(strings.TrimSpace(student.Role)) != "admin" {
			writeJSONError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}
		// THE APPROVAL GATE. A student who self-registered through the public
		// form holds status='pending' until the school office admits them, and
		// must not receive a token before then -- without this check the whole
		// registration approval step would be decorative.
		//
		// The check sits AFTER password verification on purpose: rejecting on
		// status first would tell an attacker which email addresses exist
		// without them proving they know the password.
		if strings.EqualFold(strings.TrimSpace(studentStatus), models.StudentStatusPending) {
			writeJSONError(w, http.StatusForbidden, "Your registration is still awaiting approval by the school office. You will be able to log in once it has been approved.")
			return
		}
		userID = strconv.Itoa(student.ID)
		authenticatedRole = strings.ToLower(strings.TrimSpace(student.Role))
		userName = student.FullName
	case "teacher":
		var teacher models.Teacher
		// This is the query that used to fail with
		//   teacher login lookup failed for "EMP-2026-000001": sql: no rows in result set
		// even though the teacher existed. The cause was an exact, case-sensitive
		// comparison: the stored email or employee number only differed from
		// what the teacher typed by letter case (or the teacher's identity was
		// stored in user_name rather than employee_number). Matching on LOWER()
		// for email, employee_number, AND user_name makes the lookup tolerant
		// of all of that, so the correct teacher record is found.
		if err = h.DB.QueryRow("SELECT id, full_name, password_hashed, role FROM teachers WHERE LOWER(email) = LOWER($1) OR LOWER(employee_number) = LOWER($1) OR LOWER(user_name) = LOWER($1)", identifier).Scan(&teacher.ID, &teacher.FullName, &teacher.PasswordHashed, &teacher.Role); err != nil {
			log.Printf("teacher login lookup found no account matching %q: %v", identifier, err)
			writeJSONError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}
		if !helpers.CheckPasswordMatch(teacher.PasswordHashed, creds.Password) {
			log.Printf("teacher login password mismatch for %q", identifier)
			writeJSONError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}
		if strings.ToLower(strings.TrimSpace(teacher.Role)) != "teacher" {
			writeJSONError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}
		userID = strconv.Itoa(teacher.ID)
		userName = teacher.FullName

		// Admin staff are stored in the teachers table like any other
		// employee; employee_role is what separates them. They get the
		// "staff" role so the token sends them to /admin-staff/dashboard,
		// while every other employee_role stays a plain "teacher".
		var employeeRole string
		h.DB.QueryRow(
			"SELECT COALESCE(employee_role, '') FROM teachers WHERE id = $1",
			teacher.ID,
		).Scan(&employeeRole)

		employeeRole = strings.ToLower(strings.TrimSpace(employeeRole))

		if employeeRole == "admin staff" {
			authenticatedRole = "staff"
		} else {
			authenticatedRole = "teacher"
		}
	case "parent":
		var parent models.Parent
		// Case-insensitive match on email and user_name (see the student and
		// teacher cases above for why this matters).
		if err = h.DB.QueryRow("SELECT id, full_name, password_hashed, role FROM parents WHERE LOWER(email) = LOWER($1) OR LOWER(user_name) = LOWER($1)", identifier).Scan(&parent.ID, &parent.FullName, &parent.PasswordHashed, &parent.Role); err != nil || !helpers.CheckPasswordMatch(parent.PasswordHashed, creds.Password) {
			writeJSONError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}
		if strings.ToLower(strings.TrimSpace(parent.Role)) != "parent" {
			writeJSONError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}
		userID = strconv.Itoa(parent.ID)
		authenticatedRole = "parent"
		userName = parent.FullName

	case "admin":
		adminID := strings.TrimSpace(os.Getenv("ADMIN_ID"))
		adminPasswordHash := strings.TrimSpace(os.Getenv("ADMIN_PASSWORD_HASH"))
		if adminPasswordHash == "" {
			adminPasswordHash = strings.TrimSpace(os.Getenv("ADMIN_PASSWORD_HASH_B64"))
			if adminPasswordHash != "" {
				if decoded, err := base64.StdEncoding.DecodeString(adminPasswordHash); err == nil {
					adminPasswordHash = strings.TrimSpace(string(decoded))
				}
			}
		}
		if adminID == "" || adminPasswordHash == "" {
			writeJSONError(w, http.StatusUnauthorized, "Admin account is not configured")
			return
		}
		idMatches := creds.ID == adminID || creds.Email == adminID
		effectiveHash := helpers.EffectiveAdminPasswordHash(h.DB, adminID, adminPasswordHash)
		passwordMatches := helpers.CheckPasswordMatch(effectiveHash, creds.Password)

		if !idMatches || !passwordMatches {
			writeJSONError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}

		userID = "admin"
		authenticatedRole = "admin"
		userName = "Administrator"
	// The environment-configured admin-staff account. This is a SEPARATE
	// identity from the admin staff stored as rows in the teachers table
	// (handled by the "teacher" case above via employee_role): it is the
	// account behind ADMIN_STAFF_ID, it is what the "Admin Staff" button on
	// the login page posts, and handlers/admin_settings.go, handlers/pages.go
	// and handlers/parents.go all key off userID == "admin_staff". Both paths
	// end at role "staff", so both land on /admin-staff/dashboard.
	case "admin_staff":
		adminStaffID := strings.TrimSpace(os.Getenv("ADMIN_STAFF_ID"))
		adminStaffHash := strings.TrimSpace(os.Getenv("ADMIN_STAFF_PASSWORD_HASH"))
		if adminStaffHash == "" {
			adminStaffHash = strings.TrimSpace(os.Getenv("ADMIN_STAFF_PASSWORD_HASH_B64"))
			if adminStaffHash != "" {
				if decoded, err := base64.StdEncoding.DecodeString(adminStaffHash); err == nil {
					adminStaffHash = strings.TrimSpace(string(decoded))
				}
			}
		}
		if adminStaffID == "" || adminStaffHash == "" {
			writeJSONError(w, http.StatusUnauthorized, "Admin staff account is not configured")
			return
		}
		idMatches := creds.ID == adminStaffID || creds.Email == adminStaffID
		effectiveStaffHash := helpers.EffectiveAdminPasswordHash(h.DB, adminStaffID, adminStaffHash)
		passwordMatches := helpers.CheckPasswordMatch(effectiveStaffHash, creds.Password)
		if !idMatches || !passwordMatches {
			writeJSONError(w, http.StatusUnauthorized, "Invalid credentials")
			return
		}
		userID = "admin_staff"
		authenticatedRole = "staff"
		userName = "Admin Staff"
	default:
		writeJSONError(w, http.StatusBadRequest, "Unsupported role")
		return
	}

	token, err := helpers.GenerateToken(userID, authenticatedRole)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to generate token")
		return
	}
	// The auth cookie carries the JWT, so it must travel only over HTTPS in
	// production (APP_DEBUG unset). During local development (APP_DEBUG=true)
	// the app runs on plain HTTP, so the Secure flag is disabled there --
	// otherwise the browser would refuse to store the cookie entirely.
	secureCookie := !debugEnabled()
	http.SetCookie(w, &http.Cookie{
		Name:     "auth_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(struct {
		Token    string `json:"token"`
		Role     string `json:"role"`
		UserName string `json:"user_name"`
	}{token, authenticatedRole, userName})
}

// Logout removes the user's token from the active token store and clears the auth cookie.
// It receives the request and deletes the current bearer token or cookie value if it is present.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {

	header := strings.TrimSpace(r.Header.Get("Authorization"))
	var token string
	if strings.HasPrefix(header, "Bearer ") {
		token = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	} else if authCookie, err := r.Cookie("auth_token"); err == nil {
		token = strings.TrimSpace(authCookie.Value)
	}
	if token == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	helpers.DeleteToken(token)
	http.SetCookie(w, &http.Cookie{Name: "auth_token", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: !debugEnabled(), SameSite: http.SameSiteLaxMode})

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Logged out successfully"})

}

// ChangePassword lets a logged-in user update their password after validating the old one.
// It receives the current user ID from the request context and the old/new password values,
// verifies the current hash, stores the new bcrypt hash, and marks the first-login flag as false.
//
// Every failure replies with JSON ({"error": ...}), because that is what the
// settings pages parse. This handler previously used http.Error, which writes
// plain text: the browser's response.json() then threw, the real reason was
// discarded, and every failure -- wrong current password, expired session,
// missing row -- surfaced as the same generic "Password update failed".
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {

	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}

	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "Your session has expired. Please log in again.")
		return
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if strings.TrimSpace(req.OldPassword) == "" || strings.TrimSpace(req.NewPassword) == "" {
		writeJSONError(w, http.StatusBadRequest, "Old and new passwords are required")
		return
	}
	if len(strings.TrimSpace(req.NewPassword)) < 6 {
		writeJSONError(w, http.StatusBadRequest, "New password must be at least 6 characters")
		return
	}

	var passwordHash, role string
	// Use the role from the verified token to pick the correct table, rather
	// than probing students -> teachers -> parents by ID. The three tables
	// each have their own auto-incrementing IDs, so the same numeric ID can
	// exist in more than one of them (student #5 AND parent #5). Probing by ID
	// could load and update the WRONG person's row -- an account-takeover bug.
	tokenRole, _ := middleware.RoleFromContext(r)
	tokenRole = strings.ToLower(strings.TrimSpace(tokenRole))
	var lookupTable string
	switch tokenRole {
	case "student":
		lookupTable = "students"
	case "teacher":
		lookupTable = "teachers"
	case "parent":
		lookupTable = "parents"
	case "admin", "staff":
		// The admin and admin-staff accounts are environment-configured, not
		// rows in these tables. They change their password through
		// AdminSettingsHandler.ChangeAdminPassword instead.
		writeJSONError(w, http.StatusBadRequest, "Please use the Settings page to change the administrator password")
		return
	default:
		writeJSONError(w, http.StatusForbidden, "Unsupported account type for this action")
		return
	}
	if err := h.DB.QueryRow("SELECT password_hashed, role FROM "+lookupTable+" WHERE id = $1", userID).Scan(&passwordHash, &role); err != nil {
		if err == sql.ErrNoRows {
			writeJSONError(w, http.StatusUnauthorized, "Your account could not be found. Please log in again.")
			return
		}
		log.Printf("change password lookup failed for %s %s: %v", tokenRole, userID, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not read your account right now. Please try again.")
		return
	}
	role = strings.ToLower(strings.TrimSpace(role))
	if role != "student" && role != "teacher" && role != "parent" {
		writeJSONError(w, http.StatusUnauthorized, "Your account could not be found. Please log in again.")
		return
	}

	if !helpers.CheckPasswordMatch(passwordHash, req.OldPassword) {
		writeJSONError(w, http.StatusUnauthorized, "Your current password is incorrect")
		return
	}
	newHash, err := helpers.HashPassword(req.NewPassword)
	if err != nil {
		writePasswordHashError(w, err, "change password")
		return
	}

	tableName := role + "s"
	result, err := h.DB.Exec("UPDATE "+tableName+" SET password_hashed = $1, is_first_login = $2 WHERE id = $3", newHash, false, userID)
	if err != nil {
		log.Printf("change password update failed for %s %s: %v", role, userID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update password")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		writeJSONError(w, http.StatusUnauthorized, "Your account could not be found. Please log in again.")
		return
	}
	if role == "student" {
		var student models.Student
		if err := h.DB.QueryRow("SELECT id, full_name, email, reg_number FROM students WHERE id = $1", userID).Scan(&student.ID, &student.FullName, &student.Email, &student.RegNumber); err == nil {
			body := fmt.Sprintf("Dear %s,\n\nYour password has been changed.\nIf you did not make this change please contact the school immediately.\n\nRegards,\nRichsteve Academy", student.FullName)
			if err := helpers.NotifyStudentAndParent(h.DB, student, "Password Changed", body); err != nil {
				log.Printf("Warning: password notification failed: %v", err)
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Password Updated Successfully"})
}
