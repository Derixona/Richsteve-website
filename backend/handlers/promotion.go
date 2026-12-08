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
	"sort"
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
			writeRowsError(w, "class roster", err)
			return
		}
		students = append(students, s)
	}
	if err := rows.Err(); err != nil {
		writeRowsError(w, "class roster", err)
		return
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
	actor, ok := middleware.UserIDFromContext(r)
	if !ok || !middleware.IsAdminOrAdminStaff(r) {
		writeJSONError(w, 403, "School office access required")
		return
	}
	var req struct {
		StudentIDs        []int  `json:"student_ids"`
		AcademicSessionID int    `json:"academic_session_id"`
		ExpectedClass     string `json:"expected_class"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req) != nil || len(req.StudentIDs) == 0 || len(req.StudentIDs) > 500 || strings.TrimSpace(req.ExpectedClass) == "" || req.AcademicSessionID <= 0 {
		writeJSONError(w, 400, "Select students, the source class and destination session. Refresh the promotion preview before retrying.")
		return
	}
	ids := []int{}
	seen := map[int]bool{}
	for _, id := range req.StudentIDs {
		if id <= 0 {
			writeJSONError(w, 400, "Invalid student ID")
			return
		}
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	sort.Ints(ids)
	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSONError(w, 500, "Promotion unavailable")
		return
	}
	defer tx.Rollback()
	var destination string
	if err = tx.QueryRow(`SELECT name FROM academic_sessions WHERE id=$1 FOR SHARE`, req.AcademicSessionID).Scan(&destination); err != nil {
		writeJSONError(w, 400, "Invalid destination session")
		return
	}
	promoted := 0
	skipped := []string{}
	for _, id := range ids {
		var class, name, oldSession, status string
		err = tx.QueryRow(`SELECT class,full_name,session,status FROM students WHERE id=$1 FOR UPDATE`, id).Scan(&class, &name, &oldSession, &status)
		if err == sql.ErrNoRows {
			skipped = append(skipped, fmt.Sprintf("student #%d (not found)", id))
			continue
		}
		if err != nil {
			writeJSONError(w, 500, "Promotion failed; no changes saved")
			return
		}
		var done bool
		if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM promotion_operations WHERE student_id=$1 AND destination_session_id=$2)`, id, req.AcademicSessionID).Scan(&done); err != nil {
			writeJSONError(w, 500, "Promotion history unavailable")
			return
		}
		if done {
			skipped = append(skipped, name+" (already processed for this destination session)")
			continue
		}
		if status != "active" {
			skipped = append(skipped, name+" (not active)")
			continue
		}
		if class != req.ExpectedClass {
			writeJSONError(w, 409, "A selected student's class changed. Refresh the preview; no changes saved.")
			return
		}
		if oldSession == destination {
			writeJSONError(w, 409, "Choose a destination session different from the student's current session; no changes saved.")
			return
		}
		next, eligible := models.PromotionPath[class]
		if !eligible {
			writeJSONError(w, 409, "This class has no next class; use graduation instead. No changes saved.")
			return
		}
		var exists bool
		if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM classes WHERE name=$1)`, next).Scan(&exists); err != nil || !exists {
			writeJSONError(w, 409, "Configure the destination class before promotion")
			return
		}
		if _, err = tx.Exec(`INSERT INTO promotion_operations(student_id,destination_session_id,previous_class,new_class,actor_id) VALUES($1,$2,$3,$4,$5)`, id, req.AcademicSessionID, class, next, actor); err != nil {
			writeJSONError(w, 409, "Promotion changed elsewhere. Refresh and check before retrying.")
			return
		}
		if _, err = tx.Exec(`UPDATE students SET class=$1,session=$2 WHERE id=$3`, next, destination, id); err != nil {
			writeJSONError(w, 500, "Promotion failed; no changes saved")
			return
		}
		if _, err = tx.Exec(`INSERT INTO promotion_history(student_id,previous_class,new_class,academic_session_id,promoted_by,status) VALUES($1,$2,$3,$4,$5,'promoted')`, id, class, next, req.AcademicSessionID, actor); err != nil {
			writeJSONError(w, 500, "Promotion history could not be saved; no changes saved")
			return
		}
		promoted++
	}
	if err = tx.Commit(); err != nil {
		writeJSONError(w, 409, "Promotion not confirmed. Refresh and check before retrying.")
		return
	}
	workflowJSON(w, map[string]interface{}{"message": fmt.Sprintf("Promoted %d student(s)", promoted), "promoted_count": promoted, "skipped": skipped})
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
			writeAcademicLookupError(w, err, "graduate students: active session lookup")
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

// graduatedStudent is a row returned by ListGraduatedStudents. It covers both
// graduates and students who left for another reason, so the archive page can
// list them side by side without a second endpoint.
type graduatedStudent struct {
	ID                int    `json:"id"`
	FullName          string `json:"full_name"`
	RegNumber         string `json:"reg_number"`
	Gender            string `json:"gender"`
	LastClass         string `json:"last_class"`
	GraduationSession string `json:"graduation_session"`
	GraduatedAt       string `json:"graduated_at"`
	Status            string `json:"status"`
	StatusLabel       string `json:"status_label"`
	DepartedAt        string `json:"departed_at"`
	DepartureReason   string `json:"departure_reason"`
}

// ListGraduatedStudents returns archived students for the Graduated Students
// admin page: graduates by default, or -- with ?status=left / ?status=all --
// the students who transferred or otherwise left. An optional ?q= filters on
// name or registration number.
//
// The default is unchanged ('graduated' only) so existing callers keep the
// behaviour they had; the extra statuses are opt-in.
func (h *PromotionHandler) ListGraduatedStudents(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("q"))

	// Departed students are those recorded through RecordStudentDeparture.
	// 'graduated' is deliberately a separate bucket: leaving the school is not
	// the same as completing it.
	var statusFilter string
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status"))) {
	case "left", "departed":
		statusFilter = "s.status IN ('transferred', 'inactive')"
	case "all":
		statusFilter = "s.status IN ('graduated', 'transferred', 'inactive')"
	default:
		statusFilter = "s.status = 'graduated'"
	}

	query := `
		SELECT s.id, s.full_name, s.reg_number, COALESCE(s.gender, ''), s.class,
		       COALESCE(a.name, ''), s.graduated_at, s.status,
		       s.departed_at, COALESCE(s.departure_reason, '')
		FROM students s
		LEFT JOIN academic_sessions a ON a.id = s.graduation_session_id
		WHERE ` + statusFilter
	args := []interface{}{}
	if search != "" {
		query += " AND (s.full_name ILIKE $1 OR s.reg_number ILIKE $1)"
		args = append(args, "%"+search+"%")
	}
	// Most recent departure first, whichever kind it was.
	query += " ORDER BY COALESCE(s.graduated_at, s.departed_at) DESC NULLS LAST, s.full_name"

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		log.Printf("archived student list failed: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch graduated students")
		return
	}
	defer rows.Close()

	students := make([]graduatedStudent, 0)
	for rows.Next() {
		var (
			s           graduatedStudent
			graduatedAt sql.NullTime
			departedAt  sql.NullTime
			reason      string
		)
		if err := rows.Scan(&s.ID, &s.FullName, &s.RegNumber, &s.Gender, &s.LastClass,
			&s.GraduationSession, &graduatedAt, &s.Status, &departedAt, &reason); err != nil {
			writeRowsError(w, "graduated students", err)
			return
		}
		s.StatusLabel = models.StudentStatusLabel(s.Status)
		s.GraduatedAt = historyDate(graduatedAt)
		s.DepartedAt = historyDate(departedAt)
		if reason != "" {
			s.DepartureReason = models.DepartureReasonLabel(reason)
		}
		students = append(students, s)
	}
	if err := rows.Err(); err != nil {
		writeRowsError(w, "graduated students", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(students)
}

// RecordStudentDeparture archives a student who is leaving the school without
// graduating -- a transfer, a withdrawal, a relocation, or another approved
// reason -- capturing when they left, why, and the staff note explaining it.
//
// It deliberately never sets status = 'graduated': graduation is a separate
// academic outcome recorded by GraduateStudents, and classifying a student who
// transferred out as a graduate would misstate their record. The student row
// itself is preserved (never deleted) so results and history survive.
func (h *PromotionHandler) RecordStudentDeparture(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req struct {
		StudentID  int    `json:"student_id"`
		Reason     string `json:"reason"`
		Notes      string `json:"notes"`
		DepartedAt string `json:"departed_at"` // optional YYYY-MM-DD; defaults to today
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.StudentID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "A student must be selected")
		return
	}

	reason := strings.ToLower(strings.TrimSpace(req.Reason))
	if _, valid := models.DepartureReasons[reason]; !valid {
		writeJSONError(w, http.StatusBadRequest, "Choose an approved departure reason")
		return
	}
	notes := strings.TrimSpace(req.Notes)
	// "Other" is meaningless without an explanation, so the note is required
	// there and optional everywhere else.
	if reason == "other" && notes == "" {
		writeJSONError(w, http.StatusBadRequest, "Please add a note explaining the reason")
		return
	}

	departedAt := time.Now()
	if raw := strings.TrimSpace(req.DepartedAt); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "Departure date must be a valid date")
			return
		}
		if parsed.After(time.Now().AddDate(0, 0, 1)) {
			writeJSONError(w, http.StatusBadRequest, "Departure date cannot be in the future")
			return
		}
		departedAt = parsed
	}

	var currentClass, fullName, currentStatus string
	if err := h.DB.QueryRow(
		"SELECT class, full_name, status FROM students WHERE id = $1",
		req.StudentID,
	).Scan(&currentClass, &fullName, &currentStatus); err != nil {
		if err != sql.ErrNoRows {
			log.Printf("departure lookup failed for student %d: %v", req.StudentID, err)
		}
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}
	if currentStatus == models.StudentStatusGraduated {
		writeJSONError(w, http.StatusBadRequest, fullName+" has already graduated. Graduation cannot be replaced with a departure record.")
		return
	}

	status := models.DepartureStatusForReason(reason)
	if _, err := h.DB.Exec(`
		UPDATE students
		SET status = $1, is_active = FALSE, departure_reason = $2,
		    departure_notes = NULLIF($3, ''), departed_at = $4
		WHERE id = $5
	`, status, reason, notes, departedAt, req.StudentID); err != nil {
		log.Printf("failed to record departure for student %d: %v", req.StudentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to save the departure record")
		return
	}

	// Mirror the change into promotion_history so the academic trail shows the
	// student leaving from their last class. The session is whichever one is
	// active; if none is configured the record still stands on the students
	// row, so a missing session is logged rather than failing the request.
	if sessionID, _, err := helpers.ActiveAcademicSession(h.DB); err == nil {
		if _, err := h.DB.Exec(
			"INSERT INTO promotion_history (student_id, previous_class, new_class, academic_session_id, promoted_by, status) VALUES ($1, $2, NULL, $3, $4, $5)",
			req.StudentID, currentClass, sessionID, userID, status,
		); err != nil {
			log.Printf("failed to record departure history for student %d: %v", req.StudentID, err)
		}
	} else {
		log.Printf("no active academic session while recording departure for student %d: %v", req.StudentID, err)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":      fullName + " has been recorded as " + strings.ToLower(models.StudentStatusLabel(status)) + ".",
		"student_id":   req.StudentID,
		"status":       status,
		"status_label": models.StudentStatusLabel(status),
		"reason":       models.DepartureReasonLabel(reason),
		"departed_at":  departedAt.Format("January 2, 2006"),
	})
}

// DepartureReasonOptions lists the approved departure reasons so the admin UI
// builds its dropdown from the same source the server validates against,
// instead of a hard-coded copy that can drift.
func (h *PromotionHandler) DepartureReasonOptions(w http.ResponseWriter, r *http.Request) {
	type option struct {
		Value string `json:"value"`
		Label string `json:"label"`
	}
	// Fixed order: map iteration order is random, and a dropdown that
	// reshuffles on every load is disorienting.
	order := []string{"transfer", "withdrawal", "relocation", "other"}
	options := make([]option, 0, len(order))
	for _, value := range order {
		options = append(options, option{Value: value, Label: models.DepartureReasons[value]})
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(options)
}

// historyProfile is the student half of the academic-history payload. It is a
// purpose-built struct rather than models.Student because the history modal
// needs the departure columns (migration 013) and the resolved graduation
// session name, and must never carry the password hash or login fields.
type historyProfile struct {
	ID                   int    `json:"id"`
	FullName             string `json:"full_name"`
	RegNumber            string `json:"reg_number"`
	Class                string `json:"class"`
	Gender               string `json:"gender"`
	Email                string `json:"email"`
	PhoneNumber          string `json:"phone_number"`
	Status               string `json:"status"`
	StatusLabel          string `json:"status_label"`
	AvatarPath           string `json:"avatar_path"`
	RegisteredAt         string `json:"registered_at"`
	GraduatedAt          string `json:"graduated_at"`
	GraduationSession    string `json:"graduation_session"`
	DepartedAt           string `json:"departed_at"`
	DepartureReason      string `json:"departure_reason"`
	DepartureNotes       string `json:"departure_notes"`
	GuardianName         string `json:"guardian_name"`
	GuardianEmail        string `json:"guardian_email"`
	GuardianPhone        string `json:"guardian_phone"`
	GuardianRelationship string `json:"guardian_relationship"`
	Session              string `json:"session"`
	// AcademicResultOnFile says whether the office can open a document, without
	// handing the stored path to the page.
	AcademicResultOnFile bool `json:"academic_result_on_file"`
}

// historyParent is a guardian linked to the student through parent_children.
// Only contact details are exposed -- never the parent's credentials.
type historyParent struct {
	ID             int    `json:"id"`
	FullName       string `json:"full_name"`
	Email          string `json:"email"`
	PhoneNumber    string `json:"phone_number"`
	ChildRegNumber string `json:"child_reg_number"`
	LinkedAt       string `json:"linked_at"`
}

// historyEntry is one row of promotion_history.
type historyEntry struct {
	ID            int    `json:"id"`
	PreviousClass string `json:"previous_class"`
	NewClass      string `json:"new_class"`
	Session       string `json:"session"`
	PromotedAt    string `json:"promoted_at"`
	Status        string `json:"status"`
}

// historyDate formats a nullable timestamp the way the rest of the dashboard
// shows dates, and returns "" when the column is NULL so the frontend can show
// a dash instead of inventing a date.
func historyDate(t sql.NullTime) string {
	if !t.Valid {
		return ""
	}
	return t.Time.Format("January 2, 2006")
}

// StudentAcademicHistory returns everything the admin "View History" modal
// shows for a student: their profile and departure record, their linked
// parents' contact details, their full promotion/graduation trail, and their
// published results. Every field comes from the database -- a student with no
// departure record simply returns empty strings for those fields.
func (h *PromotionHandler) StudentAcademicHistory(w http.ResponseWriter, r *http.Request) {
	studentID, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("student_id")))
	if err != nil || studentID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "A valid student ID is required")
		return
	}

	var (
		student     historyProfile
		registered  time.Time
		graduatedAt sql.NullTime
		departedAt  sql.NullTime
		reason      string
	)
	// One round trip: the graduation session name is joined in rather than
	// fetched separately, because Neon round trips dominate this request.
	if err := h.DB.QueryRow(`
		SELECT s.id, s.full_name, s.reg_number, s.class, COALESCE(s.gender, ''), s.status,
		       COALESCE(s.email, ''), COALESCE(s.phone_number, ''),
		       COALESCE(s.avatar_path, ''), s.created_at,
		       s.graduated_at, COALESCE(a.name, ''),
		       s.departed_at, COALESCE(s.departure_reason, ''), COALESCE(s.departure_notes, ''),
		       COALESCE(s.guardian_name, ''), COALESCE(s.guardian_email, ''),
		       COALESCE(s.guardian_phone, ''), COALESCE(s.guardian_relationship, ''), COALESCE(s.academic_result_path, '') <> '',
		       COALESCE(s.session, '')
		FROM students s
		LEFT JOIN academic_sessions a ON a.id = s.graduation_session_id
		WHERE s.id = $1
	`, studentID).Scan(
		&student.ID, &student.FullName, &student.RegNumber, &student.Class, &student.Gender, &student.Status,
		&student.Email, &student.PhoneNumber,
		&student.AvatarPath, &registered,
		&graduatedAt, &student.GraduationSession,
		&departedAt, &reason, &student.DepartureNotes,
		&student.GuardianName, &student.GuardianEmail,
		&student.GuardianPhone, &student.GuardianRelationship, &student.AcademicResultOnFile,
		&student.Session,
	); err != nil {
		if err != sql.ErrNoRows {
			log.Printf("student history lookup failed for %d: %v", studentID, err)
		}
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}

	student.StatusLabel = models.StudentStatusLabel(student.Status)
	student.RegisteredAt = registered.Format("January 2, 2006")
	student.GraduatedAt = historyDate(graduatedAt)
	student.DepartedAt = historyDate(departedAt)
	if reason != "" {
		student.DepartureReason = models.DepartureReasonLabel(reason)
	}
	if student.AvatarPath == "" {
		student.AvatarPath = defaultAvatar
	}

	// Linked guardians. A student may have none (not every student has a
	// registered parent account), which is shown as such rather than faked.
	parents := make([]historyParent, 0)
	parentRows, err := h.DB.Query(`
		SELECT p.id, p.full_name, COALESCE(p.email, ''), COALESCE(p.phone_number, ''),
		       COALESCE(p.child_reg_number, ''), pc.created_at
		FROM parent_children pc
		JOIN parents p ON p.id = pc.parent_id
		WHERE pc.student_id = $1
		ORDER BY p.full_name
	`, studentID)
	if err != nil {
		log.Printf("parent lookup failed for student %d: %v", studentID, err)
	} else {
		defer parentRows.Close()
		for parentRows.Next() {
			var p historyParent
			var linkedAt time.Time
			if err := parentRows.Scan(&p.ID, &p.FullName, &p.Email, &p.PhoneNumber, &p.ChildRegNumber, &linkedAt); err != nil {
				log.Printf("scanning parent for student %d: %v", studentID, err)
				continue
			}
			p.LinkedAt = linkedAt.Format("January 2, 2006")
			parents = append(parents, p)
		}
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

	// Result marks belong exclusively to the Results workspace, not student
	// details. Historical marks and stored admission files are not deleted.
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"student": student,
		"parents": parents,
		"history": history,
	})
}
