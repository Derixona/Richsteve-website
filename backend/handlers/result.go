package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"school-backend/services"
	"strconv"
	"strings"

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

// GetAcademicSessions returns all available academic sessions.
//
// This feeds the session picker in result entry, where the registration window
// is irrelevant -- but the column is selected anyway so that a
// models.AcademicSession never carries a fabricated registration_open = false.
func (h *ResultHandler) GetAcademicSessions(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query("SELECT id, name, status, registration_open FROM academic_sessions ORDER BY name DESC")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch sessions")
		return
	}
	defer rows.Close()

	var sessions []models.AcademicSession
	for rows.Next() {
		var s models.AcademicSession
		if err := rows.Scan(&s.ID, &s.Name, &s.Status, &s.RegistrationOpen); err != nil {
			writeRowsError(w, "academic sessions", err)
			return
		}
		sessions = append(sessions, s)
	}
	if err := rows.Err(); err != nil {
		writeRowsError(w, "academic sessions", err)
		return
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
			writeRowsError(w, "terms", err)
			return
		}
		terms = append(terms, t)
	}
	if err := rows.Err(); err != nil {
		writeRowsError(w, "terms", err)
		return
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
			writeRowsError(w, "classes", err)
			return
		}
		classes = append(classes, c)
	}
	if err := rows.Err(); err != nil {
		writeRowsError(w, "classes", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(classes)
}

// GetSubjectsForClass returns the subjects a caller may work with for a
// specific class.
//
// FOR A TEACHER the list is narrowed to the subjects they are actually assigned
// to teach in that class -- see the teacher branch below. That narrowing is a
// convenience, not the security boundary: the authoritative check is
// authorizeScoreWrite, which every write path runs before touching `results`.
// A teacher who edits this response in the browser gets a longer dropdown and
// exactly the same 403 when they save.
func (h *ResultHandler) GetSubjectsForClass(w http.ResponseWriter, r *http.Request) {
	classID := r.URL.Query().Get("class_id")
	if classID == "" {
		writeJSONError(w, http.StatusBadRequest, "Class ID is required")
		return
	}

	query := `
		SELECT s.id, s.name
		FROM subjects s
		JOIN class_subjects cs ON s.id = cs.subject_id
		WHERE cs.class_id = $1
		ORDER BY s.name
	`
	args := []interface{}{classID}

	// A teacher sees only their own assignments for this class. The join to
	// teacher_assignments is on subject_id AND class_id, so a subject they teach
	// in a different class does not leak into this one.
	if role, _ := middleware.RoleFromContext(r); role == "teacher" {
		teacherID, ok := teacherIDFromRequest(h.DB, r)
		if !ok {
			writeJSONError(w, http.StatusForbidden, "Only a teacher may enter subject scores")
			return
		}
		// A teacher sees only the subjects they are assigned to teach in
		// this class -- a teacher may hold several assignments, and each one
		// appears here. The join is on subject_id AND class_id, so a subject
		// they teach in a different class does not leak into this one, and
		// class-teacher status does not widen the list: score entry follows
		// assignment (see authorizeScoreWrite).
		query = `
			SELECT s.id, s.name
			FROM subjects s
			JOIN class_subjects cs ON s.id = cs.subject_id
			JOIN teacher_assignments ta
			  ON ta.subject_id = s.id
			 AND ta.class_id   = cs.class_id
			 AND ta.teacher_id = $2
			WHERE cs.class_id = $1
			ORDER BY s.name
		`
		args = []interface{}{classID, teacherID}
	} else if role != "admin" && role != "staff" {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch subjects")
		return
	}
	defer rows.Close()

	var subjects []models.Subject
	for rows.Next() {
		var s models.Subject
		if err := rows.Scan(&s.ID, &s.Name); err != nil {
			writeRowsError(w, "subjects", err)
			return
		}
		subjects = append(subjects, s)
	}
	if err := rows.Err(); err != nil {
		writeRowsError(w, "subjects", err)
		return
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

	subjectIDInt, convErr := strconv.Atoi(subjectID)
	if convErr != nil || subjectIDInt <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid subject")
		return
	}
	sessionIDInt, convErr := strconv.Atoi(sessionID)
	if convErr != nil || sessionIDInt <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid session")
		return
	}

	// A teacher may only open the mark sheet for a class and subject they are
	// assigned to. This is checked BEFORE the roster is read, so a request for
	// an unassigned combination returns 403 without disclosing how many students
	// that class has.
	//
	// Authorizing on the class NAME would be the same query the roster uses, but
	// the assignment table is keyed by class_id, so the id is resolved first and
	// then used for both the check and the roster.
	var classIDInt int
	if err := h.DB.QueryRow("SELECT id FROM classes WHERE name = $1", className).Scan(&classIDInt); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid class")
		return
	}
	if _, ok := h.authorizeScoreWrite(w, r, classIDInt, subjectIDInt); !ok {
		return
	}

	// The academic-session policy applies to READING the mark sheet, not only to
	// writing it.
	//
	// The grid and the save are two halves of one act: the teacher types marks
	// into rows this handler produced, and the save writes them under a session
	// name this handler resolved. If the two halves resolve different sessions,
	// the marks are stored somewhere the page never showed -- the save reports
	// success and a reload of the same selection does not find them, which from
	// the teacher's side is indistinguishable from the save having failed.
	//
	// The write path pins a teacher to the school's active session
	// (effectiveResultSession, below). This path used to resolve whatever
	// session_id the client sent, so the two disagreed whenever the dropdown was
	// not on the active session. Resolving through the same function is what keeps
	// them in step; the policy itself is unchanged and still lives in one place.
	effectiveSessionID, err := effectiveResultSession(h.DB, r, sessionIDInt)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid session")
		return
	}

	// Get session and term names for the results table. The session name is the
	// one the save will write under, and it is echoed back in the response so the
	// page can show which session it is actually editing.
	var sessionName, termName string
	if err := h.DB.QueryRow("SELECT name FROM academic_sessions WHERE id = $1", effectiveSessionID).Scan(&sessionName); err != nil {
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

	// Has this class's result for this term already gone out? If so the sheet is
	// shown read-only rather than hidden: a teacher checking their own marks
	// after publication still needs to see them, they just cannot change them.
	// The same question is asked again, authoritatively, on the write path.
	var publishedCount int
	if err := h.DB.QueryRow(`
		SELECT COUNT(*) FROM results
		WHERE class = $1 AND session = $2 AND term = $3 AND is_published = TRUE
	`, className, sessionName, termName).Scan(&publishedCount); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to load students")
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
			writeRowsError(w, "student results", err)
			return
		}
		students = append(students, s)
	}
	if err := rows.Err(); err != nil {
		writeRowsError(w, "student results", err)
		return
	}

	// Response shape changed from a bare array to an object so the sheet can
	// carry the read-only flag alongside the students. A bare array could not
	// express it, and inferring it from an empty roster would have been wrong:
	// an empty class is not a published one.
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"students":  students,
		"published": publishedCount > 0,
		"class":     className,
		"subject":   subjectName,
		"session":   sessionName,
		"term":      termName,
	})
}

