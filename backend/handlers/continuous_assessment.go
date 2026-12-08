package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"school-backend/helpers"
	"school-backend/services"
)

type ContinuousAssessmentHandler struct {
	DB            *sql.DB
	ResultService *services.ResultService
}

func NewContinuousAssessmentHandler(db *sql.DB) *ContinuousAssessmentHandler {
	return &ContinuousAssessmentHandler{
		DB:            db,
		ResultService: services.NewResultService(db),
	}
}

// GetCAClasses returns all configured classes for browsing in the CA portal.
func (h *ContinuousAssessmentHandler) GetCAClasses(w http.ResponseWriter, r *http.Request) {
	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "Only authenticated teachers can access Continuous Assessment")
		return
	}

	// Only classes this teacher actually works in are listed: their own
	// class as class teacher, or a class they hold a subject assignment in.
	// Listing every class (with student counts) to any signed-in teacher
	// disclosed the school's structure to teachers with no assignment there.
	rows, err := h.DB.Query(`
		SELECT c.id, c.name, COUNT(s.id) FILTER (WHERE s.status = 'active') AS student_count,
		       EXISTS(SELECT 1 FROM class_teacher_assignments cta WHERE cta.class_id = c.id AND cta.teacher_id = $1) AS is_my_class,
		       EXISTS(SELECT 1 FROM teacher_assignments ta WHERE ta.class_id = c.id AND ta.teacher_id = $1) AS has_subject_assignment
		FROM classes c
		LEFT JOIN students s ON s.class = c.name
		WHERE EXISTS(SELECT 1 FROM class_teacher_assignments cta WHERE cta.class_id = c.id AND cta.teacher_id = $1)
		   OR EXISTS(SELECT 1 FROM teacher_assignments ta WHERE ta.class_id = c.id AND ta.teacher_id = $1)
		GROUP BY c.id, c.name
		ORDER BY c.id
	`, teacherID)
	if err != nil {
		log.Printf("failed to query CA classes: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load classes")
		return
	}
	defer rows.Close()

	type caClassSummary struct {
		ID                   int    `json:"id"`
		Name                 string `json:"name"`
		StudentCount         int    `json:"student_count"`
		IsMyClass            bool   `json:"is_my_class"`
		HasSubjectAssignment bool   `json:"has_subject_assignment"`
	}

	classes := make([]caClassSummary, 0)
	for rows.Next() {
		var c caClassSummary
		if err := rows.Scan(&c.ID, &c.Name, &c.StudentCount, &c.IsMyClass, &c.HasSubjectAssignment); err != nil {
			log.Printf("failed to scan CA class summary: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to load classes")
			return
		}
		classes = append(classes, c)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(classes)
}

// GetCAClassStudents returns all active students in the selected class for CA entry.
func (h *ContinuousAssessmentHandler) GetCAClassStudents(w http.ResponseWriter, r *http.Request) {
	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "Only an authenticated teacher can view CA class students")
		return
	}

	classIDStr := r.URL.Query().Get("class_id")
	classID, err := strconv.Atoi(classIDStr)
	if err != nil || classID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "A valid class ID is required")
		return
	}

	var className string
	if err := h.DB.QueryRow("SELECT name FROM classes WHERE id = $1", classID).Scan(&className); err != nil {
		writeJSONError(w, http.StatusNotFound, "Class not found")
		return
	}

	// A teacher may only list students of a class they work in (class teacher
	// of it, or a subject assignment in it). Without this check any teacher
	// could enumerate any class's roster by changing class_id (IDOR).
	mayAccess, err := teacherMayAccessClass(h.DB, teacherID, classID)
	if err != nil {
		log.Printf("failed to check class access for teacher %d class %d: %v", teacherID, classID, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not verify your class assignment")
		return
	}
	if !mayAccess {
		writeJSONError(w, http.StatusForbidden, "You are not assigned to this class")
		return
	}

	rows, err := h.DB.Query(`
		SELECT s.id, s.full_name, s.reg_number, COALESCE(s.gender, ''), s.class, s.status
		FROM students s
		WHERE s.class = $1 AND s.status = 'active'
		ORDER BY s.full_name
	`, className)
	if err != nil {
		log.Printf("failed to load students for class %s: %v", className, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load students")
		return
	}
	defer rows.Close()

	type studentListItem struct {
		ID        int    `json:"id"`
		FullName  string `json:"full_name"`
		RegNumber string `json:"reg_number"`
		Gender    string `json:"gender"`
		Class     string `json:"class"`
		Status    string `json:"status"`
	}

	students := make([]studentListItem, 0)
	for rows.Next() {
		var s studentListItem
		if err := rows.Scan(&s.ID, &s.FullName, &s.RegNumber, &s.Gender, &s.Class, &s.Status); err != nil {
			log.Printf("failed to scan student row: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to load students")
			return
		}
		students = append(students, s)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"class_id":   classID,
		"class_name": className,
		"students":   students,
		"count":      len(students),
	})
}

