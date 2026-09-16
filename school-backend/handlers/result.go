package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"school-backend/middleware"
	"school-backend/models"
	"school-backend/services"
	"strconv"

	"github.com/gorilla/mux"
)

type ResultHandler struct {
	DB                  *sql.DB
	ResultService       *services.ResultService
	NotificationService *services.NotificationService
}

// NewResultHandler creates a new result handler instance
func NewResultHandler(db *sql.DB) *ResultHandler {
	return &ResultHandler{
		DB:                  db,
		ResultService:       services.NewResultService(db),
		NotificationService: services.NewNotificationService(db),
	}
}

// GetAcademicSessions returns all available academic sessions
func (h *ResultHandler) GetAcademicSessions(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query("SELECT id, name, status FROM academic_sessions ORDER BY name DESC")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch sessions")
		return
	}
	defer rows.Close()

	var sessions []models.AcademicSession
	for rows.Next() {
		var s models.AcademicSession
		if err := rows.Scan(&s.ID, &s.Name, &s.Status); err != nil {
			log.Printf("Error scanning session: %v", err)
			continue
		}
		sessions = append(sessions, s)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(sessions)
}

// GetTerms returns all terms for a given session
func (h *ResultHandler) GetTerms(w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		writeJSONError(w, http.StatusBadRequest, "Session ID is required")
		return
	}

	rows, err := h.DB.Query("SELECT id, name, status FROM terms WHERE session_id = $1 ORDER BY id", sessionID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch terms")
		return
	}
	defer rows.Close()

	var terms []models.Term
	for rows.Next() {
		var t models.Term
		if err := rows.Scan(&t.ID, &t.Name, &t.Status); err != nil {
			log.Printf("Error scanning term: %v", err)
			continue
		}
		terms = append(terms, t)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(terms)
}

// GetClasses returns all official classes
func (h *ResultHandler) GetClasses(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query("SELECT id, name FROM classes ORDER BY id")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch classes")
		return
	}
	defer rows.Close()

	var classes []models.Class
	for rows.Next() {
		var c models.Class
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			log.Printf("Error scanning class: %v", err)
			continue
		}
		classes = append(classes, c)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(classes)
}

