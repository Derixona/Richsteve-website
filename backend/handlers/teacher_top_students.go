package handlers

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"

	"school-backend/middleware"
)

type teacherTopStudent struct {
	StudentID int     `json:"student_id"`
	Name      string  `json:"name"`
	Average   float64 `json:"average"`
	Subjects  int     `json:"subjects"`
	Rank      int     `json:"rank"`
}

// TeacherTopStudents is a read-only, class-teacher-only projection. The same
// snapshot checks the live assignment, publication state and frozen cohort.
// No pupil photographs, draft scores or client-supplied teacher IDs are used.
func (h *ResultHandler) TeacherTopStudents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	role, _ := middleware.RoleFromContext(r)
	user, _ := middleware.UserIDFromContext(r)
	teacherID, err := strconv.Atoi(user)
	if role != "teacher" || err != nil || teacherID <= 0 {
		writeJSONError(w, 403, "Class teacher account required")
		return
	}
	scope := scopeFromQuery(r)
	if scope.ClassID <= 0 || scope.SessionID <= 0 || scope.TermID <= 0 {
		writeJSONError(w, 400, "Select a class, session and term")
		return
	}
	fail := func(err error) {
		if r.Context().Err() != nil {
			return
		}
		log.Printf("event=teacher_top_students_failure")
		writeJSONError(w, 503, "Top students could not be loaded. Please try again.")
	}
	tx, err := h.DB.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		fail(err)
		return
	}
	defer tx.Rollback()
	var className, sessionName, termName, state string
	err = tx.QueryRowContext(r.Context(), teacherTopScopeQuery, scope.ClassID, scope.SessionID, scope.TermID, teacherID).Scan(&className, &sessionName, &termName, &state)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSONError(w, 403, "An assigned class and matching academic session and term are required")
		return
	}
	if err != nil {
		fail(err)
		return
	}
	items := []teacherTopStudent{}
	if state == "published" {
		rows, e := tx.QueryContext(r.Context(), teacherTopRankQuery, scope.ClassID, scope.SessionID, scope.TermID)
		if e != nil {
			fail(e)
			return
		}
		for rows.Next() {
			var item teacherTopStudent
			if err = rows.Scan(&item.StudentID, &item.Name, &item.Average, &item.Subjects, &item.Rank); err != nil {
				rows.Close()
				fail(err)
				return
			}
			items = append(items, item)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			fail(err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		fail(err)
		return
	}
	workflowJSON(w, map[string]any{"class_id": scope.ClassID, "session_id": scope.SessionID, "term_id": scope.TermID, "class_name": className, "session_name": sessionName, "term_name": termName, "state": state, "items": items})
}

const teacherTopScopeQuery = `SELECT c.name,a.name,t.name,COALESCE(v.status,'draft')
 FROM class_teacher_assignments cta
 JOIN teachers teacher ON teacher.id=cta.teacher_id AND teacher.role='teacher'
 JOIN classes c ON c.id=cta.class_id
 JOIN academic_sessions a ON a.id=$2
 JOIN terms t ON t.id=$3 AND t.session_id=a.id
 LEFT JOIN class_result_reviews v ON v.class_id=c.id AND v.session_id=a.id AND v.term_id=t.id
 WHERE c.id=$1 AND cta.teacher_id=$4`

// Rank on the same unrounded average and competition-rank convention as reports
// (1,2,2,4). All ties at fifth place are retained rather than excluding a pupil
// arbitrarily. A damaged/partly published cohort fails closed: no leaderboard.
const teacherTopRankQuery = `WITH expected AS (
 SELECT subject FROM result_workflow_subjects WHERE class_id=$1 AND session_id=$2 AND term_id=$3
), cohort AS (
 SELECT student_id,full_name FROM result_workflow_pupils WHERE class_id=$1 AND session_id=$2 AND term_id=$3
), averages AS (
 SELECT p.student_id,p.full_name,AVG(r.total_score) AS average,COUNT(*)::integer AS subjects
 FROM cohort p JOIN results r ON r.student_id=p.student_id
 JOIN classes c ON c.id=$1 AND r.class=c.name
 JOIN academic_sessions a ON a.id=$2 AND r.session=a.name
 JOIN terms t ON t.id=$3 AND t.session_id=a.id AND r.term=t.name
 JOIN expected e ON e.subject=r.subject
 WHERE r.is_published=TRUE
 GROUP BY p.student_id,p.full_name
 HAVING COUNT(*)=(SELECT COUNT(*) FROM expected) AND COUNT(*)>0
), ranked AS (
 SELECT *,RANK() OVER(ORDER BY average DESC)::integer AS rank FROM averages
)
 SELECT student_id,full_name,average,subjects,rank FROM ranked
 WHERE rank<=5 AND NOT EXISTS(SELECT 1 FROM cohort p WHERE NOT EXISTS(SELECT 1 FROM averages a WHERE a.student_id=p.student_id))
 ORDER BY average DESC,student_id`
