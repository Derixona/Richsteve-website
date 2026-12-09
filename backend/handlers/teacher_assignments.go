package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"school-backend/middleware"

	"github.com/gorilla/mux"
)

// This file owns the one question the rest of result entry depends on:
// MAY THIS TEACHER ENTER MARKS FOR THIS CLASS AND SUBJECT?
//
// Before it existed, the answer was "no teacher may enter marks at all" --
// there was no ownership record in the schema to check against, so score entry
// was an admin/admin-staff job by necessity. teacher_assignments (migration
// 019) supplies that record, and this file is the only place that reads it for
// an authorization decision.
//
// WHY THE CHECK LIVES HERE AND NOT IN THE HANDLERS THAT CALL IT. Every write
// path into `results` has to answer this question, and there are two of them
// (SaveSubjectResults and SaveResultsBatch). A copy of the rule in each is a
// rule that can drift: the day someone relaxes one and not the other, the
// stricter handler stops being the one that matters and nobody notices, because
// the looser one still works. One function, called from both, cannot disagree
// with itself.

// teacherTeachesSubject reports whether the teacher holds an assignment for
// exactly this (class, subject) pair.
//
// It answers a strict question on purpose. The callers must refuse the write
// when it returns false, so a false negative costs a teacher a support ticket;
// a false positive writes marks into a class they do not teach. The strictness
// is the safe direction.
//
// A nil error with false is the normal "not assigned" answer and is NOT
// distinguished from an error by callers -- both refuse. The error is returned
// separately only so the caller can tell a database failure (500, retryable)
// from a genuine refusal (403, not retryable), because reporting an outage as
// "you are not assigned" would send a teacher to ask an admin for a permission
// they already have.
func teacherTeachesSubject(db *sql.DB, teacherID, classID, subjectID int) (bool, error) {
	if db == nil || teacherID <= 0 || classID <= 0 || subjectID <= 0 {
		return false, nil
	}
	var exists bool
	err := db.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM teacher_assignments
			WHERE teacher_id = $1 AND class_id = $2 AND subject_id = $3
		)
	`, teacherID, classID, subjectID).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists, nil
}

// teacherHasAssignmentInClass reports whether the teacher holds ANY subject
// assignment in this class. It is the gate for class-scoped reads (listing a
// class's students for CA entry, opening a student's CA form): a teacher who
// teaches nothing in a class -- and is not its class teacher -- has no
// business reading its roster, however the request is shaped. Fails closed:
// incomplete IDs answer false.
func teacherHasAssignmentInClass(db *sql.DB, teacherID, classID int) (bool, error) {
	if db == nil || teacherID <= 0 || classID <= 0 {
		return false, nil
	}
	var exists bool
	err := db.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM teacher_assignments
			WHERE teacher_id = $1 AND class_id = $2
		)
	`, teacherID, classID).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists, nil
}

// teacherMayAccessClass reports whether this teacher may work with this class
// at all: as its class teacher, or as a subject teacher assigned in it. Every
// class-scoped teacher read goes through here so the rule lives in one place.
func teacherMayAccessClass(db *sql.DB, teacherID, classID int) (bool, error) {
	isClassTeacher, err := TeacherIsClassTeacher(db, teacherID, classID)
	if err != nil || isClassTeacher {
		return isClassTeacher, err
	}
	return teacherHasAssignmentInClass(db, teacherID, classID)
}

// teacherIDFromRequest resolves the authenticated caller to a teachers.id.
//
// It returns (0, false) for every role but "teacher", and for a teacher whose
// session user ID does not name a real teachers row. Refusing to resolve an
// admin or staff caller here is deliberate: the score-write routes are
// teacher-only, and a helper that quietly returned a usable ID for another role
// would make the role guard on those routes look like the only thing standing
// between an admin and a teacher's classes.
//
// The lookup is by teachers.id -- NOT by matching user_name or email -- so it
// cannot be satisfied by a second account that merely shares a name.
func teacherIDFromRequest(db *sql.DB, r *http.Request) (int, bool) {
	role, _ := middleware.RoleFromContext(r)
	if role != "teacher" {
		return 0, false
	}
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		return 0, false
	}
	id, err := strconv.Atoi(strings.TrimSpace(userID))
	if err != nil || id <= 0 {
		return 0, false
	}
	var exists bool
	if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM teachers WHERE id = $1 AND role = 'teacher')", id).Scan(&exists); err != nil || !exists {
		return 0, false
	}
	return id, true
}

