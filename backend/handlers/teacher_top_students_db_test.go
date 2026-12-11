package handlers

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"

	"school-backend/middleware"
)

func TestDBTeacherTopStudentsScopeRankingTiesAndPublication(t *testing.T) {
	db := migratedDB(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	integer := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := db.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	cid := integer(`SELECT id FROM classes WHERE name='Primary 4'`)
	sid := integer(`SELECT id FROM academic_sessions WHERE status='active' LIMIT 1`)
	term := integer(`SELECT id FROM terms WHERE session_id=$1 AND status='active' LIMIT 1`, sid)
	tid := insertActivationTeacher(t, db, "class-teacher@example.invalid")
	other := insertActivationTeacher(t, db, "subject-teacher@example.invalid")
	subject := integer(`INSERT INTO subjects(name) VALUES('Mathematics') ON CONFLICT(name) DO UPDATE SET name=EXCLUDED.name RETURNING id`)
	exec(`INSERT INTO teacher_assignments(teacher_id,class_id,subject_id) VALUES($1,$2,$3)`, other, cid, subject)
	exec(`INSERT INTO class_teacher_assignments(class_id,teacher_id) VALUES($1,$2)`, cid, tid)
	exec(`INSERT INTO class_result_reviews(class_id,session_id,term_id,status,version,cohort_frozen) VALUES($1,$2,$3,'published',1,TRUE)`, cid, sid, term)
	exec(`INSERT INTO result_cohort_subjects VALUES($1,$2,$3,'Mathematics'),($1,$2,$3,'English Language')`, cid, sid, term)
	var ids []int
	scores := []int{95, 90, 90, 85, 80, 80, 70}
	for i, score := range scores {
		id := insertPendingStudent(t, db, fmt.Sprintf("leader-%d@example.invalid", i))
		ids = append(ids, id)
		exec(`UPDATE students SET full_name=$2,class='Primary 4',status='active' WHERE id=$1`, id, fmt.Sprintf("Ranked Pupil %d", i+1))
		exec(`INSERT INTO result_cohort_students SELECT $1,$2,$3,id,full_name,reg_number FROM students WHERE id=$4`, cid, sid, term, id)
		exec(`INSERT INTO results(student_id,subject,ca_score,exam_score,total_score,class,session,term,is_published) SELECT $4,sub,30,$5-30,$5,c.name,a.name,t.name,TRUE FROM classes c CROSS JOIN academic_sessions a CROSS JOIN terms t CROSS JOIN (VALUES('Mathematics'),('English Language')) subjects(sub) WHERE c.id=$1 AND a.id=$2 AND t.id=$3`, cid, sid, term, id, score)
	}
	h := &ResultHandler{DB: db}
	type response struct {
		State string              `json:"state"`
		Items []teacherTopStudent `json:"items"`
	}
	get := func(teacher, class, session, termID, want int) response {
		t.Helper()
		rec := httptest.NewRecorder()
		req := middleware.WithIdentity(httptest.NewRequest("GET", fmt.Sprintf("/result/class-top-students?class_id=%d&session_id=%d&term_id=%d&teacher_id=%d", class, session, termID, tid), nil), fmt.Sprint(teacher), "teacher")
		h.TeacherTopStudents(rec, req)
		if rec.Code != want {
			t.Fatalf("got %d want %d: %s", rec.Code, want, rec.Body.String())
		}
		var result response
		if want == 200 {
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	before := integer(`SELECT COUNT(*) FROM results`)
	result := get(tid, cid, sid, term, 200)
	if len(result.Items) != 6 {
		t.Fatalf("ties at fifth place excluded: %+v", result.Items)
	}
	for i, want := range []int{1, 2, 2, 4, 5, 5} {
		if result.Items[i].Rank != want || result.Items[i].Average != float64(scores[i]) || result.Items[i].Subjects != 2 {
			t.Fatalf("ranking mismatch: %+v", result.Items)
		}
	}
	// Frozen result cohorts survive promotions/current-roll changes.
	exec(`UPDATE students SET class='Primary 5',status='graduated' WHERE id=$1`, ids[0])
	if get(tid, cid, sid, term, 200).Items[0].StudentID != ids[0] {
		t.Fatal("historical cohort was replaced by current class")
	}
	// Current subject assignments alone cannot access class-wide leaders.
	get(other, cid, sid, term, 403)
	get(tid, cid+10000, sid, term, 403)
	get(tid, cid, sid+10000, term, 403)
	for _, state := range []string{"draft", "submitted", "returned"} {
		exec(`UPDATE class_result_reviews SET status=$4 WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, cid, sid, term, state)
		if len(get(tid, cid, sid, term, 200).Items) != 0 {
			t.Fatal("unpublished scores leaked", state)
		}
	}
	exec(`UPDATE class_result_reviews SET status='published' WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, cid, sid, term)
	// Even a low-ranked pupil's missing publication must prevent skewed ranking.
	exec(`UPDATE results SET is_published=FALSE WHERE student_id=$1 AND subject='Mathematics'`, ids[6])
	if len(get(tid, cid, sid, term, 200).Items) != 0 {
		t.Fatal("partially published class ranked")
	}
	exec(`UPDATE results SET is_published=TRUE WHERE student_id=$1`, ids[6])
	exec(`DELETE FROM class_teacher_assignments WHERE class_id=$1`, cid)
	get(tid, cid, sid, term, 403)
	if integer(`SELECT COUNT(*) FROM results`) != before {
		t.Fatal("read endpoint mutated results")
	}
}