// scoreAuthorLabel renders the authenticated teacher's id for the audit columns
// on a result row.
//
// `results.entered_by` and `results.updated_by` are VARCHAR(100) -- migrations
// 019 and 004 respectively -- and hold the NUMERIC teachers.id rather than a
// name or an employee number. That pairing is deliberate and documented in the
// audit-column inventory in helpers/regnumber.go, so the column stays text while
// the value stays a number, and the conversion has to happen here.
//
// It is not cosmetic. Handing the driver a bare int for these two parameters
// makes pgx describe the statement, learn that the parameter is varchar, and
// then fail to find an encode plan for an int:
//
//	failed to encode args[11]: unable to encode 1 into text format for
//	varchar (OID 1043): cannot find encode plan
//
// (pgx numbers args from zero, so args[11] is the twelfth argument -- $12, the
// one both these columns share.) The whole INSERT fails, the transaction rolls
// back, and the teacher is told the save failed. Every score save took that path.
func scoreAuthorLabel(teacherID int) string {
	return strconv.Itoa(teacherID)
}

// effectiveResultSession applies the school's academic-session policy to a
// result-entry request.
//
// The academic session is controlled centrally by the admin (see
// handlers/academic_session.go) and the backend never trusts a session value
// supplied by a client. A TEACHER is therefore always pinned to the school's
// currently active session: whatever session_id they put in the request body
// is discarded outright. Admin and admin staff keep the explicit value they
// sent, so they can still correct or backfill a previous term.
func effectiveResultSession(db *sql.DB, r *http.Request, requested int) (int, error) {
	role, _ := middleware.RoleFromContext(r)
	if role != "teacher" {
		return requested, nil
	}
	activeSessionID, _, err := helpers.ActiveAcademicSession(db)
	if err != nil {
		return 0, err
	}
	return activeSessionID, nil
}