// StudentCASubject represents one subject line in the student CA entry form
type StudentCASubject struct {
	SubjectID   int     `json:"subject_id"`
	SubjectName string  `json:"subject_name"`
	CAScore     float64 `json:"ca_score"`
	ExamScore   float64 `json:"exam_score"`
	TotalScore  float64 `json:"total_score"`
	Grade       string  `json:"grade"`
	IsEditable  bool    `json:"is_editable"` // True ONLY if teacher is assigned to this subject/class
	HasScore    bool    `json:"has_score"`
	EnteredBy   string  `json:"entered_by"`
}

// GetStudentCAEntry loads the CA form for a student, marking editable subjects strictly according to teacher assignments
func (h *ContinuousAssessmentHandler) GetStudentCAEntry(w http.ResponseWriter, r *http.Request) {
	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "Only authenticated teachers can access the CA entry form")
		return
	}

	studentID, _ := strconv.Atoi(r.URL.Query().Get("student_id"))
	classID, _ := strconv.Atoi(r.URL.Query().Get("class_id"))

	if studentID <= 0 || classID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Student ID and Class ID are required")
		return
	}

	var studentName, regNumber, studentClass string
	if err := h.DB.QueryRow("SELECT full_name, reg_number, class FROM students WHERE id = $1 AND status = 'active'", studentID).Scan(&studentName, &regNumber, &studentClass); err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}

	// The teacher must work in this class (class teacher, or a subject
	// assignment in it), and the student must actually be in this class.
	// Without both, any teacher could open any student's CA form in any
	// class by changing the IDs -- the editable flags only hid the save
	// buttons, they did not stop the scores being read.
	var requestedClassName string
	if err := h.DB.QueryRow("SELECT name FROM classes WHERE id = $1", classID).Scan(&requestedClassName); err != nil {
		writeJSONError(w, http.StatusNotFound, "Class not found")
		return
	}
	mayAccess, err := teacherMayAccessClass(h.DB, teacherID, classID)
	if err != nil {
		log.Printf("failed to check class access for teacher %d class %d: %v", teacherID, classID, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not verify your class assignment")
		return
	}
	if !mayAccess {
		writeJSONError(w, http.StatusForbidden, "You are not assigned to this class")
		return
	}
	if studentClass != requestedClassName {
		writeJSONError(w, http.StatusBadRequest, "This student is not in the selected class")
		return
	}

	sessionID, sessionName, err := helpers.ActiveAcademicSession(h.DB)
	if err != nil || sessionID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "No active academic session found")
		return
	}
	termID, termName, err := helpers.ActiveTerm(h.DB, sessionID)
	if err != nil || termID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "No active academic term found")
		return
	}

	// Query configured subjects for this class
	rows, err := h.DB.Query(`
		SELECT s.id, s.name,
		       EXISTS(
		           SELECT 1 FROM teacher_assignments ta 
		           WHERE ta.teacher_id = $1 AND ta.class_id = $2 AND ta.subject_id = s.id
		       ) AS is_editable
		FROM subjects s
		JOIN class_subjects cs ON cs.subject_id = s.id
		WHERE cs.class_id = $2
		ORDER BY s.name
	`, teacherID, classID)
	if err != nil {
		log.Printf("failed to query class subjects: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load subjects")
		return
	}
	defer rows.Close()

	subjects := make([]StudentCASubject, 0)
	for rows.Next() {
		var sub StudentCASubject
		if err := rows.Scan(&sub.SubjectID, &sub.SubjectName, &sub.IsEditable); err != nil {
			log.Printf("failed to scan subject: %v", err)
			continue
		}

		// Look up existing result record if any
		var ca, exam, total sql.NullFloat64
		var grade, enteredBy sql.NullString
		_ = h.DB.QueryRow(`
			SELECT ca_score, exam_score, total_score, grade, entered_by
			FROM results
			WHERE student_id = $1 AND subject = $2 AND session = $3 AND term = $4
		`, studentID, sub.SubjectName, sessionName, termName).Scan(&ca, &exam, &total, &grade, &enteredBy)

		if ca.Valid {
			sub.CAScore = ca.Float64
			sub.HasScore = true
		}
		if exam.Valid {
			sub.ExamScore = exam.Float64
		}
		if total.Valid {
			sub.TotalScore = total.Float64
		}
		if grade.Valid {
			sub.Grade = grade.String
		}
		if enteredBy.Valid {
			sub.EnteredBy = enteredBy.String
		}

		subjects = append(subjects, sub)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"student_id":   studentID,
		"student_name": studentName,
		"reg_number":   regNumber,
		"class_id":     classID,
		"class_name":   studentClass,
		"session_id":   sessionID,
		"session_name": sessionName,
		"term_id":      termID,
		"term_name":    termName,
		"subjects":     subjects,
	})
}

