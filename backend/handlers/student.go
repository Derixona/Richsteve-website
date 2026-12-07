package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"school-backend/middleware"
	"school-backend/models"

	"strings"

	"github.com/gorilla/mux"
)

type StudentHandler struct {
	DB *sql.DB
}

// RegisterStudent used to live here. It created an immediately-active student
// from a form the office filled in, chose the password itself, and emailed it
// -- a second admission path that skipped the public application and the
// approval queue entirely, so a student row could not say which process had
// produced it. The Admin manual-add workflow it belonged to was retired
// deliberately; students are created ONLY by PublicRegisterStudent in
// handlers/registration.go, which writes a 'pending' row that ApproveStudent
// then activates. Removing it also removed the /student/register endpoint and
// the admin-staff page that posted to it.
//
// What stays in this file is what the handler still owns: reading the student
// directory, one student's record, a student's own profile update, and
// deletion.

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

// isForeignKeyViolation reports whether err is a Postgres foreign-key
// violation (SQLSTATE 23503), i.e. the row could not be written or removed
// because another table still references it. Callers use it to explain the
// real reason instead of collapsing every database error into "not found".
func isForeignKeyViolation(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "23503") ||
		strings.Contains(strings.ToLower(err.Error()), "violates foreign key constraint")
}

func (h *StudentHandler) GetAllStudents(w http.ResponseWriter, r *http.Request) {
	// Only active students are returned by default; graduated, inactive, and
	// transferred students have their own dedicated views.
	rows, err := h.DB.Query("SELECT id, full_name, phone_number, email, class, session, payment, reg_number, user_name, is_first_login, role, status, COALESCE(gender, ''), created_at, COALESCE(avatar_path, '') FROM students WHERE status = 'active' ORDER BY full_name")
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}
	defer rows.Close()
	students := make([]models.Student, 0)
	for rows.Next() {
		var student models.Student
		if err := rows.Scan(&student.ID, &student.FullName, &student.PhoneNumber, &student.Email, &student.Class, &student.Session, &student.Payment, &student.RegNumber, &student.UserName, &student.IsFirstLogin, &student.Role, &student.Status, &student.Gender, &student.CreatedAt, &student.AvatarPath); err != nil {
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
	if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, class, session, payment, reg_number, user_name, is_first_login, role, status, COALESCE(gender, ''), created_at FROM students WHERE id = $1", studentID).Scan(&student.ID, &student.FullName, &student.PhoneNumber, &student.Email, &student.Class, &student.Session, &student.Payment, &student.RegNumber, &student.UserName, &student.IsFirstLogin, &student.Role, &student.Status, &student.Gender, &student.CreatedAt); err != nil {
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

// DeleteStudent removes a student from the school's active roll.
//
// It is a SOFT delete: the row is kept and moved to status 'inactive' rather
// than removed. The route, the role guard and the response shape are unchanged
// -- what changed is that the action stops being irreversible.
//
// Why it has to be soft. `payments.student_id` and `results.student_id` are
// both declared REFERENCES students(id) ON DELETE CASCADE (migration 001), so
// `DELETE FROM students` did not merely remove the student: it destroyed every
// payment record and every result row that student had, including published
// results the family may already hold a printed copy of. There is no
// confirmation step and no undo, and the two tables it emptied are the school's
// financial and academic record. An admin clearing out a mistyped name could
// not tell the difference between a student with no history and one with three
// terms of results.
//
// A student who has left the school is a different case, and the codebase
// already models it properly: handlers/promotion.go RecordStudentDeparture
// records a transfer or withdrawal against promotion_history and sets the
// status, which is what an admin should reach for when a real student leaves.
// This endpoint stays the blunt instrument for a record that should not have
// existed -- and now it keeps the data either way.
//
// is_active is set alongside status, not instead of it. Both columns describe
// whether a student is on the roll, they were written by different parts of the
// codebase, and leaving one of them TRUE is exactly how a deactivated student
// reappears in a view that happens to read the other.
func (h *StudentHandler) DeleteStudent(w http.ResponseWriter, r *http.Request) {
	// The route is already wrapped in RequireAnyRole("admin"), but we re-check
	// the role from the verified token here too. Defence in depth: a future
	// change to the route wiring can't silently open this up to staff,
	// teachers, students, or parents. Removing a student from the roll stays a
	// main-admin-only action.
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can remove a student")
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

	// `AND status <> 'inactive'` is what keeps RowsAffected meaningful: without
	// it, removing an already-inactive student would report success again, and
	// the caller could never tell a real change from a repeat.
	result, err := h.DB.Exec(
		"UPDATE students SET status = 'inactive', is_active = FALSE WHERE id = $1 AND status <> 'inactive'",
		userID,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Unable to remove student")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		// Either there is no such student, or they are already off the roll.
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}

	// Still logged, though it is now reversible: this remains the school's most
	// consequential student action.
	log.Printf("student %s moved to inactive by %s", userID, role)

	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Student removed from the roll. Their payment and result records have been kept."})
}

// GetOnboardingStatus reports the authenticated student's first-time setup status.
// It checks the database record for the session user ID, determines if a valid
// passport photograph exists, whether password change is required, and reports
// the applicable scenario ("A" if passport exists, "B" if passport is missing).
func (h *StudentHandler) GetOnboardingStatus(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	role, roleOK := middleware.RoleFromContext(r)
	if !ok || !roleOK || role != "student" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var avatar, exceptionStatus string
	var firstLogin bool
	if err := h.DB.QueryRow("SELECT COALESCE(avatar_path, ''), is_first_login, COALESCE(uniform_exception_status, '') FROM students WHERE id = $1", userID).Scan(&avatar, &firstLogin, &exceptionStatus); err != nil {
		if err == sql.ErrNoRows {
			writeJSONError(w, http.StatusNotFound, "Student account not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Could not determine onboarding status")
		return
	}

	trimmedAvatar := strings.TrimSpace(avatar)
	passportExists := trimmedAvatar != "" && trimmedAvatar != defaultAvatar && !strings.HasSuffix(trimmedAvatar, "default-avatar.svg")
	passportValid := passportExists && (strings.HasPrefix(trimmedAvatar, "/static/uploads/") || strings.HasPrefix(trimmedAvatar, "http://") || strings.HasPrefix(trimmedAvatar, "https://"))
	// An approved uniform exception (no passport because of uniform hardship,
	// reason recorded and approved by the office) satisfies the passport step
	// exactly as an uploaded photo does -- the student must not be looped back
	// to upload a photo they have been excused from.
	if strings.TrimSpace(exceptionStatus) == "approved" {
		passportExists = true
		passportValid = true
	}
	passwordChangeRequired := firstLogin
	firstLoginSetupComplete := passportValid && !passwordChangeRequired
	scenario := "B"
	if passportValid {
		scenario = "A"
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"passport_exists":            passportExists,
		"passport_reference_valid":   passportValid,
		"password_change_required":   passwordChangeRequired,
		"first_login_setup_complete": firstLoginSetupComplete,
		"scenario":                   scenario,
	})
}