// SaveSubjectResults saves or updates result entries for all students in a subject.
//
// TEACHER ONLY. Admin and admin staff review, remark and publish results; they
// do not enter subject scores. See authorizeScoreWrite for the whole rule and
// why it lives in one place.
func (h *ResultHandler) SaveSubjectResults(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClassID   int          `json:"class_id"`
		SessionID int          `json:"session_id"`
		TermID    int          `json:"term_id"`
		SubjectID int          `json:"subject_id"`
		Results   []scoreEntry `json:"results"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Apply the session policy BEFORE validating, so a teacher's submitted
	// session is replaced by the active one rather than rejected. If no
	// session is active at all, this fails here and nothing is written.
	sessionID, sessionErr := effectiveResultSession(h.DB, r, req.SessionID)
	if sessionErr != nil {
		writeAcademicLookupError(w, sessionErr, "save subject results: active session lookup")
		return
	}
	req.SessionID = sessionID

	if req.ClassID == 0 || req.SessionID == 0 || req.TermID == 0 || req.SubjectID == 0 || len(req.Results) == 0 {
		writeJSONError(w, http.StatusBadRequest, "All fields are required")
		return
	}

	// WHO MAY WRITE THIS. Runs before any read of the roster or the results, and
	// before the transaction is opened, so a refused request costs one query and
	// leaves no trace. It returns the teacher's ID, which is what the audit
	// columns below record as the author of each mark.
	teacherID, ok := h.authorizeScoreWrite(w, r, req.ClassID, req.SubjectID)
	if !ok {
		return
	}

	// Get class, session and term names -- `results` denormalises them as text.
	// Resolved before the publication check because that check is written in
	// terms of these names, and because a class/session/term that does not exist
	// is a malformed request whatever the publication state turns out to be.
	className, sessionName, termName, err := h.resultContextNames(req.ClassID, req.SessionID, req.TermID)
	if err != nil {
		writeAcademicLookupError(w, err, "save subject results: result context lookup")
		return
	}

	// PUBLISHED RESULTS ARE READ-ONLY. Checked inside the write path rather than
	// only in the UI, because the UI is not what protects the record.
	blocked, err := h.resultsArePublished(className, sessionName, termName)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check the publication state")
		return
	}
	if blocked {
		writeJSONError(w, http.StatusConflict,
			"These results have already been published and can no longer be edited.")
		return
	}

	// The subject must be one this class actually takes. Without this check a
	// score could be filed under a subject that appears on no timetable and in
	// no other student's result -- a row the review screen and the student's
	// own result page would both faithfully display.
	classSubjects, err := h.classSubjectNames(req.ClassID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to load the class subjects")
		return
	}
	subjectName := classSubjects[req.SubjectID]
	if subjectName == "" {
		writeJSONError(w, http.StatusBadRequest, "Invalid subject for this class")
		return
	}

	// Validate every score BEFORE opening the transaction, so a rejected batch
	// is rejected for the same reason every time and no partial work exists to
	// roll back. The previous version validated inside the loop, which meant a
	// bad mark halfway down the sheet was reported only after the marks above
	// it had already been written -- and the early `writeJSONError; return`
	// inside a deferred-rollback transaction depended on that defer firing
	// correctly for the abort to be clean.
	for _, result := range req.Results {
		if result.CAScore < 0 || result.CAScore > 30 || result.ExamScore < 0 || result.ExamScore > 70 {
			writeJSONError(w, http.StatusBadRequest, "CA scores must be between 0 and 30 and exam scores between 0 and 70")
			return
		}
	}

	// Start transaction
	tx, err := h.DB.Begin()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Database error")
		return
	}
	defer tx.Rollback()

	savedCount := 0
	for _, entry := range req.Results {
		// The student must be in THIS class. Looking them up by ID alone let a
		// caller name any student in the school and have a result row written
		// against their name under this class -- marks on someone who was never
		// in the room. This now aborts the save rather than skipping the row, so
		// the caller cannot be told "saved" for a batch that was partly dropped.
		var studentRegNumber string
		if err := tx.QueryRow("SELECT reg_number FROM students WHERE id = $1 AND class = $2", entry.StudentID, className).Scan(&studentRegNumber); err != nil {
			writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("Student %d is not in the selected class", entry.StudentID))
			return
		}

		// Calculate totals
		totalScore := h.ResultService.CalculateTotal(entry.CAScore, entry.ExamScore)
		grade := h.ResultService.CalculateGrade(totalScore)
		remark := h.ResultService.CalculateRemark(grade)

		// Insert or update result.
		//
		// The ON CONFLICT target is the unique constraint from migration 001
		// (student_id, subject, session, term), so re-saving a sheet updates the
		// existing rows instead of creating a second set for the same marks. The
		// DO UPDATE carries `WHERE results.is_published = FALSE` as a second,
		// independent guard: even if the check above were ever bypassed, a
		// published row still cannot be rewritten by this statement.
		//
		// entered_by records the TEACHER who owns the marks, and is written only
		// on insert. updated_by moves on every edit. Keeping the two apart is
		// what makes the audit trail answer "who entered this originally" and
		// "who last touched it" as different questions.
		result2, err := tx.Exec(`
			INSERT INTO results
			(student_id, student_reg_number, subject, ca_score, exam_score, total_score, grade, remark, term, session, class, created_at, entered_by, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NOW(), $12, $12, NOW())
			ON CONFLICT (student_id, subject, session, term) DO UPDATE SET
			ca_score = EXCLUDED.ca_score,
			exam_score = EXCLUDED.exam_score,
			total_score = EXCLUDED.total_score,
			grade = EXCLUDED.grade,
			remark = EXCLUDED.remark,
			class = EXCLUDED.class,
			updated_by = EXCLUDED.updated_by,
			updated_at = NOW()
			WHERE results.is_published = FALSE
		`, entry.StudentID, studentRegNumber, subjectName, entry.CAScore, entry.ExamScore, totalScore, grade, remark, termName, sessionName, className, scoreAuthorLabel(teacherID))

		if err != nil {
			log.Printf("Error saving result for student %d: %v", entry.StudentID, err)
			writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to save the score for student %d", entry.StudentID))
			return
		}
		// A published row matches the conflict target but its DO UPDATE is
		// filtered out, so zero rows change and no error is raised. Reporting
		// that as a success would tell the teacher their edit was stored when it
		// was discarded, so it is reported as the conflict it is.
		if affected, affErr := result2.RowsAffected(); affErr == nil && affected == 0 {
			writeJSONError(w, http.StatusConflict,
				fmt.Sprintf("The published result for student %d can no longer be edited.", entry.StudentID))
			return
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

// maxAdminRemarkLength caps the office's remark. The column is TEXT, so this is
// not a schema limit -- it is there so a stuck key or a pasted document cannot
// put an unbounded blob into a field that is rendered on a student's result
// page. Counted in runes, not bytes, so an accented name or an emoji costs what
// it looks like it costs.
const maxAdminRemarkLength = 1000

// SetAdminRemark creates or updates the admin's remark about one student's
// whole term.
//
// It writes to result_remarks (migration 018), which is keyed
// (student_id, session_id, term_id) -- and that key is the entire safety
// property here. An admin editing the remark for 2026/2027 First Term is
// updating exactly one row, so there is no path by which that edit can reach
// the same student's Second Term remark or last session's. The alternative of
// storing it on `results` would have had no such key: those rows are
// per-subject, so "the remark" would have been whichever subject row was
// written last, and the sentence would have appeared -- or not -- depending on
// the order a teacher happened to enter marks in.
//
// It deliberately does not touch results.remark. That column is the SUBJECT
// remark derived from the grade ("Excellent"), it is already displayed to
// students, and overwriting it would destroy information that cannot be
// recovered.
func (h *ResultHandler) SetAdminRemark(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || strings.TrimSpace(userID) == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	// Route-level guards already restrict this to admin and staff; this is the
	// same check repeated where the write happens, so the rule survives a
	// later change to the routing table. Students only ever READ remarks, and
	// only on results that have been published (GetStudentResults filters on
	// is_published).
	if role, _ := middleware.RoleFromContext(r); role != "admin" && role != "staff" {
		writeJSONError(w, http.StatusForbidden, "Only an admin or admin staff may write an admin remark")
		return
	}

	var req struct {
		StudentID int    `json:"student_id"`
		SessionID int    `json:"session_id"`
		TermID    int    `json:"term_id"`
		Remark    string `json:"remark"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	sessionID, err := effectiveResultSession(h.DB, r, req.SessionID)
	if err != nil {
		writeAcademicLookupError(w, err, "add remark: active session lookup")
		return
	}
	req.SessionID = sessionID

	if req.StudentID == 0 || req.SessionID == 0 || req.TermID == 0 {
		writeJSONError(w, http.StatusBadRequest, "Student, session and term are required")
		return
	}

	remark := strings.TrimSpace(req.Remark)
	if len([]rune(remark)) > maxAdminRemarkLength {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("An admin remark may be at most %d characters", maxAdminRemarkLength))
		return
	}

	// Checked explicitly rather than left to the foreign keys: a missing student
	// would otherwise surface as a 500 with a constraint name in it, and the
	// caller would have no idea which of the three IDs was wrong.
	//
	// "Does not exist" and "could not be looked up" are still told apart -- see
	// resultContextError. Collapsing them, as this did, reported a database
	// outage to the admin as an invalid student ID and logged nothing at all.
	var exists int
	if err := h.DB.QueryRow("SELECT 1 FROM students WHERE id = $1", req.StudentID).Scan(&exists); err != nil {
		writeAcademicLookupError(w, resultContextError("Invalid student", err), "set admin remark: student lookup")
		return
	}
	if err := h.DB.QueryRow("SELECT 1 FROM academic_sessions WHERE id = $1", req.SessionID).Scan(&exists); err != nil {
		writeAcademicLookupError(w, resultContextError("Invalid session", err), "set admin remark: session lookup")
		return
	}
	if err := h.DB.QueryRow("SELECT 1 FROM terms WHERE id = $1", req.TermID).Scan(&exists); err != nil {
		writeAcademicLookupError(w, resultContextError("Invalid term", err), "set admin remark: term lookup")
		return
	}

	// Upsert on the uniqueness constraint from migration 018, so editing is an
	// update of the one existing row rather than an accumulating history that
	// the read path would have to guess between. created_by is deliberately not
	// in the DO UPDATE list: it records who first wrote a remark for this
	// student and term, and an edit should not rewrite that.
	result, err := h.DB.Exec(`
		INSERT INTO result_remarks (student_id, session_id, term_id, admin_remark, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $5)
		ON CONFLICT (student_id, session_id, term_id) DO UPDATE SET
			admin_remark = EXCLUDED.admin_remark,
			updated_by   = EXCLUDED.updated_by,
			updated_at   = NOW()
	`, req.StudentID, req.SessionID, req.TermID, remark, userID)
	if err != nil {
		log.Printf("Failed to save the admin remark for student %d: %v", req.StudentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to save the admin remark")
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to save the admin remark")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		// RowsAffected is returned so the UI can distinguish a real write from a
		// no-op rather than reporting success on the strength of a 200 alone.
		"message":       "Admin remark saved",
		"rows_affected": affected,
		"student_id":    req.StudentID,
		"session_id":    req.SessionID,
		"term_id":       req.TermID,
		"admin_remark":  remark,
	})
}

