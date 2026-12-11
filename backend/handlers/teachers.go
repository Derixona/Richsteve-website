package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

type TeacherHandler struct {
	DB *sql.DB
}

// RegisterTeachers creates a new teacher account. There is NO username
// field -- the login identity is the teacher's email address, and a unique
// employee number is generated automatically from a durable database
// sequence rather than being typed in.
func (h *TeacherHandler) RegisterTeachers(w http.ResponseWriter, r *http.Request) {
	var teacher models.Teacher
	if err := json.NewDecoder(r.Body).Decode(&teacher); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	teacher.FullName = strings.TrimSpace(teacher.FullName)
	teacher.Email = strings.TrimSpace(teacher.Email)
	teacher.EmployeeRole = strings.TrimSpace(teacher.EmployeeRole)
	teacher.Subject = strings.TrimSpace(teacher.Subject)
	if teacher.EmployeeRole == "" {
		teacher.EmployeeRole = "Subject Teacher"
	}
	// Subject is NOT required.
	//
	// teachers.subject is a single free-text label kept for display only. What
	// actually decides which subjects a teacher may enter marks for is
	// teacher_assignments, which is a many-to-many table: one teacher holds any
	// number of (class, subject) pairs. Requiring a subject here made the
	// registration form assert a one-teacher-one-subject relationship the data
	// model does not have, and it blocked registering a teacher before the
	// timetable that gives them their subjects has been drawn up. The office can
	// leave it blank and fill it in later; the column accepts an empty string.
	if teacher.FullName == "" || teacher.Email == "" {
		writeJSONError(w, http.StatusBadRequest, "Name and email are required")
		return
	}
	canonical := map[string]string{"class teacher": "Class Teacher", "subject teacher": "Subject Teacher"}
	role, validRole := canonical[strings.ToLower(teacher.EmployeeRole)]
	if !validRole {
		writeJSONError(w, http.StatusBadRequest, "Teacher onboarding accepts Class Teacher or Subject Teacher only")
		return
	}
	teacher.EmployeeRole = role
	if role == "Class Teacher" && teacher.ClassID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Choose the class this teacher will lead as Class Teacher")
		return
	}
	if role != "Class Teacher" && teacher.ClassID != 0 {
		writeJSONError(w, http.StatusBadRequest, "Only a Class Teacher can be assigned a class to lead")
		return
	}
	teacher.UserName = teacher.Email // login identity is the email; no separate username is collected
	var count int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM teachers WHERE email = $1", teacher.Email).Scan(&count); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check email")
		return
	}
	if count > 0 {
		writeJSONError(w, http.StatusConflict, "Email already registered")
		return
	}
	// Sealed with a secret nobody knows; the teacher activates from an emailed link.
	sealedPassword, err := helpers.GenerateTempPassword()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "password error")
		return
	}
	hashedPassword, err := helpers.HashPassword(sealedPassword)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Password error")
		return
	}

	teacher.PasswordHashed = hashedPassword
	teacher.IsFirstLogin = true
	teacher.Role = "teacher"
	teacher.CreatedAt = time.Now()

	// The employee number is now the LOWEST one not currently in use (see
	// helpers.GenerateEmployeeNumber), not the next value of a counter. Two
	// registrations arriving at the same instant can therefore both compute the
	// same number, which makes the retry loop below the concurrency mechanism
	// rather than a defensive nicety: the UNIQUE constraint on
	// teachers.employee_number rejects the loser, the loop asks for a number
	// again, and this time the winner's number is on file so the free one it
	// returns is the next. See lowestAvailableNumber in helpers/regnumber.go for
	// why the lock deliberately does not live in the allocator itself.
	//
	// maxAttempts is sized for the contention it can actually meet: with k
	// simultaneous registrations the unluckiest caller needs at most k-1
	// retries, so ten covers ten registrations landing in the same instant --
	// far beyond an office intake -- and each retry costs one indexed read.
	//
	// Only a collision ON THE EMPLOYEE NUMBER is retried. A duplicate email is a
	// real conflict that another attempt cannot resolve, so it leaves the loop
	// immediately instead of burning the remaining attempts before failing.
	// Lock the chosen class before creating the account. Never report a Class
	// Teacher registration as successful while silently dropping its assignment.
	var classTx *sql.Tx
	if teacher.EmployeeRole == "Class Teacher" {
		classTx, err = h.DB.Begin()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to start class teacher registration")
			return
		}
		defer classTx.Rollback()
		var classID int
		if err := classTx.QueryRow("SELECT id FROM classes WHERE id = $1 FOR UPDATE", teacher.ClassID).Scan(&classID); err != nil {
			if err == sql.ErrNoRows {
				writeJSONError(w, http.StatusBadRequest, "Invalid class")
			} else {
				writeJSONError(w, http.StatusInternalServerError, "Could not verify class")
			}
			return
		}
		var occupied bool
		if err := classTx.QueryRow("SELECT EXISTS(SELECT 1 FROM class_teacher_assignments WHERE class_id = $1)", teacher.ClassID).Scan(&occupied); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Could not verify class assignment")
			return
		}
		if occupied {
			writeJSONError(w, http.StatusConflict, "This class already has a class teacher. Use Change employee role to explicitly reassign it.")
			return
		}
	}
	const maxAttempts = 10
	var insertErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		empNumber, genErr := helpers.GenerateEmployeeNumber(h.DB)
		if genErr != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to generate employee number")
			return
		}
		teacher.EmployeeNumber = empNumber

		if classTx != nil {
			if _, err := classTx.Exec("SAVEPOINT teacher_registration"); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "Failed to prepare teacher registration")
				return
			}
		}
		exec := h.DB.Exec
		if classTx != nil {
			exec = classTx.Exec
		}
		_, insertErr = exec("INSERT INTO teachers (full_name, phone_number, email, employee_number, subject, employee_role, user_name, password_hashed, is_first_login, role, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)", teacher.FullName, teacher.PhoneNumber, teacher.Email, teacher.EmployeeNumber, teacher.Subject, teacher.EmployeeRole, teacher.UserName, teacher.PasswordHashed, teacher.IsFirstLogin, teacher.Role, teacher.CreatedAt)
		if insertErr == nil {
			break
		}
		if !isEmployeeNumberConflict(insertErr) {
			break
		}
		if classTx != nil {
			if _, err := classTx.Exec("ROLLBACK TO SAVEPOINT teacher_registration"); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "Failed to retry teacher registration")
				return
			}
		}
	}
	if insertErr != nil {
		log.Printf("failed to register teacher %q: %v", teacher.Email, insertErr)
		writeJSONError(w, http.StatusInternalServerError, "Failed to Register Teacher")
		return
	}
	var teacherID int
	queryRow := h.DB.QueryRow
	if classTx != nil {
		queryRow = classTx.QueryRow
	}
	if err := queryRow("SELECT id FROM teachers WHERE email = $1", teacher.Email).Scan(&teacherID); err != nil {
		if classTx != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to complete class teacher registration")
			return
		}
		log.Printf("event=activation_email_failed role=teacher stage=lookup error=%q", err)
		w.Header().Set("Content-type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(struct {
			Message string `json:"message"`
		}{Message: "Account created but email could not be sent."})
		return
	}
	callerID, _ := middleware.UserIDFromContext(r)
	if classTx != nil {
		if _, err := classTx.Exec(`INSERT INTO class_teacher_assignments (teacher_id, class_id, created_by) VALUES ($1, $2, $3)`, teacherID, teacher.ClassID, callerID); err != nil {
			log.Printf("class teacher registration assignment failed: %v", err)
			if isUniqueViolation(err) {
				writeJSONError(w, http.StatusConflict, "This class already has a class teacher. No account was created; refresh and try again.")
			} else {
				writeJSONError(w, http.StatusInternalServerError, "Could not assign this class. No account was created; please try again.")
			}
			return
		}
		if err := classTx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Could not complete class teacher registration")
			return
		}
	}
	// The token's role stays "teacher" (that is the table Admin Staff employees
	// live in), but the email should say what the account actually is.
	accountLabel := "teacher"
	if strings.EqualFold(teacher.EmployeeRole, "admin staff") {
		accountLabel = "admin staff"
	}
	if err := sendStaffOrParentActivation(r.Context(), h.DB, helpers.RoleTeacher, accountLabel, strconv.Itoa(teacherID), teacher.FullName, teacher.Email, callerID); err != nil {
		log.Printf("event=activation_email_failed role=teacher user=%d error=%q", teacherID, err)
		w.Header().Set("Content-type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(struct {
			Message string `json:"message"`
		}{Message: "Account created but email could not be sent."})
		return
	}
	successMessage := "Teacher registered. An activation link has been emailed to them."
	if accountLabel == "admin staff" {
		successMessage = "Admin staff registered. Their login details have been emailed to them."
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: successMessage})
}