// authorizeScoreWrite is the single gate a single-subject result write passes
// through: resolve the caller to a teacher, then check this one (class, subject)
// pair.
//
// SCORE ENTRY FOLLOWS SUBJECT ASSIGNMENT. A teacher enters CA and exam marks
// for exactly the (class, subject) pairs an administrator assigned them --
// one teacher may hold several subjects, in one class or across classes, and
// a class teacher assigned a subject enters that subject's marks like any
// subject teacher. Being class teacher confers no score-entry rights by
// itself: it governs attendance, CA review and publishing (see
// TeacherIsClassTeacher callers), never who may write marks. That keeps one
// accountable author per subject sheet.
//
// It returns the teacher's ID when the caller may write those marks, and writes
// the response itself when they may not -- so a caller that forgets to check the
// boolean still cannot fall through into a write, because the returned ID is 0
// and the response is already committed.
//
// A batch write uses the two halves separately (authorizeScoreWriter once,
// requireAssignedSubject per subject) because it authorizes several pairs for
// one caller; going through this function per subject would re-resolve the same
// caller once per subject. The rule is identical either way -- the split is a
// query count, not a second rule.
func (h *ResultHandler) authorizeScoreWrite(w http.ResponseWriter, r *http.Request, classID, subjectID int) (int, bool) {
	teacherID, ok := h.authorizeScoreWriter(w, r)
	if !ok {
		return 0, false
	}
	if !h.requireAssignedSubject(w, r, teacherID, classID, subjectID) {
		return 0, false
	}
	return teacherID, true
}

// authorizeScoreWriter resolves the caller to a teachers.id, or writes the
// refusal itself.
//
// Non-teachers are refused outright. Admin and admin staff no longer enter
// subject scores: they review, add the term remark, and publish. That is a
// deliberate change of responsibility, not an oversight, and it is enforced
// here rather than by hiding a button.
func (h *ResultHandler) authorizeScoreWriter(w http.ResponseWriter, r *http.Request) (int, bool) {
	role, hasRole := middleware.RoleFromContext(r)
	// An unauthenticated caller is 401, not 403: there is no identity to refuse,
	// and telling a signed-out client "forbidden" would send it looking for a
	// permission it cannot obtain instead of signing in again. The route guard
	// normally stops this before the handler runs; the distinction exists for the
	// case where it does not.
	if !hasRole {
		writeJSONError(w, http.StatusUnauthorized, "Sign in to enter subject scores")
		return 0, false
	}
	if role != "teacher" {
		writeJSONError(w, http.StatusForbidden,
			"Subject scores are entered by teachers. Admin and admin staff review and publish results.")
		return 0, false
	}

	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "Only a teacher may enter subject scores")
		return 0, false
	}
	return teacherID, true
}