// CompileResults validates and compiles results for a class
func (h *ResultHandler) CompileResults(w http.ResponseWriter, r *http.Request) {
	// Parse and validate the scope the same way the review endpoints do.
	// Without this, a non-numeric class_id became 0 and was passed to the
	// service, which reported "get class name: sql: no rows in result set"
	// and turned a malformed request into a 500.
	classIDInt, sessionIDInt, termIDInt, ok := resultScopeParams(r)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "Class, session, and term are required")
		return
	}

	// Validate completion
	complete, missingCount, missingSubjects, err := h.ResultService.ValidateResultCompletion(classIDInt, sessionIDInt, termIDInt)
	if err != nil {
		// The service wraps a failed read with its driver text ("count results:
		// <pgx error>"), so this must not be reflected. It is not a validation
		// failure either -- the request was well formed, the check could not be
		// run -- so it is a 500, and the detail goes to the log.
		log.Printf("result compilation check failed (class %d, session %d, term %d): %v",
			classIDInt, sessionIDInt, termIDInt, err)
		writeJSONError(w, http.StatusInternalServerError,
			"Could not check whether these results are complete. Please try again.")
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

// PublishResults publishes compiled results for a class.
// STRICT SERVER-SIDE ENFORCEMENT: Only the assigned Class Teacher for this specific class may publish results.
// Administrators and Admin Staff are strictly barred from direct publication.
func (h *ResultHandler) PublishResults(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role == "admin" || role == "staff" {
		writeJSONError(w, http.StatusForbidden, "Administrators and staff cannot directly publish results. Only the assigned class teacher may publish class results.")
		return
	}
	if role != "teacher" {
		writeJSONError(w, http.StatusForbidden, "Only the assigned class teacher may publish results")
		return
	}

	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "Only an authenticated teacher may publish results")
		return
	}
	userID := strconv.Itoa(teacherID)

	var req struct {
		ClassID   int  `json:"class_id"`
		SessionID int  `json:"session_id"`
		TermID    int  `json:"term_id"`
		NotifySMS bool `json:"notify_sms"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.ClassID == 0 || req.SessionID == 0 || req.TermID == 0 {
		writeJSONError(w, http.StatusBadRequest, "All fields are required")
		return
	}

	// Verify teacher is assigned as Class Teacher for this specific class
	isClassTeacher, err := TeacherIsClassTeacher(h.DB, teacherID, req.ClassID)
	if err != nil {
		log.Printf("failed to verify class teacher assignment for teacher %d class %d: %v", teacherID, req.ClassID, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not verify class teacher assignment")
		return
	}
	if !isClassTeacher {
		writeJSONError(w, http.StatusForbidden, "You are not assigned as the class teacher for this class and cannot publish its results")
		return
	}

	// Validate the relationship, not only the existence of the three IDs.
	if _, _, _, err := h.resultContextNames(req.ClassID, req.SessionID, req.TermID); err != nil {
		writeAcademicLookupError(w, err, "publish results: result context lookup")
		return
	}
	// Publish results
	if err := h.ResultService.PublishResults(req.ClassID, req.SessionID, req.TermID, userID); err != nil {
		if errors.Is(err, services.ErrResultsIncomplete) || errors.Is(err, services.ErrNoSubjectsConfigured) {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("publish results failed (class %d, session %d, term %d, by teacher %s): %v",
			req.ClassID, req.SessionID, req.TermID, userID, err)
		writeJSONError(w, http.StatusInternalServerError,
			"Could not publish these results. Please try again.")
		return
	}

	// Send notifications to students and parents.
	if err := h.NotificationService.NotifyResultPublication(req.ClassID, req.SessionID, req.TermID, req.NotifySMS); err != nil {
		log.Printf("Warning: Failed to send notifications: %v", err)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Results published successfully",
	})
}

// GetStudentResults retrieves all published results for a student.
// Enforces fee balance restriction: Students with outstanding fees are refused access.
// feeRestrictionMessage is the sentence an indebted student (or their parent)
// is shown instead of results. It is deliberately stable: the results page
// recognises this refusal by the structured code below first, and by this
// text only as a fallback for older cached pages.
const feeRestrictionMessage = "You are unable to view your result. Contact the admin office for more details. Please contact the school admin to settle your outstanding school fees."

// writeFeeRestriction answers a result request from a student who still owes
// fees. NO result data is included -- not even redacted marks -- so there is
// nothing for the browser to un-blur in devtools or the network tab. The
// page renders a blurred placeholder sheet with this message over it; the
// blur is presentation, this refusal is the enforcement. The outstanding
// amount is the student's own balance (the same figure their payments page
// shows), included so the message can state exactly what is owed.
func writeFeeRestriction(w http.ResponseWriter, outstanding float64) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"error":       feeRestrictionMessage,
		"code":        "fee_outstanding",
		"outstanding": services.RoundToTwoDecimals(outstanding),
	})
}

// feeClearanceForResult is the gate both result-reading handlers pass through
// before any mark is fetched: the student must owe nothing on the school's
// current fees -- every fee type billed to their class in the active
// session/term, settled only by gateway-successful AND school-approved
// payments (a payment still awaiting the office's approval does not clear
// the balance). It FAILS CLOSED: if the balance cannot be computed, the
// request is refused with a 500 rather than releasing results on the
// assumption that the student has paid. No active session/term configured
// is not a failure -- OutstandingForStudent reports UNKNOWN with a zero
// balance there, and results flow as they did before fees were configured.
func feeClearanceForResult(db *sql.DB, studentID int) (outstanding float64, blocked bool, failed bool) {
	balance, err := services.OutstandingForStudent(db, studentID)
	if err != nil {
		log.Printf("result fee clearance check failed for student %d: %v", studentID, err)
		return 0, false, true
	}
	if balance.Outstanding > 0 {
		return balance.Outstanding, true, false
	}
	return 0, false, false
}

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

	// Outstanding fee restriction: indebted students must not receive result
	// data. The fee gate runs BEFORE any mark is fetched (see
	// feeClearanceForResult), and fails closed on a lookup error.
	if outstanding, blocked, failed := feeClearanceForResult(h.DB, studentID); failed {
		writeJSONError(w, http.StatusInternalServerError, "Your fee clearance could not be verified. Please try again.")
		return
	} else if blocked {
		writeFeeRestriction(w, outstanding)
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

// GetParentChildResults retrieves results for a specific child (parent view).
// Enforces the identical publication and fee balance restriction.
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
		"SELECT COUNT(*) FROM parent_children WHERE parent_id = $1 AND student_id = $2 AND verification_status = 'verified'",
		userID, childIDInt,
	).Scan(&count); err != nil || count == 0 {
		writeJSONError(w, http.StatusForbidden, "Unauthorized access to this child's results")
		return
	}

	// Outstanding fee restriction: a parent cannot bypass it either. Same
	// gate, same refusal, as the student's own endpoint.
	if outstanding, blocked, failed := feeClearanceForResult(h.DB, childIDInt); failed {
		writeJSONError(w, http.StatusInternalServerError, "Your fee clearance could not be verified. Please try again.")
		return
	} else if blocked {
		writeFeeRestriction(w, outstanding)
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

// ---------------------------------------------------------------------------
// Reviewing a class's results.
//
// The two endpoints below serve the result-review workspace: one lists every
// student in a class with their completion status, the other expands a single
// student's full result.
//
// They are READ-ONLY on purpose. Nothing here writes, computes a position, or
// decides a class is finished -- publishing still runs through PublishResults,
// which re-derives completeness from the database with
// ValidateResultCompletion. A review screen that could itself mark a class
// complete would be a second, weaker authority on the same question.
//
// Both are admin/staff endpoints (see the routes in main.go) and both re-check
// the role here, matching the defence-in-depth pattern the rest of the
// result handlers use: staff see the review workspace, and the ownership
// restrictions that keep a student out of another student's result live on
// the student-facing routes, not on these.
// ---------------------------------------------------------------------------

// resultScopeParams reads the class/session/term triple shared by the review
// endpoints.
//
// All three are required. There is deliberately no default: with a default the
// page could render one term's completeness while the admin believed they were
// looking at another, which is the failure mode this whole screen exists to
// prevent.
func resultScopeParams(r *http.Request) (classID, sessionID, termID int, ok bool) {
	parse := func(key string) (int, bool) {
		raw := r.URL.Query().Get(key)
		if raw == "" {
			return 0, false
		}
		value, err := strconv.Atoi(raw)
		if err != nil || value <= 0 {
			return 0, false
		}
		return value, true
	}
	var valid bool
	if classID, valid = parse("class_id"); !valid {
		return 0, 0, 0, false
	}
	if sessionID, valid = parse("session_id"); !valid {
		return 0, 0, 0, false
	}
	if termID, valid = parse("term_id"); !valid {
		return 0, 0, 0, false
	}
	return classID, sessionID, termID, true
}

// GetClassResultOverview lists every active student in a class with how many of
// their expected subjects have a score, their average, their position and
// whether their result is already published.
//
// A student with nothing entered is returned too, with subjects_entered = 0.
// That is the point of the endpoint: the students who would be missing from a
// result are exactly the ones the admin needs to see, and a list built from the
// results table would hide them.
func (h *ResultHandler) GetClassResultOverview(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" && role != "staff" {
		writeJSONError(w, http.StatusForbidden, "Only admin or admin staff can review results")
		return
	}

	classID, sessionID, termID, ok := resultScopeParams(r)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "Class, session, and term are required")
		return
	}

	students, expected, err := h.ResultService.ClassResultOverview(classID, sessionID, termID)
	if err != nil {
		log.Printf("Error building class result overview: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load the class result overview")
		return
	}

	// Counted here rather than in the template so the header figures and the
	// table rows can never disagree -- both come from this one slice.
	complete, started := 0, 0
	for _, s := range students {
		switch {
		case expected > 0 && s.SubjectsEntered >= expected:
			complete++
		case s.SubjectsEntered > 0:
			started++
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"students":          students,
		"subjects_expected": expected,
		"students_total":    len(students),
		"complete_count":    complete,
		"in_progress_count": started,
		"not_started_count": len(students) - complete - started,
		// A class with no subjects mapped cannot be complete, and saying so
		// plainly beats showing "0 of 0 complete" as though it were progress.
		"class_has_subjects": expected > 0,
	})
}

// GetStudentTermResult returns one student's full result for a class, session
// and term: every subject the class offers, the score where one exists, and the
// totals, average and position.
//
// Subjects with no score come back with entered = false rather than being left
// out, so an admin reviewing a result sees "Further Mathematics was never
// entered" instead of a shorter list that looks finished.
//
// This is the admin/staff review of one student. It is NOT the student's own
// result view -- that is GetStudentResults, which resolves the caller's own
// students.id and never takes a student id from the request. Keeping the two
// apart is what stops this endpoint from becoming a way to read another
// person's result by guessing an id.
func (h *ResultHandler) GetStudentTermResult(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" && role != "staff" {
		writeJSONError(w, http.StatusForbidden, "Only admin or admin staff can review results")
		return
	}

	studentID, err := strconv.Atoi(r.URL.Query().Get("student_id"))
	if err != nil || studentID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "A valid student ID is required")
		return
	}
	classID, sessionID, termID, ok := resultScopeParams(r)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "Class, session, and term are required")
		return
	}

	result, err := h.ResultService.StudentTermResult(studentID, classID, sessionID, termID)
	if err != nil {
		// errors.Is, not ==: the service wraps the driver error so the failing
		// step is named in the log, which means the sentinel is nested.
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Student not found")
			return
		}
		log.Printf("Error loading student term result: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load the student's result")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(result)
}