// isEmployeeNumberConflict reports whether err is a UNIQUE violation on
// teachers.employee_number -- the one collision RegisterTeachers' retry loop
// exists to resolve, because the allocator hands out the lowest free number and
// two simultaneous registrations can therefore compute the same one.
//
// It is deliberately narrower than isUniqueViolation. Retrying on ANY unique
// violation would also retry a duplicate email, which no amount of retrying can
// resolve; the caller therefore checks this instead of the general predicate.
//
// The constraint is matched by name, which is the identifier Postgres puts in the
// error. Migration 001 declares employee_number UNIQUE inline, so the name is
// Postgres's own teachers_employee_number_key; the column-name alternative keeps
// the check working if that constraint is ever re-declared under an explicit
// name.
func isEmployeeNumberConflict(err error) bool {
	if !isUniqueViolation(err) {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "teachers_employee_number_key") ||
		strings.Contains(msg, "employee_number")
}

// UpdateTeacherRole changes a teacher's employee role (Admin only). Changing
// to Class Teacher with a class also moves the class-teacher assignment, so
// the privileges follow the role immediately; changing away from Class
// Teacher removes the assignment. Changing to/from Admin Staff changes the
// role issued at next sign-in. Every saved role change revokes the employee's
// teacher/staff sessions in the same transaction, including on demotion.
func (h *TeacherHandler) UpdateTeacherRole(w http.ResponseWriter, r *http.Request) {
	teacherID, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil || teacherID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid teacher ID")
		return
	}
	var req struct {
		EmployeeRole string `json:"employee_role"`
		ClassID      int    `json:"class_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	canonical := map[string]string{
		"class teacher":   "Class Teacher",
		"subject teacher": "Subject Teacher",
		"admin staff":     "Admin Staff",
	}
	role, ok := canonical[strings.ToLower(strings.TrimSpace(req.EmployeeRole))]
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "Employee role must be Class Teacher, Subject Teacher or Admin Staff")
		return
	}
	if role == "Class Teacher" && req.ClassID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Choose the class this teacher will lead as Class Teacher")
		return
	}
	if role != "Class Teacher" && req.ClassID != 0 {
		writeJSONError(w, http.StatusBadRequest, "Only a Class Teacher can be assigned a class to lead")
		return
	}
	callerID, _ := middleware.UserIDFromContext(r)
	tx, err := h.DB.Begin()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to update teacher role")
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE teachers SET employee_role = $1 WHERE id = $2", role, teacherID)
	if err != nil {
		log.Printf("update teacher role %d: %v", teacherID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update teacher role")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeJSONError(w, http.StatusNotFound, "Teacher not found")
		return
	}
	if role == "Class Teacher" && req.ClassID > 0 {
		var lockedClassID int
		if err := tx.QueryRow("SELECT id FROM classes WHERE id = $1 FOR UPDATE", req.ClassID).Scan(&lockedClassID); err != nil {
			if err == sql.ErrNoRows {
				writeJSONError(w, http.StatusBadRequest, "Invalid class")
			} else {
				log.Printf("failed to lock class %d for role change: %v", req.ClassID, err)
				writeJSONError(w, http.StatusInternalServerError, "Could not verify class")
			}
			return
		}
		if _, err := tx.Exec("DELETE FROM class_teacher_assignments WHERE teacher_id = $1 OR class_id = $2", teacherID, req.ClassID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to update teacher role")
			return
		}
		if _, err := tx.Exec("INSERT INTO class_teacher_assignments (teacher_id, class_id, created_by) VALUES ($1, $2, $3)", teacherID, req.ClassID, callerID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to update teacher role")
			return
		}
	} else if role != "Class Teacher" {
		if _, err := tx.Exec("DELETE FROM class_teacher_assignments WHERE teacher_id = $1", teacherID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to update teacher role")
			return
		}
	}
	// A signed JWT carries the role granted at login. Revoke both kinds of
	// employee session before committing, or a demoted office employee could
	// keep office privileges until their old token expires. Parent accounts
	// with the same numeric ID are separate identities and must not be revoked.
	if _, err := tx.Exec("DELETE FROM sessions WHERE user_id = $1 AND role IN ('teacher', 'staff')", strconv.Itoa(teacherID)); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Could not revoke existing employee sessions; role was not changed")
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to update teacher role")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{"message": "Teacher role updated. The employee must sign in again.", "employee_role": role})
}

func (h *TeacherHandler) GetAllTeachers(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(`SELECT t.id, t.full_name, t.phone_number, t.email, t.employee_number, t.subject, t.employee_role, t.user_name, t.is_first_login, t.is_present, t.role, t.created_at,
		COALESCE((SELECT string_agg(DISTINCT s.name, ', ' ORDER BY s.name) FROM teacher_assignments ta JOIN subjects s ON s.id = ta.subject_id WHERE ta.teacher_id = t.id), '')
		FROM teachers t ORDER BY t.full_name`)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Teacher not found")
		return
	}
	defer rows.Close()
	teachers := make([]models.Teacher, 0)
	for rows.Next() {
		var teacher models.Teacher
		if err := rows.Scan(&teacher.ID, &teacher.FullName, &teacher.PhoneNumber, &teacher.Email, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.UserName, &teacher.IsFirstLogin, &teacher.IsPresent, &teacher.Role, &teacher.CreatedAt, &teacher.AssignedSubjects); err != nil {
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
	if !canAccessTeacher(r, teacherID) {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}
	var teacher models.Teacher
	var lastPresentAt sql.NullTime
	if err := h.DB.QueryRow(`SELECT t.id, t.full_name, t.phone_number, t.email, t.employee_number, t.subject, t.employee_role, t.user_name, t.is_first_login, t.is_present, t.last_present_at, t.avatar_path, t.role, t.created_at,
		COALESCE((SELECT string_agg(DISTINCT s.name, ', ' ORDER BY s.name) FROM teacher_assignments ta JOIN subjects s ON s.id = ta.subject_id WHERE ta.teacher_id = t.id), ''),
		COALESCE((SELECT cta.class_id FROM class_teacher_assignments cta WHERE cta.teacher_id = t.id ORDER BY cta.class_id LIMIT 1), 0),
		COALESCE((SELECT c.name FROM class_teacher_assignments cta JOIN classes c ON c.id = cta.class_id WHERE cta.teacher_id = t.id ORDER BY cta.class_id LIMIT 1), '')
		FROM teachers t WHERE t.id = $1`, teacherID).Scan(&teacher.ID, &teacher.FullName, &teacher.PhoneNumber, &teacher.Email, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.UserName, &teacher.IsFirstLogin, &teacher.IsPresent, &lastPresentAt, &teacher.AvatarPath, &teacher.Role, &teacher.CreatedAt, &teacher.AssignedSubjects, &teacher.ClassID, &teacher.ClassName); err != nil {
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
	if role, _ := middleware.RoleFromContext(r); role != "admin" && role != "staff" {
		writeJSONError(w, 403, "Only the school office records staff attendance. Teachers can view their own attendance.")
		return
	}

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

	if !canAccessTeacher(r, teacherID) {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}

	var exists bool
	if err := h.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM teachers WHERE id = $1 AND role = 'teacher')", teacherID).Scan(&exists); err != nil || !exists {
		writeJSONError(w, http.StatusNotFound, "Teacher not found")

		return
	}
	today := time.Now().UTC().Format("2006-01-02")

	// Both the flag on the teacher row and the dated attendance row describe
	// the same fact, so they are written in one transaction. Previously the
	// first UPDATE failing was not reported at all -- err was only checked with
	// `if err == nil` -- and the handler answered "marked successfully" having
	// written nothing. A failed dated insert was reported as an error and then
	// the success body was written on top of it, because the error branch did
	// not return. Either way the caller was told a mark was recorded when it
	// was not.
	tx, err := h.DB.Begin()
	if err != nil {
		log.Printf("failed to begin attendance update for teacher %s: %v", teacherID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update attendance")
		return
	}
	defer tx.Rollback()

	if req.IsPresent {
		if _, err := tx.Exec("UPDATE teachers SET is_present = TRUE, last_present_at = $1 WHERE id = $2", time.Now().UTC(), teacherID); err != nil {
			log.Printf("failed to mark teacher %s present: %v", teacherID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update attendance")
			return
		}
		// marked_by / marked_at record WHO recorded this and WHEN, which
		// teacher_attendance (migration 005) could not answer: a row meant
		// "present" and nothing more. The label is resolved to a readable
		// name HERE, at write time, rather than joined at read time from the
		// caller's numeric ID -- the id space is shared across the
		// teachers/students/parents tables, so a later join could attribute
		// an attendance record to a different person entirely, and a
		// snapshot of the name as it was is also the more faithful audit
		// record if that account is later renamed or removed.
		//
		// ON CONFLICT DO UPDATE rather than DO NOTHING: re-marking a teacher
		// present on the same day is a correction of who recorded it, and
		// leaving the first marker's name attached would misattribute it.
		if _, err := tx.Exec(`
			INSERT INTO teacher_attendance (teacher_id, attendance_date, marked_by, marked_at)
			VALUES ($1, $2, $3, NOW())
			ON CONFLICT (teacher_id, attendance_date) DO UPDATE SET
				marked_by = EXCLUDED.marked_by,
				marked_at = EXCLUDED.marked_at
		`, teacherID, today, attendanceMarkerLabel(r)); err != nil {
			log.Printf("failed to record attendance for teacher %s: %v", teacherID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update attendance")
			return
		}
	} else {
		if _, err := tx.Exec("UPDATE teachers SET is_present = FALSE WHERE id = $1", teacherID); err != nil {
			log.Printf("failed to mark teacher %s absent: %v", teacherID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update attendance")
			return
		}
		if _, err := tx.Exec("DELETE FROM teacher_attendance WHERE teacher_id = $1 AND attendance_date = $2", teacherID, today); err != nil {
			log.Printf("failed to delete attendance for teacher %s: %v", teacherID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to update attendance")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		log.Printf("failed to save attendance for teacher %s: %v", teacherID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update attendance")
		return
	}

	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Teacher attendance marked successfully"})
}

func (h *TeacherHandler) DeleteTeacherByID(w http.ResponseWriter, r *http.Request) {
	// The route is already wrapped in RequireAnyRole("admin"), but we re-check
	// the role from the verified token here too. Defence in depth: a future
	// change to the route wiring can't silently open deletion up to staff or
	// teachers themselves. Deleting a teacher record is irreversible, so it
	// stays a main-admin-only action.
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can delete a teacher")
		return
	}
	teacherID := mux.Vars(r)["id"]
	if teacherID == "" {
		teacherID = r.URL.Query().Get("id")
	}
	if teacherID == "" {
		writeJSONError(w, http.StatusBadRequest, "Teacher ID is required")
		return
	}
	// Validate the shape of the id before it reaches SQL. Postgres rejects a
	// non-numeric id for an integer column with a syntax error, and routing
	// that through the generic error path below reported a malformed request
	// as "Teacher not found" -- which is a different thing.
	id, convErr := strconv.Atoi(teacherID)
	if convErr != nil {
		writeJSONError(w, http.StatusBadRequest, "Teacher ID must be a number")
		return
	}

	// The delete and the session cleanup are one unit: committing a deleted
	// teacher while leaving their login behind is exactly the orphaned-auth
	// state this is meant to avoid.
	tx, err := h.DB.Begin()
	if err != nil {
		log.Printf("failed to begin teacher delete for %d: %v", id, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not delete the teacher. Please try again.")
		return
	}
	defer tx.Rollback()

	result, err := tx.Exec("DELETE FROM teachers WHERE id = $1", id)
	if err != nil {
		if isForeignKeyViolation(err) {
			// Nothing references teachers(id) with ON DELETE RESTRICT today --
			// teacher_attendance cascades -- so this is a guard against a future
			// migration introducing a restricting reference. Say what is
			// actually wrong instead of reporting a bare "not found".
			log.Printf("teacher %d could not be deleted, a dependent record still references it: %v", id, err)
			writeJSONError(w, http.StatusConflict, "This teacher cannot be permanently deleted because other records still reference them. Remove those records first.")
			return
		}
		log.Printf("failed to delete teacher %d: %v", id, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not delete the teacher. Please try again.")
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		log.Printf("failed to read delete result for teacher %d: %v", id, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not delete the teacher. Please try again.")
		return
	}
	if affected == 0 {
		writeJSONError(w, http.StatusNotFound, "Teacher not found")
		return
	}

	// Drop the sessions that belong to this account, so a deleted teacher (or
	// Admin Staff member) cannot keep using a token that is still live.
	//
	// The role filter is load-bearing. sessions.user_id is a bare string, and
	// students/teachers/parents each have their own id sequence -- student #7
	// and teacher #7 are different people. Deleting by user_id alone would
	// sign the wrong person out, which is the same id-collision hazard the
	// auth middleware and ChangePassword are careful about.
	if _, err := tx.Exec("DELETE FROM sessions WHERE user_id = $1 AND role IN ('teacher', 'staff')", strconv.Itoa(id)); err != nil {
		log.Printf("failed to clear sessions for deleted teacher %d: %v", id, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not delete the teacher. Please try again.")
		return
	}

	if err := tx.Commit(); err != nil {
		log.Printf("failed to commit teacher delete for %d: %v", id, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not delete the teacher. Please try again.")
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
	// Same validation the student and admin uploads use: extension, sniffed
	// MIME type, and a real image decode. The previous extension-only check
	// let arbitrary bytes be written into a publicly served static directory.
	if err := validateAvatarFile(file, header.Filename); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	// The timestamp gives each upload its own URL. With a fixed name the
	// browser kept serving the previously cached photo, so a teacher who
	// uploaded a new picture appeared to see no change at all.
	ext := strings.ToLower(filepath.Ext(header.Filename))
	filename := fmt.Sprintf("teacher-%s-%d%s", userID, time.Now().Unix(), ext)

	// StoreUpload decides the backing store; see upload_storage.go. It writes
	// to the SAME place AvatarHandler reads from, which is what a hand-written
	// directory literal here got wrong.
	avatarPath, err := StoreUpload(r.Context(), "teachers", filename, file)
	if err != nil {
		log.Printf("teacher avatar upload failed for %s: %v", userID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to save avatar")
		return
	}
	previousAvatar := currentAvatarPath(h.DB, "SELECT COALESCE(avatar_path, '') FROM teachers WHERE id = $1", userID)
	if _, err := h.DB.Exec("UPDATE teachers SET avatar_path = $1 WHERE id = $2 AND role = 'teacher'", avatarPath, userID); err != nil {
		deleteUploadQuietly(r.Context(), avatarPath)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update avatar")
		return
	}
	deleteUploadQuietly(r.Context(), previousAvatar)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"avatar_path": avatarPath})
}