// requireAssignedSubject checks one (class, subject) pair against the
// assignments held by an already-resolved teacher.
func (h *ResultHandler) requireAssignedSubject(w http.ResponseWriter, r *http.Request, teacherID, classID, subjectID int) bool {
	allowed, err := teacherTeachesSubject(h.DB, teacherID, classID, subjectID)
	if err != nil {
		log.Printf("failed to check the assignment for teacher %d, class %d, subject %d: %v", teacherID, classID, subjectID, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not verify your teaching assignment")
		return false
	}
	if !allowed {
		// The message names the combination but confirms nothing about which
		// classes or subjects exist, so it cannot be used to enumerate the
		// school's timetable.
		writeJSONError(w, http.StatusForbidden,
			"You are not assigned to enter scores for this class and subject. Ask an administrator to assign you.")
		return false
	}
	return true
}

// resultsArePublished reports whether this class's results for this session and
// term have already gone out.
//
// It takes the resolved NAMES rather than the IDs because `results` stores
// class, session and term as text, and the callers have to resolve those three
// names anyway in order to write a row. Taking IDs here would mean resolving
// them a second time inside this function -- three more round trips per save to
// re-learn something the caller already holds.
//
// Published results are read-only. Publishing is a CLASS-WIDE act
// (ResultService.PublishResults marks every row for the class/session/term at
// once), so the presence of a single published row means the whole class is
// published and all further score entry against it must stop. Checking
// per-student would be both weaker and wrong: a partially-checked batch could
// edit one student's marks in a class whose results are already in parents'
// hands.
func (h *ResultHandler) resultsArePublished(className, sessionName, termName string) (bool, error) {
	var published int
	if err := h.DB.QueryRow(`
		SELECT COUNT(*) FROM results
		WHERE class = $1 AND session = $2 AND term = $3 AND is_published = TRUE
	`, className, sessionName, termName).Scan(&published); err != nil {
		return false, err
	}
	return published > 0, nil
}

// ---------------------------------------------------------------------------
// Assignment administration.
//
// Reading is open to admin, staff, and the teacher themselves (a teacher needs
// to know what they are allowed to enter). Writing is admin-only: granting or
// revoking score-entry authority is a staffing decision, and admin staff are
// explicitly not permitted to change who may write marks.
// ---------------------------------------------------------------------------

// teacherAssignmentRow is one granted (class, subject) pair.
type teacherAssignmentRow struct {
	ID          int    `json:"id"`
	TeacherID   int    `json:"teacher_id"`
	ClassID     int    `json:"class_id"`
	ClassName   string `json:"class_name"`
	SubjectID   int    `json:"subject_id"`
	SubjectName string `json:"subject_name"`
	CreatedBy   string `json:"created_by"`
	CreatedAt   string `json:"created_at"`
}

// teacherAssignmentIDParam reads the teacher id from the URL, accepting either
// the {id} route variable or the ?id= query parameter, matching how the rest of
// the teacher handlers resolve it.
func teacherAssignmentIDParam(r *http.Request) (int, bool) {
	raw := mux.Vars(r)["id"]
	if raw == "" {
		raw = r.URL.Query().Get("id")
	}
	id, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// GetTeacherAssignments lists the (class, subject) pairs a teacher may enter
// marks for.
func (h *ResultHandler) GetTeacherAssignments(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)

	teacherID, ok := teacherAssignmentIDParam(r)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "A valid teacher ID is required")
		return
	}

	// Admins and staff may inspect any teacher's assignments; a teacher may
	// inspect only their own. Checked here as well as on the route because the
	// route deliberately admits three roles for one path, and the distinction
	// between them is a property of the request, not of the path.
	switch role {
	case "admin", "staff":
		// allowed
	case "teacher":
		callerID, ok := teacherIDFromRequest(h.DB, r)
		if !ok || callerID != teacherID {
			writeJSONError(w, http.StatusForbidden, "You may only view your own teaching assignments")
			return
		}
	default:
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}

	var exists bool
	if err := h.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM teachers WHERE id = $1)", teacherID).Scan(&exists); err != nil || !exists {
		writeJSONError(w, http.StatusNotFound, "Teacher not found")
		return
	}

	rows, err := h.DB.Query(`
		SELECT ta.id, ta.teacher_id, ta.class_id, c.name, ta.subject_id, s.name,
		       COALESCE(ta.created_by, ''), ta.created_at
		FROM teacher_assignments ta
		JOIN classes  c ON c.id = ta.class_id
		JOIN subjects s ON s.id = ta.subject_id
		WHERE ta.teacher_id = $1
		ORDER BY c.id, s.name
	`, teacherID)
	if err != nil {
		log.Printf("failed to list assignments for teacher %d: %v", teacherID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load teaching assignments")
		return
	}
	defer rows.Close()

	assignments := make([]teacherAssignmentRow, 0)
	for rows.Next() {
		var a teacherAssignmentRow
		var createdAt interface{}
		if err := rows.Scan(&a.ID, &a.TeacherID, &a.ClassID, &a.ClassName, &a.SubjectID, &a.SubjectName, &a.CreatedBy, &createdAt); err != nil {
			log.Printf("failed to scan an assignment for teacher %d: %v", teacherID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to load teaching assignments")
			return
		}
		assignments = append(assignments, a)
	}
	if err := rows.Err(); err != nil {
		log.Printf("failed to read assignments for teacher %d: %v", teacherID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load teaching assignments")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"teacher_id":  teacherID,
		"assignments": assignments,
		"count":       len(assignments),
	})
}

// CreateTeacherAssignment grants a teacher permission to enter marks for one
// (class, subject) pair. Admin only.
func (h *ResultHandler) CreateTeacherAssignment(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can change teaching assignments")
		return
	}
	adminID, _ := middleware.UserIDFromContext(r)

	teacherID, ok := teacherAssignmentIDParam(r)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "A valid teacher ID is required")
		return
	}

	var req struct {
		ClassID   int `json:"class_id"`
		SubjectID int `json:"subject_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.ClassID <= 0 || req.SubjectID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Class and subject are required")
		return
	}

	var exists bool
	if err := h.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM teachers WHERE id = $1)", teacherID).Scan(&exists); err != nil || !exists {
		writeJSONError(w, http.StatusBadRequest, "Invalid teacher")
		return
	}
	if err := h.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM classes WHERE id = $1)", req.ClassID).Scan(&exists); err != nil || !exists {
		writeJSONError(w, http.StatusBadRequest, "Invalid class")
		return
	}
	if err := h.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM subjects WHERE id = $1)", req.SubjectID).Scan(&exists); err != nil || !exists {
		writeJSONError(w, http.StatusBadRequest, "Invalid subject")
		return
	}

	// The subject must be one the class actually takes. Allowing an assignment
	// for a subject the class does not offer would grant a permission that
	// authorizes nothing (the score write would then fail its own
	// class-subject check), which reads to an admin as "the assignment did not
	// work" rather than "that subject is not on this class's timetable".
	var onTimetable bool
	if err := h.DB.QueryRow(
		"SELECT EXISTS(SELECT 1 FROM class_subjects WHERE class_id = $1 AND subject_id = $2)",
		req.ClassID, req.SubjectID,
	).Scan(&onTimetable); err != nil {
		log.Printf("failed to check class_subjects for class %d subject %d: %v", req.ClassID, req.SubjectID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to verify the class subject")
		return
	}
	if !onTimetable {
		writeJSONError(w, http.StatusBadRequest, "That subject is not offered by the selected class")
		return
	}

	// ON CONFLICT DO NOTHING rather than an error: granting an assignment the
	// teacher already holds is a no-op, not a mistake worth failing a bulk
	// assignment run over. RowsAffected distinguishes the two so the UI can say
	// which happened without a second round trip.
	result, err := h.DB.Exec(`
		INSERT INTO teacher_assignments (teacher_id, class_id, subject_id, created_by)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (teacher_id, class_id, subject_id) DO NOTHING
	`, teacherID, req.ClassID, req.SubjectID, adminID)
	if err != nil {
		log.Printf("failed to create assignment for teacher %d: %v", teacherID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to save the teaching assignment")
		return
	}
	affected, _ := result.RowsAffected()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":       "Teaching assignment saved",
		"created":       affected > 0,
		"teacher_id":    teacherID,
		"class_id":      req.ClassID,
		"subject_id":    req.SubjectID,
		"rows_affected": affected,
	})
}

// DeleteTeacherAssignment revokes one assignment. Admin only.
//
// Revoking is what makes this table worth having: authority that can be granted
// but never withdrawn is authority that outlives the timetable it was granted
// for.
func (h *ResultHandler) DeleteTeacherAssignment(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can change teaching assignments")
		return
	}

	raw := mux.Vars(r)["assignmentID"]
	id, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "A valid assignment ID is required")
		return
	}

	result, err := h.DB.Exec("DELETE FROM teacher_assignments WHERE id = $1", id)
	if err != nil {
		log.Printf("failed to delete assignment %d: %v", id, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to remove the teaching assignment")
		return
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		writeJSONError(w, http.StatusNotFound, "Teaching assignment not found")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Teaching assignment removed",
		"id":      id,
	})
}

// GetMyTeachingAssignments returns the calling teacher's own assignments.
//
// This is what the teacher's score-entry page loads to build its class and
// subject dropdowns. It exists as its own endpoint, restricted to the teacher
// role, so the page never has to ask for the school-wide class list and filter
// it client-side -- a filter in the browser is not an authorization boundary,
// and having the page request the full list would put every class name in the
// response body of a request a teacher is allowed to make.
func (h *ResultHandler) GetMyTeachingAssignments(w http.ResponseWriter, r *http.Request) {
	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "Only a teacher has teaching assignments")
		return
	}

	rows, err := h.DB.Query(`
		SELECT ta.id, ta.class_id, c.name, ta.subject_id, s.name
		FROM teacher_assignments ta
		JOIN classes  c ON c.id = ta.class_id
		JOIN subjects s ON s.id = ta.subject_id
		WHERE ta.teacher_id = $1
		ORDER BY c.id, s.name
	`, teacherID)
	if err != nil {
		log.Printf("failed to list assignments for teacher %d: %v", teacherID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load your teaching assignments")
		return
	}
	defer rows.Close()

	type myAssignment struct {
		ID          int    `json:"id"`
		ClassID     int    `json:"class_id"`
		ClassName   string `json:"class_name"`
		SubjectID   int    `json:"subject_id"`
		SubjectName string `json:"subject_name"`
	}
	assignments := make([]myAssignment, 0)
	for rows.Next() {
		var a myAssignment
		if err := rows.Scan(&a.ID, &a.ClassID, &a.ClassName, &a.SubjectID, &a.SubjectName); err != nil {
			log.Printf("failed to scan an assignment for teacher %d: %v", teacherID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to load your teaching assignments")
			return
		}
		assignments = append(assignments, a)
	}
	if err := rows.Err(); err != nil {
		log.Printf("failed to read assignments for teacher %d: %v", teacherID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load your teaching assignments")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"teacher_id":  teacherID,
		"assignments": assignments,
		"count":       len(assignments),
	})
}

// TeacherIsClassTeacher reports whether the teacher holds the class teacher assignment for a class.
func TeacherIsClassTeacher(db *sql.DB, teacherID, classID int) (bool, error) {
	if db == nil || teacherID <= 0 || classID <= 0 {
		return false, nil
	}
	var exists bool
	err := db.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM class_teacher_assignments
			WHERE teacher_id = $1 AND class_id = $2
		)
	`, teacherID, classID).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists, nil
}

