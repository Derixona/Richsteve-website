package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"school-backend/services"
	"strconv"
	"strings"
	"time"
)

// PromotionHandler implements the end-of-third-term promotion workflow:
// Primary 1 -> ... -> SS 2 -> SS 3 move to the next class, while SS 3
// graduates instead of moving to another active class. Every change is
// recorded in promotion_history so academic history is preserved rather
// than overwritten.
type PromotionHandler struct {
	DB *sql.DB
}

func NewPromotionHandler(db *sql.DB) *PromotionHandler {
	return &PromotionHandler{DB: db}
}

// PromotionPreview returns the students currently eligible for promotion in
// a class, plus what their next class (or "GRADUATED") would be.
func (h *PromotionHandler) PromotionPreview(w http.ResponseWriter, r *http.Request) {
	classID := r.URL.Query().Get("class_id")
	if classID == "" {
		writeJSONError(w, http.StatusBadRequest, "Class ID is required")
		return
	}

	var className string
	if err := h.DB.QueryRow("SELECT name FROM classes WHERE id = $1", classID).Scan(&className); err != nil {
		writeJSONError(w, http.StatusNotFound, "Class not found")
		return
	}

	nextClass, willGraduate := models.PromotionPath[className]
	isFinalClass := className == "SS 3"

	rows, err := h.DB.Query(`
		SELECT id, full_name, reg_number, COALESCE(gender, ''), class, status
		FROM students
		WHERE class = $1 AND status = 'active'
		ORDER BY full_name
	`, className)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch students")
		return
	}
	defer rows.Close()

	students := make([]classStudent, 0)
	for rows.Next() {
		var s classStudent
		if err := rows.Scan(&s.ID, &s.FullName, &s.RegNumber, &s.Gender, &s.Class, &s.Status); err != nil {
			log.Printf("Error scanning student: %v", err)
			continue
		}
		students = append(students, s)
	}

	resultAction := "promote"
	if isFinalClass {
		resultAction = "graduate"
		nextClass = "GRADUATED"
	}
	_ = willGraduate

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"class":      map[string]interface{}{"id": classID, "name": className},
		"next_class": nextClass,
		"action":     resultAction,
		"students":   students,
	})
}

// PromoteStudents moves the given students from their current class to the
// official next class, for the given destination academic session.
// SS 3 students cannot be promoted this way -- they must be graduated via
// GraduateStudents instead.
func (h *PromotionHandler) PromoteStudents(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req struct {
		StudentIDs        []int `json:"student_ids"`
		AcademicSessionID int   `json:"academic_session_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if len(req.StudentIDs) == 0 {
		writeJSONError(w, http.StatusBadRequest, "At least one student must be selected")
		return
	}

	sessionID := req.AcademicSessionID
	if sessionID == 0 {
		activeID, _, err := helpers.ActiveAcademicSession(h.DB)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		sessionID = activeID
	} else {
		var exists bool
		if err := h.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM academic_sessions WHERE id = $1)", sessionID).Scan(&exists); err != nil || !exists {
			writeJSONError(w, http.StatusBadRequest, "Invalid academic session")
			return
		}
	}

	tx, err := h.DB.Begin()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Database error")
		return
	}
	defer tx.Rollback()

	promoted := 0
	var skipped []string
	for _, studentID := range req.StudentIDs {
		var currentClass, fullName string
		if err := tx.QueryRow("SELECT class, full_name FROM students WHERE id = $1 AND status = 'active'", studentID).Scan(&currentClass, &fullName); err != nil {
			skipped = append(skipped, "student #"+strconv.Itoa(studentID)+" (not found or not active)")
			continue
		}

		nextClass, ok := models.PromotionPath[currentClass]
		if !ok {
			// SS 3 (or any class with no defined path) must use graduation instead.
			skipped = append(skipped, fullName+" (has no further class -- use graduation instead)")
			continue
		}

		if _, err := tx.Exec("UPDATE students SET class = $1 WHERE id = $2", nextClass, studentID); err != nil {
			log.Printf("failed to promote student %d: %v", studentID, err)
			skipped = append(skipped, fullName+" (database error)")
			continue
		}

		if _, err := tx.Exec(
			"INSERT INTO promotion_history (student_id, previous_class, new_class, academic_session_id, promoted_by, status) VALUES ($1, $2, $3, $4, $5, 'promoted')",
			studentID, currentClass, nextClass, sessionID, userID,
		); err != nil {
			log.Printf("failed to record promotion history for student %d: %v", studentID, err)
		}
		promoted++
	}

	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to save promotions")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":        "Promoted " + strconv.Itoa(promoted) + " student(s)",
		"promoted_count": promoted,
		"skipped":        skipped,
	})
}

// GraduateStudents marks the given SS 3 students as GRADUATED. Their
// records (and full academic history) are preserved permanently -- they
// are simply excluded from active-class listings from now on.
func (h *PromotionHandler) GraduateStudents(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req struct {
		StudentIDs        []int `json:"student_ids"`
		AcademicSessionID int   `json:"academic_session_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if len(req.StudentIDs) == 0 {
		writeJSONError(w, http.StatusBadRequest, "At least one student must be selected")
		return
	}

	sessionID := req.AcademicSessionID
	if sessionID == 0 {
		activeID, _, err := helpers.ActiveAcademicSession(h.DB)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		sessionID = activeID
	}

	tx, err := h.DB.Begin()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Database error")
		return
	}
	defer tx.Rollback()

	graduated := 0
	var skipped []string
	for _, studentID := range req.StudentIDs {
		var currentClass, fullName string
		if err := tx.QueryRow("SELECT class, full_name FROM students WHERE id = $1 AND status = 'active'", studentID).Scan(&currentClass, &fullName); err != nil {
			skipped = append(skipped, "student #"+strconv.Itoa(studentID)+" (not found or not active)")
			continue
		}

		if _, err := tx.Exec(
			"UPDATE students SET status = 'graduated', is_active = FALSE, graduation_session_id = $1, graduated_at = NOW(), graduated_by = $2 WHERE id = $3",
			sessionID, userID, studentID,
		); err != nil {
			log.Printf("failed to graduate student %d: %v", studentID, err)
			skipped = append(skipped, fullName+" (database error)")
			continue
		}

		if _, err := tx.Exec(
			"INSERT INTO promotion_history (student_id, previous_class, new_class, academic_session_id, promoted_by, status) VALUES ($1, $2, NULL, $3, $4, 'graduated')",
			studentID, currentClass, sessionID, userID,
		); err != nil {
			log.Printf("failed to record graduation history for student %d: %v", studentID, err)
		}
		graduated++
	}

	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to save graduation")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":         "Graduated " + strconv.Itoa(graduated) + " student(s)",
		"graduated_count": graduated,
		"skipped":         skipped,
	})
}

