package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"school-backend/middleware"
	"strings"
	"unicode/utf8"
)

// SavePrincipalRemark shares the class-review row lock with score saves,
// submission, publication and unpublication. Published remarks cannot be edited
// behind parents' backs: unpublish first, then review and publish again.
func (h *ResultHandler) SavePrincipalRemark(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" && role != "staff" {
		writeJSONError(w, 403, "Only admin or admin staff can add the Principal’s remark")
		return
	}
	var q struct {
		reviewScope
		StudentID int    `json:"student_id"`
		Version   int    `json:"version"`
		Remark    string `json:"remark"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		writeJSONError(w, 400, "Invalid Principal remark details")
		return
	}
	q.Remark = strings.TrimSpace(q.Remark)
	if q.StudentID <= 0 || q.Remark == "" || utf8.RuneCountInString(q.Remark) > 2000 {
		writeJSONError(w, 400, "Select a student and enter a Principal’s remark of 1–2000 characters")
		return
	}
	actor, _, ok := h.workflowAccess(w, r, q.reviewScope, false)
	if !ok {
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
		writeJSONError(w, 500, "Review state unavailable")
		return
	}
	if state.Version != q.Version {
		writeJSONError(w, 409, "This class changed. Reload before saving the Principal’s remark.")
		return
	}
	if state.Status != "submitted" {
		writeJSONError(w, 409, "Principal remarks can be saved only during office review. A teacher must submit first; published results must be unpublished before editing.")
		return
	}
	var id int
	err = tx.QueryRow(`SELECT s.student_id FROM result_workflow_pupils s WHERE s.student_id=$1 AND s.class_id=$2 AND s.session_id=$3 AND s.term_id=$4`, q.StudentID, q.ClassID, q.SessionID, q.TermID).Scan(&id)
	if err == sql.ErrNoRows {
		writeJSONError(w, 403, "Student is not in this result cohort")
		return
	}
	if err != nil {
		writeJSONError(w, 500, "Student could not be checked")
		return
	}
	_, err = tx.Exec(`INSERT INTO result_remarks(student_id,session_id,term_id,admin_remark,created_by,updated_by) VALUES($1,$2,$3,$4,$5,$5) ON CONFLICT(student_id,session_id,term_id) DO UPDATE SET admin_remark=EXCLUDED.admin_remark,updated_by=EXCLUDED.updated_by,updated_at=NOW()`, q.StudentID, q.SessionID, q.TermID, q.Remark, actor)
	if err == nil {
		_, err = tx.Exec(`UPDATE class_result_reviews SET version=version+1 WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, q.ClassID, q.SessionID, q.TermID)
	}
	if err == nil {
		err = reviewAudit(tx, q.reviewScope, actor, "principal_remark_saved", state.Version+1, q.StudentID, "")
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		log.Printf("Principal remark save failed: %v", err)
		writeJSONError(w, 409, "Save not confirmed. Your remark was not confirmed; reload and check before retrying.")
		return
	}
	workflowJSON(w, map[string]interface{}{"message": "Principal’s remark saved for office review", "version": state.Version + 1, "admin_remark": q.Remark})
}
