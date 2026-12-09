package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"school-backend/middleware"
	"school-backend/services"
	"strconv"
	"strings"
	"unicode/utf8"
)

type reviewScope struct {
	ClassID   int `json:"class_id"`
	SessionID int `json:"session_id"`
	TermID    int `json:"term_id"`
}
type reviewState struct {
	Status  string `json:"status"`
	Version int    `json:"version"`
	Note    string `json:"review_note"`
}

func workflowJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}
func RetiredAcademicWrite(w http.ResponseWriter, r *http.Request) {
	writeJSONError(w, 410, "This legacy workflow is retired. Class teachers prepare results in My class; the school office reviews and publishes them.")
}
func RetiredAdmissions(w http.ResponseWriter, r *http.Request) {
	writeJSONError(w, 410, "Student self-registration review is retired. Parents can register and sign in directly. Manage student records and child links from People.")
}

// Every class-result access is checked on the server, independently of menus.
func (h *ResultHandler) workflowAccess(w http.ResponseWriter, r *http.Request, s reviewScope, write bool) (string, int, bool) {
	role, _ := middleware.RoleFromContext(r)
	actor, _ := middleware.UserIDFromContext(r)
	if role != "teacher" && role != "admin" && role != "staff" {
		writeJSONError(w, 403, "Not permitted")
		return "", 0, false
	}
	if s.ClassID <= 0 || s.SessionID <= 0 || s.TermID <= 0 {
		writeJSONError(w, 400, "Select a class, session and term")
		return "", 0, false
	}
	var valid bool
	if err := h.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM terms WHERE id=$1 AND session_id=$2)`, s.TermID, s.SessionID).Scan(&valid); err != nil {
		writeJSONError(w, 500, "Academic context unavailable")
		return "", 0, false
	}
	if !valid {
		writeJSONError(w, 400, "Term does not belong to this session")
		return "", 0, false
	}
	tid := 0
	if role == "teacher" {
		var ok bool
		tid, ok = teacherIDFromRequest(h.DB, r)
		if !ok {
			writeJSONError(w, 403, "Teacher account required")
			return "", 0, false
		}
		yes, err := TeacherIsClassTeacher(h.DB, tid, s.ClassID)
		if err != nil {
			writeJSONError(w, 500, "Class assignment unavailable")
			return "", 0, false
		}
		if !yes {
			writeJSONError(w, 403, "Only the assigned class teacher may access class results")
			return "", 0, false
		}
		if write {
			var active bool
			if err := h.DB.QueryRowContext(r.Context(), `SELECT a.status='active' OR EXISTS(SELECT 1 FROM class_result_reviews v WHERE v.class_id=$2 AND v.session_id=a.id AND v.term_id=$3 AND v.status='returned' AND v.cohort_frozen) FROM academic_sessions a WHERE a.id=$1`, s.SessionID, s.ClassID, s.TermID).Scan(&active); err != nil || !active {
				writeJSONError(w, 409, "Teachers may prepare the active session, or a historical class explicitly returned by the office")
				return "", 0, false
			}
		}
	}
	return actor, tid, true
}
func scopeFromQuery(r *http.Request) reviewScope {
	q := r.URL.Query()
	a, _ := strconv.Atoi(q.Get("class_id"))
	b, _ := strconv.Atoi(q.Get("session_id"))
	c, _ := strconv.Atoi(q.Get("term_id"))
	return reviewScope{a, b, c}
}
func (h *ResultHandler) WorkflowContext(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "teacher" && role != "admin" && role != "staff" {
		writeJSONError(w, 403, "Not permitted")
		return
	}
	query := `SELECT id,name FROM classes ORDER BY name`
	args := []interface{}{}
	if role == "teacher" {
		tid, ok := teacherIDFromRequest(h.DB, r)
		if !ok {
			writeJSONError(w, 403, "Teacher required")
			return
		}
		query = `SELECT c.id,c.name FROM classes c JOIN class_teacher_assignments a ON a.class_id=c.id WHERE a.teacher_id=$1 ORDER BY c.name`
		args = []interface{}{tid}
	}
	rows, err := h.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeJSONError(w, 500, "Classes unavailable")
		return
	}
	classes := []map[string]interface{}{}
	for rows.Next() {
		var id int
		var name string
		if err = rows.Scan(&id, &name); err != nil {
			break
		}
		classes = append(classes, map[string]interface{}{"id": id, "name": name})
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		writeJSONError(w, 500, "Classes unavailable")
		return
	}
	workflowJSON(w, map[string]interface{}{"classes": classes, "office": role != "teacher"})
}
func (h *ResultHandler) workflowState(r *http.Request, s reviewScope) (reviewState, error) {
	v := reviewState{Status: "draft"}
	err := h.DB.QueryRowContext(r.Context(), `SELECT status,version,review_note FROM class_result_reviews WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, s.ClassID, s.SessionID, s.TermID).Scan(&v.Status, &v.Version, &v.Note)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return v, err
}
func (h *ResultHandler) WorkflowRoster(w http.ResponseWriter, r *http.Request) {
	s := scopeFromQuery(r)
	if _, _, ok := h.workflowAccess(w, r, s, false); !ok {
		return
	}
	state, err := h.workflowState(r, s)
	if err != nil {
		writeJSONError(w, 500, "Review state unavailable")
		return
	}
	list, expected, err := h.ResultService.ClassResultOverview(s.ClassID, s.SessionID, s.TermID)
	if err != nil {
		writeJSONError(w, 500, "Class roster unavailable")
		return
	}
	rows, err := h.DB.QueryContext(r.Context(), `SELECT rr.student_id FROM result_remarks rr JOIN result_workflow_pupils s ON s.student_id=rr.student_id AND s.session_id=rr.session_id AND s.term_id=rr.term_id WHERE s.class_id=$1 AND rr.session_id=$2 AND rr.term_id=$3 AND LENGTH(TRIM(rr.admin_remark))>0`, s.ClassID, s.SessionID, s.TermID)
	if err != nil {
		writeJSONError(w, 500, "Principal remark status unavailable")
		return
	}
	ready := map[int]bool{}
	for rows.Next() {
		var id int
		if err = rows.Scan(&id); err != nil {
			break
		}
		ready[id] = true
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		writeJSONError(w, 500, "Principal remark status unavailable")
		return
	}
	type pupil struct {
		services.ClassResultRow
		PrincipalRemarkReady bool `json:"principal_remark_ready"`
	}
	pupils := []pupil{}
	for _, item := range list {
		pupils = append(pupils, pupil{item, ready[item.StudentID]})
	}
	workflowJSON(w, map[string]interface{}{"students": pupils, "subjects_expected": expected, "state": state, "principal_remarks_complete": len(ready)})
}
func (h *ResultHandler) WorkflowStudent(w http.ResponseWriter, r *http.Request) {
	s := scopeFromQuery(r)
	if _, _, ok := h.workflowAccess(w, r, s, false); !ok {
		return
	}
	id, _ := strconv.Atoi(r.URL.Query().Get("student_id"))
	var valid bool
	if err := h.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM result_workflow_pupils s WHERE s.student_id=$1 AND s.class_id=$2 AND s.session_id=$3 AND s.term_id=$4)`, id, s.ClassID, s.SessionID, s.TermID).Scan(&valid); err != nil {
		writeJSONError(w, 500, "Student unavailable")
		return
	}
	if !valid {
		writeJSONError(w, 403, "Student is not in this class")
		return
	}
	d, err := h.ResultService.StudentTermResult(id, s.ClassID, s.SessionID, s.TermID)
	if err != nil {
		writeJSONError(w, 500, "Student result unavailable")
		return
	}
	var remark string
	err = h.DB.QueryRowContext(r.Context(), `SELECT teacher_remark FROM result_remarks WHERE student_id=$1 AND session_id=$2 AND term_id=$3`, id, s.SessionID, s.TermID).Scan(&remark)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeJSONError(w, 500, "Remark unavailable")
		return
	}
	state, err := h.workflowState(r, s)
	if err != nil {
		writeJSONError(w, 500, "Review state unavailable")
		return
	}
	workflowJSON(w, map[string]interface{}{"result": d, "teacher_remark": remark, "state": state})
}
func lockReview(tx *sql.Tx, s reviewScope) (reviewState, error) {
	v := reviewState{}
	_, err := tx.Exec(`INSERT INTO class_result_reviews(class_id,session_id,term_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, s.ClassID, s.SessionID, s.TermID)
	if err != nil {
		return v, err
	}
	err = tx.QueryRow(`SELECT status,version,review_note FROM class_result_reviews WHERE class_id=$1 AND session_id=$2 AND term_id=$3 FOR UPDATE`, s.ClassID, s.SessionID, s.TermID).Scan(&v.Status, &v.Version, &v.Note)
	return v, err
}
func reviewAudit(tx *sql.Tx, s reviewScope, actor, action string, version, student int, note string) error {
	_, err := tx.Exec(`INSERT INTO class_result_review_audit(class_id,session_id,term_id,actor_id,action,version,student_id,note) VALUES($1,$2,$3,$4,$5,$6,NULLIF($7,0),$8)`, s.ClassID, s.SessionID, s.TermID, actor, action, version, student, note)
	return err
}