// SaveCAScoreRequest payload for saving subject CA score
type SaveCAScoreRequest struct {
	StudentID int     `json:"student_id"`
	ClassID   int     `json:"class_id"`
	SubjectID int     `json:"subject_id"`
	CAScore   float64 `json:"ca_score"`
}

// SaveStudentCAScore saves CA scores with strict server-side subject assignment verification
func (h *ContinuousAssessmentHandler) SaveStudentCAScore(w http.ResponseWriter, r *http.Request) {
	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "Only an authenticated teacher may enter CA scores")
		return
	}

	var req SaveCAScoreRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.StudentID <= 0 || req.ClassID <= 0 || req.SubjectID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Student ID, Class ID, and Subject ID are required")
		return
	}

	// Validate score bounds: CA maximum is 30 in RCCU standard grading
	if req.CAScore < 0 || req.CAScore > 30 {
		writeJSONError(w, http.StatusBadRequest, "CA score must be between 0 and 30")
		return
	}

	// SERVER-SIDE SECURITY CHECK: Teacher MUST be assigned to this (class, subject) pair
	isAssigned, err := teacherTeachesSubject(h.DB, teacherID, req.ClassID, req.SubjectID)
	if err != nil {
		log.Printf("failed to check teacher assignment: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Could not verify teaching assignment")
		return
	}
	if !isAssigned {
		writeJSONError(w, http.StatusForbidden, "You are not assigned to enter CA scores for this class and subject")
		return
	}

	var subjectName string
	if err := h.DB.QueryRow("SELECT name FROM subjects WHERE id = $1", req.SubjectID).Scan(&subjectName); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Subject not found")
		return
	}

	var studentName, regNumber, className string
	if err := h.DB.QueryRow("SELECT full_name, reg_number, class FROM students WHERE id = $1", req.StudentID).Scan(&studentName, &regNumber, &className); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Student not found")
		return
	}

	// The student must be in the class the teacher is assigned to. The
	// assignment check above runs against req.ClassID, while the result row
	// is written under the student's own class -- without this match a
	// subject teacher assigned in one class could file CA scores for a
	// student in a completely different class.
	var assignedClassName string
	if err := h.DB.QueryRow("SELECT name FROM classes WHERE id = $1", req.ClassID).Scan(&assignedClassName); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Class not found")
		return
	}
	if className != assignedClassName {
		writeJSONError(w, http.StatusBadRequest, "This student is not in the selected class")
		return
	}

	sessionID, sessionName, err := helpers.ActiveAcademicSession(h.DB)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "No active academic session")
		return
	}
	_, termName, err := helpers.ActiveTerm(h.DB, sessionID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "No active academic term")
		return
	}

	var teacherName string
	_ = h.DB.QueryRow("SELECT full_name FROM teachers WHERE id = $1", teacherID).Scan(&teacherName)

	// Check if results are already published for this class
	var isPublished bool
	_ = h.DB.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM results
			WHERE class = $1 AND session = $2 AND term = $3 AND is_published = TRUE
		)
	`, className, sessionName, termName).Scan(&isPublished)
	if isPublished {
		writeJSONError(w, http.StatusForbidden, "Results have already been published for this class and term. Scores cannot be modified.")
		return
	}

	// Upsert result record with new CA score
	// Note: Preserves existing exam score if present and recalculates total/grade
	var existingExam float64
	_ = h.DB.QueryRow(`
		SELECT COALESCE(exam_score, 0)
		FROM results
		WHERE student_id = $1 AND subject = $2 AND session = $3 AND term = $4
	`, req.StudentID, subjectName, sessionName, termName).Scan(&existingExam)

	totalScore := req.CAScore + existingExam
	grade := h.ResultService.CalculateGrade(totalScore)
	remark := h.ResultService.CalculateRemark(grade)

	_, err = h.DB.Exec(`
		INSERT INTO results (
			student_id, student_reg_number, class, subject,
			ca_score, exam_score, total_score, grade, remark, session, term,
			is_published, entered_by, updated_by, updated_at
		) VALUES (
			$1, $2, $3, $4,
			$5, $6, $7, $8, $9, $10, $11,
			FALSE, $12, $12, NOW()
		)
		ON CONFLICT (student_id, subject, session, term) DO UPDATE SET
			ca_score   = EXCLUDED.ca_score,
			total_score = EXCLUDED.ca_score + results.exam_score,
			grade      = $8,
			remark     = $9,
			updated_by = $12,
			updated_at = NOW()
	`, req.StudentID, regNumber, className, subjectName,
		req.CAScore, existingExam, totalScore, grade, remark, sessionName, termName,
		teacherName,
	)
	if err != nil {
		log.Printf("failed to save CA score: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to save CA score")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":      "CA score saved successfully",
		"student_id":   req.StudentID,
		"subject_name": subjectName,
		"ca_score":     req.CAScore,
		"total_score":  totalScore,
		"grade":        grade,
	})
}

// SubjectCAReviewGroup groups student CA scores by subject for the Class Teacher CA review
type SubjectCAReviewGroup struct {
	SubjectID   int           `json:"subject_id"`
	SubjectName string        `json:"subject_name"`
	Records     []CAReviewRow `json:"records"`
}

type CAReviewRow struct {
	StudentID int     `json:"student_id"`
	FullName  string  `json:"full_name"`
	RegNumber string  `json:"reg_number"`
	CAScore   float64 `json:"ca_score"`
	ExamScore float64 `json:"exam_score"`
	Total     float64 `json:"total_score"`
	Grade     string  `json:"grade"`
	EnteredBy string  `json:"entered_by"`
	Status    string  `json:"status"` // "draft", "prepared", "published"
}

// GetClassCAReview categorizes CA scores strictly BY SUBJECT for Class Teachers
func (h *ContinuousAssessmentHandler) GetClassCAReview(w http.ResponseWriter, r *http.Request) {
	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "Only teachers can access Class CA Review")
		return
	}

	classID, _ := strconv.Atoi(r.URL.Query().Get("class_id"))
	if classID <= 0 {
		_ = h.DB.QueryRow("SELECT class_id FROM class_teacher_assignments WHERE teacher_id = $1", teacherID).Scan(&classID)
	}
	if classID <= 0 {
		// A subject teacher leads no class, but teaches in one: review defaults
		// to their assigned class (the first when assignments span classes --
		// the review page passes class_id explicitly in that case).
		_ = h.DB.QueryRow("SELECT class_id FROM teacher_assignments WHERE teacher_id = $1 ORDER BY class_id LIMIT 1", teacherID).Scan(&classID)
	}

	isClassTeacher, _ := TeacherIsClassTeacher(h.DB, teacherID, classID)
	if !isClassTeacher {
		// A subject teacher assigned to this class may review the CA sheet for
		// the class they teach in -- but only their own subjects (filtered
		// below). Editing stays assignment-scoped on Score Entry either way.
		var assigned bool
		_ = h.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM teacher_assignments WHERE teacher_id = $1 AND class_id = $2)", teacherID, classID).Scan(&assigned)
		if !assigned {
			writeJSONError(w, http.StatusForbidden, "You are not assigned to this class")
			return
		}
	}

	var className string
	_ = h.DB.QueryRow("SELECT name FROM classes WHERE id = $1", classID).Scan(&className)

	sessionID, sessionName, _ := helpers.ActiveAcademicSession(h.DB)
	_, termName, _ := helpers.ActiveTerm(h.DB, sessionID)

	// Fetch subjects configured for this class. The class teacher reviews
	// every subject; a subject teacher only sees subjects they teach here.
	subjectQuery := `
		SELECT s.id, s.name
		FROM subjects s
		JOIN class_subjects cs ON cs.subject_id = s.id
		WHERE cs.class_id = $1`
	subjectArgs := []interface{}{classID}
	if !isClassTeacher {
		subjectQuery += `
		AND EXISTS (SELECT 1 FROM teacher_assignments ta WHERE ta.teacher_id = $2 AND ta.class_id = $1 AND ta.subject_id = s.id)`
		subjectArgs = append(subjectArgs, teacherID)
	}
	subjectQuery += ` ORDER BY s.name`
	subRows, err := h.DB.Query(subjectQuery, subjectArgs...)
	if err != nil {
		log.Printf("failed to query class subjects for review: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load subjects")
		return
	}
	defer subRows.Close()

	type subHeader struct {
		ID   int
		Name string
	}
	var classSubjects []subHeader
	for subRows.Next() {
		var sh subHeader
		if err := subRows.Scan(&sh.ID, &sh.Name); err == nil {
			classSubjects = append(classSubjects, sh)
		}
	}

	// For each subject, query student CA records
	groups := make([]SubjectCAReviewGroup, 0)
	for _, sh := range classSubjects {
		rows, err := h.DB.Query(`
			SELECT s.id, s.full_name, s.reg_number,
			       COALESCE(r.ca_score, 0), COALESCE(r.exam_score, 0),
			       COALESCE(r.total_score, 0), COALESCE(r.grade, '—'),
			       COALESCE(NULLIF(BTRIM(author.full_name), ''), NULLIF(BTRIM(r.entered_by), ''), 'Not entered'),
			       CASE 
			           WHEN r.is_published = TRUE THEN 'published'
			           WHEN r.id IS NOT NULL THEN 'prepared'
			           ELSE 'draft'
			       END AS status
			FROM students s
			LEFT JOIN results r ON r.student_id = s.id 
			       AND r.subject = $1 
			       AND r.session = $2 
			       AND r.term = $3
			-- Keep stable teacher IDs in the audit columns; resolve names for display.
			-- Text comparison also supports legacy name labels without unsafe casts.
			LEFT JOIN teachers author ON author.id::text = BTRIM(r.entered_by)
			WHERE s.class = $4 AND s.status = 'active'
			ORDER BY s.full_name
		`, sh.Name, sessionName, termName, className)
		if err != nil {
			continue
		}

		records := make([]CAReviewRow, 0)
		for rows.Next() {
			var rec CAReviewRow
			if err := rows.Scan(&rec.StudentID, &rec.FullName, &rec.RegNumber, &rec.CAScore, &rec.ExamScore, &rec.Total, &rec.Grade, &rec.EnteredBy, &rec.Status); err == nil {
				records = append(records, rec)
			}
		}
		rows.Close()

		groups = append(groups, SubjectCAReviewGroup{
			SubjectID:   sh.ID,
			SubjectName: sh.Name,
			Records:     records,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"class_id":     classID,
		"class_name":   className,
		"session_name": sessionName,
		"term_name":    termName,
		"categories":   groups,
	})
}