// AssignClassTeacher assigns a teacher as the primary class teacher for a class. Admin only.
func (h *ResultHandler) AssignClassTeacher(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can assign class teachers")
		return
	}
	adminID, _ := middleware.UserIDFromContext(r)

	var req struct {
		ClassID   int `json:"class_id"`
		TeacherID int `json:"teacher_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.ClassID <= 0 || req.TeacherID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Class ID and Teacher ID are required")
		return
	}

	tx, err := h.DB.Begin()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to start class teacher assignment")
		return
	}
	defer tx.Rollback()
	var teacherExists bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM teachers WHERE id = $1 AND role = 'teacher' AND employee_role = 'Class Teacher')", req.TeacherID).Scan(&teacherExists); err != nil {
		log.Printf("failed to verify class teacher %d: %v", req.TeacherID, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not verify teacher")
		return
	}
	if !teacherExists {
		writeJSONError(w, http.StatusBadRequest, "Choose a Class Teacher. Set their employee role to Class Teacher before assigning a class to lead.")
		return
	}
	var lockedClassID int
	if err := tx.QueryRow("SELECT id FROM classes WHERE id = $1 FOR UPDATE", req.ClassID).Scan(&lockedClassID); err != nil {
		if err == sql.ErrNoRows {
			writeJSONError(w, http.StatusBadRequest, "Invalid class")
		} else {
			log.Printf("failed to lock class %d for assignment: %v", req.ClassID, err)
			writeJSONError(w, http.StatusInternalServerError, "Could not verify class")
		}
		return
	}

	_, err = tx.Exec(`
		INSERT INTO class_teacher_assignments (teacher_id, class_id, created_by)
		VALUES ($1, $2, $3)
		ON CONFLICT (class_id) DO UPDATE SET
			teacher_id = EXCLUDED.teacher_id,
			created_by = EXCLUDED.created_by,
			created_at = NOW()
	`, req.TeacherID, req.ClassID, adminID)
	if err != nil {
		log.Printf("failed to assign class teacher (class %d, teacher %d): %v", req.ClassID, req.TeacherID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to assign class teacher")
		return
	}

	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to commit class teacher assignment")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":    "Class teacher assigned successfully",
		"class_id":   req.ClassID,
		"teacher_id": req.TeacherID,
	})
}

// DeleteClassTeacherAssignment removes a class teacher assignment. Admin only.
func (h *ResultHandler) DeleteClassTeacherAssignment(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can remove class teacher assignments")
		return
	}

	raw := mux.Vars(r)["classID"]
	classID, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || classID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "A valid class ID is required")
		return
	}

	res, err := h.DB.Exec("DELETE FROM class_teacher_assignments WHERE class_id = $1", classID)
	if err != nil {
		log.Printf("failed to remove class teacher assignment for class %d: %v", classID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to remove class teacher assignment")
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		writeJSONError(w, http.StatusNotFound, "No class teacher assignment found for this class")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":  "Class teacher assignment removed",
		"class_id": classID,
	})
}

// GetClassTeacherAssignments lists all class teacher assignments across the school.
func (h *ResultHandler) GetClassTeacherAssignments(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(`
		SELECT cta.id, cta.class_id, c.name, cta.teacher_id, t.full_name, t.employee_number,
		       COALESCE(cta.created_by, ''), cta.created_at
		FROM class_teacher_assignments cta
		JOIN classes  c ON c.id = cta.class_id
		JOIN teachers t ON t.id = cta.teacher_id
		ORDER BY c.id
	`)
	if err != nil {
		log.Printf("failed to query class teacher assignments: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load class teacher assignments")
		return
	}
	defer rows.Close()

	type classTeacherRow struct {
		ID             int    `json:"id"`
		ClassID        int    `json:"class_id"`
		ClassName      string `json:"class_name"`
		TeacherID      int    `json:"teacher_id"`
		TeacherName    string `json:"teacher_name"`
		EmployeeNumber string `json:"employee_number"`
		CreatedBy      string `json:"created_by"`
		CreatedAt      string `json:"created_at"`
	}

	list := make([]classTeacherRow, 0)
	for rows.Next() {
		var row classTeacherRow
		var createdAt interface{}
		if err := rows.Scan(&row.ID, &row.ClassID, &row.ClassName, &row.TeacherID, &row.TeacherName, &row.EmployeeNumber, &row.CreatedBy, &createdAt); err != nil {
			log.Printf("failed to scan class teacher assignment: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to load class teacher assignments")
			return
		}
		list = append(list, row)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(list)
}

// GetMyClass returns the class information and student roster for the calling class teacher.
func (h *ResultHandler) GetMyClass(w http.ResponseWriter, r *http.Request) {
	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "Only an authenticated teacher can view My Class")
		return
	}

	type assignedClass struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	assigned := []assignedClass{}
	assignmentRows, err := h.DB.QueryContext(r.Context(), `SELECT c.id,c.name FROM class_teacher_assignments a JOIN classes c ON c.id=a.class_id WHERE a.teacher_id=$1 ORDER BY c.name,c.id`, teacherID)
	if err != nil {
		writeJSONError(w, 503, "Assigned classes unavailable")
		return
	}
	for assignmentRows.Next() {
		var c assignedClass
		if err = assignmentRows.Scan(&c.ID, &c.Name); err != nil {
			break
		}
		assigned = append(assigned, c)
	}
	if err == nil {
		err = assignmentRows.Err()
	}
	assignmentRows.Close()
	if err != nil {
		writeJSONError(w, 503, "Assigned classes unavailable")
		return
	}
	if len(assigned) == 0 {
		writeJSONError(w, 403, "You are not assigned as a class teacher for any class")
		return
	}
	classID, className := assigned[0].ID, assigned[0].Name
	if raw := r.URL.Query().Get("class_id"); raw != "" {
		selected, e := strconv.Atoi(raw)
		found := false
		for _, c := range assigned {
			if c.ID == selected {
				classID = c.ID
				className = c.Name
				found = true
			}
		}
		if e != nil || !found {
			writeJSONError(w, 403, "This class register is not assigned to you")
			return
		}
	}

	// Fetch student roster strictly for this class
	rows, err := h.DB.Query(`
		SELECT s.id, s.full_name, s.reg_number, COALESCE(s.gender, ''), s.class, s.status,
		       EXISTS(SELECT 1 FROM results r WHERE r.student_id = s.id AND r.is_published = TRUE) AS has_published
		FROM students s
		WHERE s.class = $1 AND s.status = 'active'
		ORDER BY s.full_name
	`, className)
	if err != nil {
		log.Printf("failed to query students for class %s: %v", className, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load class roster")
		return
	}
	defer rows.Close()

	type rosterStudent struct {
		ID           int    `json:"id"`
		FullName     string `json:"full_name"`
		RegNumber    string `json:"reg_number"`
		Gender       string `json:"gender"`
		Class        string `json:"class"`
		Status       string `json:"status"`
		HasPublished bool   `json:"has_published_results"`
	}

	students := make([]rosterStudent, 0)
	for rows.Next() {
		var s rosterStudent
		if err := rows.Scan(&s.ID, &s.FullName, &s.RegNumber, &s.Gender, &s.Class, &s.Status, &s.HasPublished); err != nil {
			log.Printf("failed to scan student for My Class: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to read student roster")
			return
		}
		students = append(students, s)
	}

	if err := rows.Err(); err != nil {
		writeJSONError(w, 503, "Class roster unavailable")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"assigned_classes": assigned,
		"class_id":         classID,
		"class_name":       className,
		"student_count":    len(students),
		"students":         students,
	})
}

// GetTeacherRoleStatus returns the dynamic responsibilities for the calling teacher.
func (h *ResultHandler) GetTeacherRoleStatus(w http.ResponseWriter, r *http.Request) {
	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "Only a teacher can check teacher role status")
		return
	}

	var classID int
	var className string
	var isClassTeacher bool
	err := h.DB.QueryRow(`
		SELECT c.id, c.name
		FROM class_teacher_assignments cta
		JOIN classes c ON c.id = cta.class_id
		WHERE cta.teacher_id = $1
	`, teacherID).Scan(&classID, &className)
	if err == nil {
		isClassTeacher = true
	} else if err != sql.ErrNoRows {
		writeJSONError(w, 500, "Assignments unavailable")
		return
	}

	var subjectCount int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM teacher_assignments WHERE teacher_id = $1", teacherID).Scan(&subjectCount); err != nil {
		writeJSONError(w, 500, "Assignments unavailable")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"teacher_id":               teacherID,
		"is_class_teacher":         isClassTeacher,
		"class_teacher_class_id":   classID,
		"class_teacher_class_name": className,
		"is_subject_teacher":       subjectCount > 0,
		"subject_assignment_count": subjectCount,
		"can_publish_results":      false,
		"can_record_attendance":    isClassTeacher,
		"can_prepare_results":      isClassTeacher,
	})
}