// GetSubjectsForClass returns subjects assigned to a specific class
func (h *ResultHandler) GetSubjectsForClass(w http.ResponseWriter, r *http.Request) {
	classID := r.URL.Query().Get("class_id")
	if classID == "" {
		writeJSONError(w, http.StatusBadRequest, "Class ID is required")
		return
	}

	rows, err := h.DB.Query(`
		SELECT s.id, s.name
		FROM subjects s
		JOIN class_subjects cs ON s.id = cs.subject_id
		WHERE cs.class_id = $1
		ORDER BY s.name
	`, classID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch subjects")
		return
	}
	defer rows.Close()

	var subjects []models.Subject
	for rows.Next() {
		var s models.Subject
		if err := rows.Scan(&s.ID, &s.Name); err != nil {
			log.Printf("Error scanning subject: %v", err)
			continue
		}
		subjects = append(subjects, s)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(subjects)
}

// GetStudentsForClassAndSubject returns all students in a class for result entry
func (h *ResultHandler) GetStudentsForClassAndSubject(w http.ResponseWriter, r *http.Request) {
	className := r.URL.Query().Get("class")
	subjectID := r.URL.Query().Get("subject_id")
	sessionID := r.URL.Query().Get("session_id")
	termID := r.URL.Query().Get("term_id")

	if className == "" || subjectID == "" || sessionID == "" || termID == "" {
		writeJSONError(w, http.StatusBadRequest, "Class, subject, session, and term are required")
		return
	}

	// Get session and term names for the results table
	var sessionName, termName string
	if err := h.DB.QueryRow("SELECT name FROM academic_sessions WHERE id = $1", sessionID).Scan(&sessionName); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid session")
		return
	}
	if err := h.DB.QueryRow("SELECT name FROM terms WHERE id = $1", termID).Scan(&termName); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid term")
		return
	}

	// Get subject name
	var subjectName string
	if err := h.DB.QueryRow("SELECT name FROM subjects WHERE id = $1", subjectID).Scan(&subjectName); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid subject")
		return
	}

	// Get all students in the class.
	//
	// The roster filters on status, not is_active. status is the documented
	// source of truth for the student lifecycle (migration 009, and every
	// other class query in the codebase reads it); is_active is the older
	// boolean kept alongside it. Filtering on the boolean here meant the
	// result-entry roster could list a different set of students than the
	// class page and the promotion preview, which both read status.
	query := `
		SELECT s.id, s.full_name, s.reg_number, s.email,
		       COALESCE(s.avatar_path, ''),
		       COALESCE(r.ca_score, 0), COALESCE(r.exam_score, 0),
		       COALESCE(r.total_score, 0), COALESCE(r.grade, ''), COALESCE(r.remark, '')
		FROM students s
		LEFT JOIN results r ON s.id = r.student_id
		  AND r.subject = $1 AND r.class = $2 AND r.session = $3 AND r.term = $4
		WHERE s.class = $2 AND s.status = 'active'
		ORDER BY s.full_name
	`

	rows, err := h.DB.Query(query, subjectName, className, sessionName, termName)
	if err != nil {
		log.Printf("Error querying students: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch students")
		return
	}
	defer rows.Close()

	type StudentResult struct {
		ID         int     `json:"id"`
		Name       string  `json:"name"`
		RegNumber  string  `json:"reg_number"`
		Email      string  `json:"email"`
		AvatarPath string  `json:"avatar_path"`
		CAScore    float64 `json:"ca_score"`
		ExamScore  float64 `json:"exam_score"`
		TotalScore float64 `json:"total_score"`
		Grade      string  `json:"grade"`
		Remark     string  `json:"remark"`
	}

	var students []StudentResult
	for rows.Next() {
		var s StudentResult
		if err := rows.Scan(&s.ID, &s.Name, &s.RegNumber, &s.Email, &s.AvatarPath, &s.CAScore, &s.ExamScore, &s.TotalScore, &s.Grade, &s.Remark); err != nil {
			log.Printf("Error scanning student: %v", err)
			continue
		}
		students = append(students, s)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(students)
}