// graduatedStudent is a row returned by ListGraduatedStudents.
type graduatedStudent struct {
	ID                int    `json:"id"`
	FullName          string `json:"full_name"`
	RegNumber         string `json:"reg_number"`
	Gender            string `json:"gender"`
	LastClass         string `json:"last_class"`
	GraduationSession string `json:"graduation_session"`
	GraduatedAt       string `json:"graduated_at"`
}

// ListGraduatedStudents returns every graduated student (optionally
// filtered by a search term against name/reg number), for the dedicated
// Graduated Students admin page. Graduated students never appear in normal
// active-class listings.
func (h *PromotionHandler) ListGraduatedStudents(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("q"))

	query := `
		SELECT s.id, s.full_name, s.reg_number, COALESCE(s.gender, ''), s.class,
		       COALESCE(a.name, ''), COALESCE(s.graduated_at::text, '')
		FROM students s
		LEFT JOIN academic_sessions a ON a.id = s.graduation_session_id
		WHERE s.status = 'graduated'
	`
	args := []interface{}{}
	if search != "" {
		query += " AND (s.full_name ILIKE $1 OR s.reg_number ILIKE $1)"
		args = append(args, "%"+search+"%")
	}
	query += " ORDER BY s.graduated_at DESC NULLS LAST, s.full_name"

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch graduated students")
		return
	}
	defer rows.Close()

	students := make([]graduatedStudent, 0)
	for rows.Next() {
		var s graduatedStudent
		if err := rows.Scan(&s.ID, &s.FullName, &s.RegNumber, &s.Gender, &s.LastClass, &s.GraduationSession, &s.GraduatedAt); err != nil {
			log.Printf("Error scanning graduated student: %v", err)
			continue
		}
		students = append(students, s)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(students)
}

// StudentAcademicHistory returns a student's full promotion/graduation
// history plus their published results, for admin review of a graduated
// (or active) student's academic record.
func (h *PromotionHandler) StudentAcademicHistory(w http.ResponseWriter, r *http.Request) {
	studentID := r.URL.Query().Get("student_id")
	if studentID == "" {
		writeJSONError(w, http.StatusBadRequest, "Student ID is required")
		return
	}

	var student models.Student
	if err := h.DB.QueryRow(
		"SELECT id, full_name, reg_number, class, status, COALESCE(gender, ''), created_at FROM students WHERE id = $1",
		studentID,
	).Scan(&student.ID, &student.FullName, &student.RegNumber, &student.Class, &student.Status, &student.Gender, &student.CreatedAt); err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}

	historyRows, err := h.DB.Query(`
		SELECT ph.id, ph.previous_class, COALESCE(ph.new_class, ''), a.name, ph.promoted_at, ph.status
		FROM promotion_history ph
		JOIN academic_sessions a ON a.id = ph.academic_session_id
		WHERE ph.student_id = $1
		ORDER BY ph.promoted_at DESC
	`, studentID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch promotion history")
		return
	}
	defer historyRows.Close()

	type historyEntry struct {
		ID            int    `json:"id"`
		PreviousClass string `json:"previous_class"`
		NewClass      string `json:"new_class"`
		Session       string `json:"session"`
		PromotedAt    string `json:"promoted_at"`
		Status        string `json:"status"`
	}
	history := make([]historyEntry, 0)
	for historyRows.Next() {
		var e historyEntry
		var promotedAt time.Time
		if err := historyRows.Scan(&e.ID, &e.PreviousClass, &e.NewClass, &e.Session, &promotedAt, &e.Status); err != nil {
			continue
		}
		e.PromotedAt = promotedAt.Format("January 2, 2006")
		history = append(history, e)
	}

	results, _ := services.NewResultService(h.DB).GetStudentResults(student.ID)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"student": student,
		"history": history,
		"results": results,
	})
}