type pupilMark struct {
	Subject string   `json:"subject"`
	CA      *float64 `json:"ca_score"`
	Exam    *float64 `json:"exam_score"`
}

func validPupilMark(m pupilMark) bool {
	return m.CA != nil && m.Exam != nil && !math.IsNaN(*m.CA) && !math.IsNaN(*m.Exam) && !math.IsInf(*m.CA, 0) && !math.IsInf(*m.Exam, 0) && *m.CA >= 0 && *m.CA <= 30 && *m.Exam >= 0 && *m.Exam <= 70
}
func (h *ResultHandler) SaveWorkflowStudent(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "teacher" {
		writeJSONError(w, 403, "Only the assigned class teacher may enter results")
		return
	}
	var q struct {
		reviewScope
		StudentID int         `json:"student_id"`
		Version   int         `json:"version"`
		Remark    string      `json:"teacher_remark"`
		Marks     []pupilMark `json:"marks"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		writeJSONError(w, 400, "Invalid result details")
		return
	}
	actor, tid, ok := h.workflowAccess(w, r, q.reviewScope, true)
	if !ok {
		return
	}
	q.Remark = strings.TrimSpace(q.Remark)
	if len(q.Marks) == 0 || len(q.Marks) > 100 || utf8.RuneCountInString(q.Remark) > 2000 {
		writeJSONError(w, 400, "Enter the configured subjects and a remark of at most 2000 characters")
		return
	}
	for _, m := range q.Marks {
		if !validPupilMark(m) {
			writeJSONError(w, 400, "Every subject requires CA 0–30 and exam 0–70; blank is not zero")
			return
		}
	}
	tx, err := h.DB.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		writeJSONError(w, 500, "Could not save result")
		return
	}
	defer tx.Rollback()
	state, err := lockReview(tx, q.reviewScope)
	if err != nil {
		writeJSONError(w, 500, "Review state unavailable")
		return
	}
	if state.Version != q.Version || state.Status == "submitted" || state.Status == "published" {
		writeJSONError(w, 409, "This class changed or is locked for review. Reload before editing.")
		return
	}
	var assigned int
	if err = tx.QueryRow(`SELECT teacher_id FROM class_teacher_assignments WHERE class_id=$1 AND teacher_id=$2 FOR SHARE`, q.ClassID, tid).Scan(&assigned); err != nil {
		writeJSONError(w, 403, "Class assignment changed")
		return
	}
	var class, session, term, reg string
	err = tx.QueryRow(`SELECT c.name,a.name,t.name,s.reg_number FROM result_workflow_pupils s JOIN classes c ON c.id=s.class_id JOIN academic_sessions a ON a.id=s.session_id JOIN terms t ON t.id=s.term_id WHERE s.student_id=$1 AND c.id=$2 AND a.id=$3 AND t.id=$4 FOR SHARE OF c,a,t`, q.StudentID, q.ClassID, q.SessionID, q.TermID).Scan(&class, &session, &term, &reg)
	if err != nil {
		writeJSONError(w, 403, "Student or academic context is no longer available for this class")
		return
	}
	rows, err := tx.Query(`SELECT subject FROM result_workflow_subjects WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, q.ClassID, q.SessionID, q.TermID)
	if err != nil {
		writeJSONError(w, 500, "Subjects unavailable")
		return
	}
	subjects := map[string]bool{}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			break
		}
		subjects[name] = true
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		writeJSONError(w, 500, "Subjects unavailable")
		return
	}
	if len(subjects) != len(q.Marks) {
		writeJSONError(w, 400, "Enter each configured subject exactly once")
		return
	}
	for _, m := range q.Marks {
		if !subjects[m.Subject] {
			writeJSONError(w, 400, "Unconfigured or duplicate subject")
			return
		}
		delete(subjects, m.Subject)
		total := h.ResultService.CalculateTotal(*m.CA, *m.Exam)
		grade := h.ResultService.CalculateGrade(total)
		res, e := tx.Exec(`INSERT INTO results(student_id,student_reg_number,subject,ca_score,exam_score,total_score,grade,remark,term,session,class,entered_by,updated_by,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$12,NOW()) ON CONFLICT(student_id,subject,session,term) DO UPDATE SET ca_score=EXCLUDED.ca_score,exam_score=EXCLUDED.exam_score,total_score=EXCLUDED.total_score,grade=EXCLUDED.grade,remark=EXCLUDED.remark,class=EXCLUDED.class,updated_by=EXCLUDED.updated_by,updated_at=NOW() WHERE results.is_published=FALSE`, q.StudentID, reg, m.Subject, *m.CA, *m.Exam, total, grade, h.ResultService.CalculateRemark(grade), term, session, class, scoreAuthorLabel(tid))
		if e != nil {
			writeJSONError(w, 500, "Could not save marks")
			return
		}
		n, e := res.RowsAffected()
		if e != nil || n != 1 {
			writeJSONError(w, 409, "A published result cannot be edited")
			return
		}
	}
	_, err = tx.Exec(`INSERT INTO result_remarks(student_id,session_id,term_id,teacher_remark,created_by,updated_by) VALUES($1,$2,$3,$4,$5,$5) ON CONFLICT(student_id,session_id,term_id) DO UPDATE SET teacher_remark=EXCLUDED.teacher_remark,admin_remark='',updated_by=EXCLUDED.updated_by,updated_at=NOW()`, q.StudentID, q.SessionID, q.TermID, q.Remark, actor)
	if err != nil {
		writeJSONError(w, 500, "Could not save remark")
		return
	}
	_, err = tx.Exec(`UPDATE class_result_reviews SET version=version+1 WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, q.ClassID, q.SessionID, q.TermID)
	if err == nil {
		err = reviewAudit(tx, q.reviewScope, actor, "student_saved", state.Version+1, q.StudentID, "")
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		log.Printf("class result save failed: %v", err)
		writeJSONError(w, 409, "Save not confirmed. Reload and retry.")
		return
	}
	workflowJSON(w, map[string]interface{}{"message": "Student result saved as a private draft", "version": state.Version + 1})
}
func (h *ResultHandler) TransitionWorkflow(w http.ResponseWriter, r *http.Request) {
	var q struct {
		reviewScope
		Version int    `json:"version"`
		Action  string `json:"action"`
		Note    string `json:"note"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		writeJSONError(w, 400, "Invalid review action")
		return
	}
	actor, tid, ok := h.workflowAccess(w, r, q.reviewScope, true)
	if !ok {
		return
	}
	role, _ := middleware.RoleFromContext(r)
	if (q.Action == "submit" && role != "teacher") || ((q.Action == "publish" || q.Action == "return" || q.Action == "unpublish") && role != "admin" && role != "staff") {
		writeJSONError(w, 403, "This action is not permitted for your role")
		return
	}
	if q.Action != "submit" && q.Action != "publish" && q.Action != "return" && q.Action != "unpublish" {
		writeJSONError(w, 400, "Unknown action")
		return
	}
	q.Note = strings.TrimSpace(q.Note)
	if utf8.RuneCountInString(q.Note) > 2000 || (q.Action == "return" && q.Note == "") {
		writeJSONError(w, 400, "Provide a correction note of up to 2000 characters")
		return
	}
	tx, err := h.DB.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		writeJSONError(w, 500, "Review unavailable")
		return
	}
	defer tx.Rollback()
	state, err := lockReview(tx, q.reviewScope)
	if err != nil {
		writeJSONError(w, 500, "Review unavailable")
		return
	}
	if state.Version != q.Version {
		writeJSONError(w, 409, "This class changed. Reload before continuing.")
		return
	}
	if role == "teacher" {
		var id int
		if tx.QueryRow(`SELECT teacher_id FROM class_teacher_assignments WHERE class_id=$1 AND teacher_id=$2 FOR SHARE`, q.ClassID, tid).Scan(&id) != nil {
			writeJSONError(w, 403, "Class assignment changed")
			return
		}
	}
	next := "submitted"
	switch q.Action {
	case "submit":
		if state.Status != "draft" && state.Status != "returned" {
			writeJSONError(w, 409, "This class is already submitted or published")
			return
		}
	case "return":
		next = "returned"
		if state.Status != "submitted" {
			writeJSONError(w, 409, "Only submitted classes can be returned")
			return
		}
	case "unpublish":
		if state.Status != "published" {
			writeJSONError(w, 409, "Only published classes can be unpublished")
			return
		}
		next = "submitted"
		if q.Note == "" {
			q.Note = "Unpublished by the school office — awaiting office review."
		}
	case "publish":
		next = "published"
		if state.Status != "submitted" {
			writeJSONError(w, 409, "Class teacher submission is required before office publication")
			return
		}
	}
	if q.Action == "submit" {
		if err = services.FreezeResultCohort(tx, q.ClassID, q.SessionID, q.TermID); err != nil {
			log.Printf("cohort freeze failed: %v", err)
			writeJSONError(w, 409, "Class membership changed. Reload and retry submission.")
			return
		}
	}
	if q.Action == "submit" || q.Action == "publish" {
		var missing int
		err = tx.QueryRow(`SELECT COUNT(*) FROM result_workflow_pupils s JOIN classes c ON c.id=s.class_id
 WHERE s.class_id=$1 AND s.session_id=$2 AND s.term_id=$3 AND (
 NOT EXISTS(SELECT 1 FROM result_workflow_subjects sub WHERE sub.class_id=$1 AND sub.session_id=$2 AND sub.term_id=$3)
 OR EXISTS(SELECT 1 FROM result_workflow_subjects sub WHERE sub.class_id=$1 AND sub.session_id=$2 AND sub.term_id=$3 AND NOT EXISTS(
 SELECT 1 FROM results r JOIN academic_sessions a ON a.name=r.session JOIN terms t ON t.name=r.term AND t.session_id=a.id
 WHERE r.student_id=s.student_id AND r.class=c.name AND r.subject=sub.subject AND a.id=$2 AND t.id=$3 AND r.ca_score BETWEEN 0 AND 30 AND r.exam_score BETWEEN 0 AND 70))
 OR NOT EXISTS(SELECT 1 FROM result_remarks rr WHERE rr.student_id=s.student_id AND rr.session_id=$2 AND rr.term_id=$3 AND LENGTH(TRIM(rr.teacher_remark))>0))`, q.ClassID, q.SessionID, q.TermID).Scan(&missing)
		if err != nil {
			writeJSONError(w, 500, "Completion check unavailable")
			return
		}
		var count int
		err = tx.QueryRow(`SELECT COUNT(*) FROM result_workflow_pupils WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, q.ClassID, q.SessionID, q.TermID).Scan(&count)
		if err != nil {
			writeJSONError(w, 500, "Roster unavailable")
			return
		}
		if count == 0 || missing > 0 {
			writeJSONError(w, 409, fmt.Sprintf("Complete marks and a teacher remark for every student in this result cohort before continuing (%d incomplete)", missing))
			return
		}
	}
	if q.Action == "publish" {
		var missing int
		err = tx.QueryRow(`SELECT COUNT(*) FROM result_workflow_pupils s WHERE s.class_id=$1 AND s.session_id=$2 AND s.term_id=$3 AND NOT EXISTS(SELECT 1 FROM result_remarks rr WHERE rr.student_id=s.student_id AND rr.session_id=$2 AND rr.term_id=$3 AND LENGTH(TRIM(rr.admin_remark))>0)`, q.ClassID, q.SessionID, q.TermID).Scan(&missing)
		if err != nil {
			writeJSONError(w, 500, "Principal remark check unavailable")
			return
		}
		if missing > 0 {
			writeJSONError(w, 409, fmt.Sprintf("Add and save the Principal’s remark for every student before publication (%d missing)", missing))
			return
		}
	}
	if q.Action == "unpublish" {
		// Revoke all class/term marks atomically with the review-state transition.
		// Preserve historical scores, publication metadata and positions.
		_, err = tx.Exec(`UPDATE result_publications SET status='compiled',updated_at=NOW() WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, q.ClassID, q.SessionID, q.TermID)
		if err == nil {
			_, err = tx.Exec(`UPDATE results r SET is_published=FALSE FROM classes c,academic_sessions a,terms t WHERE c.id=$1 AND a.id=$2 AND t.id=$3 AND t.session_id=a.id AND r.class=c.name AND r.session=a.name AND r.term=t.name`, q.ClassID, q.SessionID, q.TermID)
		}
		if err == nil {
			_, err = tx.Exec(`UPDATE parent_email_outbox SET release_state='suppressed',hold_reason='results withdrawn before email delivery' WHERE result_class_id=$1 AND result_session_id=$2 AND result_term_id=$3 AND status IN ('pending','failed') AND release_state<>'suppressed'`, q.ClassID, q.SessionID, q.TermID)
		}
		if err != nil {
			log.Printf("result unpublication failed: %v", err)
			writeJSONError(w, 409, "Could not unpublish. No change was confirmed; reload and retry.")
			return
		}
	}
	if q.Action == "publish" {
		if err = h.ResultService.PublishResultsInTransaction(tx, q.ClassID, q.SessionID, q.TermID, actor); err != nil {
			writeJSONError(w, 409, "Publication could not be completed. Check class completeness and retry.")
			return
		}
		if err = services.QueueResultParentNotifications(tx, q.ClassID, q.SessionID, q.TermID, state.Version+1); err != nil {
			log.Printf("result notification queue failed: %v", err)
			writeJSONError(w, 409, "Publication not confirmed. No results were released; reload and retry.")
			return
		}
	}
	_, err = tx.Exec(`UPDATE class_result_reviews SET status=$4::varchar,version=version+1,review_note=$5,submitted_by=CASE WHEN $7::varchar='submit' THEN $6 ELSE submitted_by END,submitted_at=CASE WHEN $7::varchar='submit' THEN NOW() ELSE submitted_at END,reviewed_by=CASE WHEN $7::varchar<>'submit' THEN $6 ELSE reviewed_by END,reviewed_at=CASE WHEN $7::varchar<>'submit' THEN NOW() ELSE reviewed_at END WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, q.ClassID, q.SessionID, q.TermID, next, q.Note, actor, q.Action)
	if err == nil {
		err = reviewAudit(tx, q.reviewScope, actor, q.Action, state.Version+1, 0, q.Note)
	}
	if err == nil {
		err = services.QueueResultPortalNotifications(tx, q.ClassID, q.SessionID, q.TermID, state.Version+1, q.Action)
	}

	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		log.Printf("class result transition failed: %v", err)
		writeJSONError(w, 409, "Action not confirmed. Reload and retry.")
		return
	}
	message := "Class results " + next
	if q.Action == "unpublish" {
		message = "Results unpublished and hidden from parents. Returned to office review; teacher editing remains locked."
	}
	workflowJSON(w, map[string]string{"message": message, "status": next})
}
func (h *ResultHandler) OwnTeacherAttendance(w http.ResponseWriter, r *http.Request) {
	tid, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, 403, "Teacher required")
		return
	}
	rows, err := h.DB.QueryContext(r.Context(), `SELECT attendance_date::text FROM teacher_attendance WHERE teacher_id=$1 ORDER BY attendance_date DESC`, tid)
	if err != nil {
		writeJSONError(w, 500, "Attendance unavailable")
		return
	}
	defer rows.Close()
	dates := []string{}
	for rows.Next() {
		var d string
		if rows.Scan(&d) != nil {
			writeJSONError(w, 500, "Attendance unavailable")
			return
		}
		dates = append(dates, d)
	}
	if rows.Err() != nil {
		writeJSONError(w, 500, "Attendance unavailable")
		return
	}
	workflowJSON(w, map[string]interface{}{"dates": dates})
}