// SaveSubjectResults saves or updates result entries for all students in a subject
func (h *ResultHandler) SaveSubjectResults(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req struct {
		ClassID   int `json:"class_id"`
		SessionID int `json:"session_id"`
		TermID    int `json:"term_id"`
		SubjectID int `json:"subject_id"`
		Results   []struct {
			StudentID int     `json:"student_id"`
			CAScore   float64 `json:"ca_score"`
			ExamScore float64 `json:"exam_score"`
		} `json:"results"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.ClassID == 0 || req.SessionID == 0 || req.TermID == 0 || req.SubjectID == 0 || len(req.Results) == 0 {
		writeJSONError(w, http.StatusBadRequest, "All fields are required")
		return
	}

	// Get class, session, term, and subject names
	var className, sessionName, termName, subjectName string
	if err := h.DB.QueryRow("SELECT name FROM classes WHERE id = $1", req.ClassID).Scan(&className); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid class")
		return
	}
	if err := h.DB.QueryRow("SELECT name FROM academic_sessions WHERE id = $1", req.SessionID).Scan(&sessionName); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid session")
		return
	}
	if err := h.DB.QueryRow("SELECT name FROM terms WHERE id = $1", req.TermID).Scan(&termName); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid term")
		return
	}
	if err := h.DB.QueryRow("SELECT name FROM subjects WHERE id = $1", req.SubjectID).Scan(&subjectName); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid subject")
		return
	}

	// Start transaction
	tx, err := h.DB.Begin()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Database error")
		return
	}
	defer tx.Rollback()

	savedCount := 0
	for _, result := range req.Results {
		// Validate score ranges before writing any result.
		if result.CAScore < 0 || result.CAScore > 30 || result.ExamScore < 0 || result.ExamScore > 70 {
			writeJSONError(w, http.StatusBadRequest, "CA scores must be between 0 and 30 and exam scores between 0 and 70")
			return
		}

		// Get student details
		var studentRegNumber string
		if err := tx.QueryRow("SELECT reg_number FROM students WHERE id = $1", result.StudentID).Scan(&studentRegNumber); err != nil {
			log.Printf("Student %d not found", result.StudentID)
			continue
		}

		// Calculate totals
		totalScore := h.ResultService.CalculateTotal(result.CAScore, result.ExamScore)
		grade := h.ResultService.CalculateGrade(totalScore)
		remark := h.ResultService.CalculateRemark(grade)

		// Insert or update result
		_, err := tx.Exec(`
			INSERT INTO results
			(student_id, student_reg_number, subject, ca_score, exam_score, total_score, grade, remark, term, session, class, created_at, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NOW(), $12, NOW())
			ON CONFLICT (student_id, subject, session, term) DO UPDATE SET
			ca_score = EXCLUDED.ca_score,
			exam_score = EXCLUDED.exam_score,
			total_score = EXCLUDED.total_score,
			grade = EXCLUDED.grade,
			remark = EXCLUDED.remark,
			class = EXCLUDED.class,
			updated_by = EXCLUDED.updated_by,
			updated_at = NOW()
		`, result.StudentID, studentRegNumber, subjectName, result.CAScore, result.ExamScore, totalScore, grade, remark, termName, sessionName, className, userID)

		if err != nil {
			log.Printf("Error saving result for student %d: %v", result.StudentID, err)
			continue
		}

		savedCount++
	}

	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to save results")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": fmt.Sprintf("Saved results for %d students", savedCount),
		"count":   savedCount,
	})
}

// CompileResults validates and compiles results for a class
func (h *ResultHandler) CompileResults(w http.ResponseWriter, r *http.Request) {
	classID := r.URL.Query().Get("class_id")
	sessionID := r.URL.Query().Get("session_id")
	termID := r.URL.Query().Get("term_id")

	if classID == "" || sessionID == "" || termID == "" {
		writeJSONError(w, http.StatusBadRequest, "Class, session, and term are required")
		return
	}

	classIDInt, _ := strconv.Atoi(classID)
	sessionIDInt, _ := strconv.Atoi(sessionID)
	termIDInt, _ := strconv.Atoi(termID)

	// Validate completion
	complete, missingCount, missingSubjects, err := h.ResultService.ValidateResultCompletion(classIDInt, sessionIDInt, termIDInt)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Validation error: "+err.Error())
		return
	}

	// Get class and session details
	var className, sessionName, termName string
	h.DB.QueryRow("SELECT name FROM classes WHERE id = $1", classIDInt).Scan(&className)
	h.DB.QueryRow("SELECT name FROM academic_sessions WHERE id = $1", sessionIDInt).Scan(&sessionName)
	h.DB.QueryRow("SELECT name FROM terms WHERE id = $1", termIDInt).Scan(&termName)

	// Get student count. Must use the same filter as the roster above, or a
	// class can never be "complete": the roster would return N students while
	// the count expected a different number.
	var studentCount int
	h.DB.QueryRow("SELECT COUNT(*) FROM students WHERE class = $1 AND status = 'active'", className).Scan(&studentCount)

	if complete {
		// Calculate averages and positions
		averages, err := h.ResultService.CalculateAverages(classIDInt, sessionIDInt, termIDInt)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Error calculating averages")
			return
		}

		positions, err := h.ResultService.CalculatePositions(classIDInt, sessionIDInt, termIDInt)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Error calculating positions")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"complete":        true,
			"missing_count":   0,
			"students_total":  studentCount,
			"class":           className,
			"session":         sessionName,
			"term":            termName,
			"averages_ready":  true,
			"positions_ready": true,
			"averages":        averages,
			"positions":       positions,
		})
	} else {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"complete":         false,
			"missing_count":    missingCount,
			"missing_subjects": missingSubjects,
			"students_total":   studentCount,
			"class":            className,
			"session":          sessionName,
			"term":             termName,
		})
	}
}

// PublishResults publishes compiled results for a class
func (h *ResultHandler) PublishResults(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req struct {
		ClassID   int `json:"class_id"`
		SessionID int `json:"session_id"`
		TermID    int `json:"term_id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.ClassID == 0 || req.SessionID == 0 || req.TermID == 0 {
		writeJSONError(w, http.StatusBadRequest, "All fields are required")
		return
	}

	// Publish results
	if err := h.ResultService.PublishResults(req.ClassID, req.SessionID, req.TermID, userID); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Send notifications to students and parents
	if err := h.NotificationService.NotifyResultPublication(req.ClassID, req.SessionID, req.TermID); err != nil {
		log.Printf("Warning: Failed to send notifications: %v", err)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Results published successfully",
	})
}

