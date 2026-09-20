package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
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
		writeAcademicLookupError(w, err, "register student: official class check")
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
		writeAcademicLookupError(w, err, "register student: active session lookup")
		return
	}

	// Case-INSENSITIVE, matching the public registration path
	// (handlers/registration.go) and the login lookup (handlers/auth.go).
	//
	// This check used a case-sensitive "email = $1" while login matched on
	// LOWER(email), so an admin could create a second account for an address
	// that already existed in different letter case. Login then became
	// ambiguous: it runs the case-insensitive lookup through QueryRow, which
	// returns whichever matching row Postgres happens to produce first. The
	// password hash and the status used by the approval gate could therefore
	// come from the other account, and the legitimate owner of the address
	// could be refused entry to their own record.
	//
	// The students.email UNIQUE constraint is case-sensitive, so it does not
	// catch this on its own; agreeing on LOWER() across all three paths is what
	// makes the duplicate impossible to create in the first place.
	var count int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM students WHERE LOWER(email) = LOWER($1)", req.Email).Scan(&count); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check email")
		return
	}
	if count > 0 {
		writeJSONError(w, http.StatusConflict, "Email already registered")
		return
	}

	hashedPassword, err := helpers.HashPassword(req.Password)
	if err != nil {
		writePasswordHashError(w, err, "register student")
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
		log.Printf("Warning: Could not send welcome notification: %v", err)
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