// GetStudentResults retrieves all published results for a student
func (h *ResultHandler) GetStudentResults(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	// Verify student exists and belongs to this user
	var studentID int
	if err := h.DB.QueryRow("SELECT id FROM students WHERE id = $1", userID).Scan(&studentID); err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}

	results, err := h.ResultService.GetStudentResults(studentID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to retrieve results")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(results)
}

// GetParentChildResults retrieves results for a specific child (parent view)
func (h *ResultHandler) GetParentChildResults(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	childID := r.URL.Query().Get("child_id")
	if childID == "" {
		writeJSONError(w, http.StatusBadRequest, "Child ID is required")
		return
	}

	childIDInt, err := strconv.Atoi(childID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid child ID")
		return
	}

	// Verify parent-child relationship
	var count int
	if err := h.DB.QueryRow(
		"SELECT COUNT(*) FROM parent_children WHERE parent_id = $1 AND student_id = $2",
		userID, childIDInt,
	).Scan(&count); err != nil || count == 0 {
		writeJSONError(w, http.StatusForbidden, "Unauthorized access to this child's results")
		return
	}

	results, err := h.ResultService.GetStudentResults(childIDInt)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to retrieve results")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(results)
}

// DeleteResult permanently removes a single result row, but ONLY for the main
// admin. This is the one result action admin staff must never perform, so the
// rule is enforced here on the backend -- not by hiding a button. Before
// deleting, it copies the result's values into the result_deletions audit
// table so the school always has a durable record of who deleted what (that
// table has no foreign key back to results precisely so this record survives
// the delete).
func (h *ResultHandler) DeleteResult(w http.ResponseWriter, r *http.Request) {
	// The route is already wrapped in RequireRole("admin"), but we re-check the
	// role from the verified token here too. Defence in depth: a future change
	// to the route wiring can't silently open deletion up to staff.
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can delete results")
		return
	}
	adminID, _ := middleware.UserIDFromContext(r)

	// The result ID comes from the URL, e.g. DELETE /result/123. It must be a
	// positive integer; anything else is a bad request, not a 404.
	idStr := mux.Vars(r)["id"]
	resultID, err := strconv.Atoi(idStr)
	if err != nil || resultID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid result ID")
		return
	}

	// Do the snapshot-then-delete inside one transaction so we can never end up
	// with an audit row for a delete that didn't happen, or a delete with no
	// audit row.
	tx, err := h.DB.Begin()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Database error")
		return
	}
	defer tx.Rollback()

	// Read the row we're about to delete so its values can be preserved.
	var (
		studentID                                int
		regNumber, subject, class, session, term string
		caScore, examScore, totalScore           float64
		wasPublished                             bool
	)
	err = tx.QueryRow(`
		SELECT student_id, student_reg_number, subject, class, session, term,
		       ca_score, exam_score, total_score, is_published
		FROM results WHERE id = $1`, resultID,
	).Scan(&studentID, &regNumber, &subject, &class, &session, &term,
		&caScore, &examScore, &totalScore, &wasPublished)
	if err == sql.ErrNoRows {
		writeJSONError(w, http.StatusNotFound, "Result not found")
		return
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to load result")
		return
	}

	// Write the durable audit record first.
	if _, err := tx.Exec(`
		INSERT INTO result_deletions
		(result_id, student_id, student_reg_number, subject, class, session, term,
		 ca_score, exam_score, total_score, was_published, deleted_by, deleted_by_role)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		resultID, studentID, regNumber, subject, class, session, term,
		caScore, examScore, totalScore, wasPublished, adminID, role,
	); err != nil {
		log.Printf("Failed to record result deletion audit for result %d: %v", resultID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to record deletion")
		return
	}

	// Now delete the actual result.
	if _, err := tx.Exec("DELETE FROM results WHERE id = $1", resultID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to delete result")
		return
	}

	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to delete result")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Result deleted",
		"id":      resultID,
	})
}
