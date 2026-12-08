package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"school-backend/database"
	"school-backend/middleware"
	"school-backend/services"
)

// Real SQL regression for the audit: the public router journey is tested in
// audit_workflow_db_test.go; this fixture additionally exercises historical
// cohorts, concurrency, replay safety and the durable delivery worker.
func TestDBHistoricalCohortPromotionAndParentDelivery(t *testing.T) {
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
	text := func(q string, args ...any) string {
		t.Helper()
		var s string
		if err := db.QueryRow(q, args...).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	cid := integer(`SELECT id FROM classes WHERE name='Primary 4'`)
	sid := integer(`SELECT id FROM academic_sessions WHERE status='active' LIMIT 1`)
	term := integer(`SELECT id FROM terms WHERE session_id=$1 AND status='active'`, sid)
	session := text(`SELECT name FROM academic_sessions WHERE id=$1`, sid)
	exec(`DELETE FROM class_subjects WHERE class_id=$1`, cid)
	exec(`INSERT INTO class_subjects(class_id,subject_id) SELECT $1,id FROM subjects ORDER BY id LIMIT 2`, cid)
	tid := insertActivationTeacher(t, db, "class@example.invalid")
	exec(`INSERT INTO class_teacher_assignments(class_id,teacher_id) VALUES($1,$2)`, cid, tid)
	pupils := []int{}
	for i := 0; i < 2; i++ {
		pupils = append(pupils, integer(`INSERT INTO students(full_name,email,reg_number,user_name,password_hashed,class,session,status,is_active,is_first_login) VALUES($1,'',$2,$2,'sealed','Primary 4',$3,'active',TRUE,FALSE) RETURNING id`, fmt.Sprintf("Historical Pupil %d", i), fmt.Sprintf("HIST-%d", i), session))
	}
	parent := integer(`INSERT INTO parents(full_name,email,user_name,password_hashed,phone_number,status,is_active,is_first_login) VALUES('Parent','parent@example.invalid','parent','sealed','08031234567','active',TRUE,FALSE) RETURNING id`)
	pending := integer(`INSERT INTO parents(full_name,email,user_name,password_hashed,status,is_active,is_first_login) VALUES('Unverified','unverified@example.invalid','unverified','sealed','active',TRUE,FALSE) RETURNING id`)
	phoneOnly := integer(`INSERT INTO parents(full_name,email,user_name,password_hashed,status,is_active,is_first_login) VALUES('Phone only','','phone-only','sealed','active',TRUE,FALSE) RETURNING id`)
	for _, id := range pupils {
		exec(`INSERT INTO parent_children(parent_id,student_id,verification_status) VALUES($1,$2,'verified'),($3,$2,'pending_verification'),($4,$2,'verified')`, parent, id, pending, phoneOnly)
	}
	h := NewResultHandler(db)
	scope := map[string]any{"class_id": cid, "session_id": sid, "term_id": term}
	query := fmt.Sprintf("?class_id=%d&session_id=%d&term_id=%d", cid, sid, term)
	call := func(handler http.HandlerFunc, role, user, method, path string, data map[string]any, want int) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(data)
		r := middleware.WithIdentity(httptest.NewRequest(method, path, strings.NewReader(string(body))), user, role)
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != want {
			t.Fatalf("%s %s %s got %d want %d: %s", role, method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	roster := func() map[string]any {
		t.Helper()
		w := call(h.WorkflowRoster, "staff", "admin_staff", "GET", "/result/workflow/roster"+query, nil, 200)
		var data map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	version := func() int { return int(roster()["state"].(map[string]any)["version"].(float64)) }
	payload := func(extra map[string]any) map[string]any {
		d := map[string]any{}
		for k, v := range scope {
			d[k] = v
		}
		d["version"] = version()
		for k, v := range extra {
			d[k] = v
		}
		return d
	}
	transition := func(action, role, user string, want int) {
		call(h.TransitionWorkflow, role, user, "POST", "/result/workflow/transition", payload(map[string]any{"action": action, "note": "Correct the individual comment."}), want)
	}
	marks := []map[string]any{}
	rows, err := db.Query(`SELECT sub.name FROM subjects sub JOIN class_subjects cs ON cs.subject_id=sub.id WHERE cs.class_id=$1 ORDER BY sub.name`, cid)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		marks = append(marks, map[string]any{"subject": name, "ca_score": 25, "exam_score": 60})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		t.Fatal(err)
	}
	save := func(id, want int) {
		call(h.SaveWorkflowStudent, "teacher", fmt.Sprint(tid), "POST", "/result/workflow/student", payload(map[string]any{"student_id": id, "teacher_remark": "Individual teacher remark.", "marks": marks}), want)
	}
	remark := func(id int) {
		call(h.SavePrincipalRemark, "staff", "admin_staff", "POST", "/result/workflow/principal-remark", payload(map[string]any{"student_id": id, "remark": "Principal reviewed this pupil."}), 200)
	}
	for _, id := range pupils {
		save(id, 200)
	}
	transition("submit", "teacher", fmt.Sprint(tid), 200)
	if integer(`SELECT COUNT(*) FROM result_cohort_students WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, cid, sid, term) != 2 {
		t.Fatal("cohort not frozen")
	}
	transition("publish", "staff", "admin_staff", 409)
	for _, id := range pupils {
		remark(id)
	}
	transition("publish", "staff", "admin_staff", 200)
	if integer(`SELECT COUNT(*) FROM parent_email_outbox WHERE event_type='result_published'`) != 2 {
		t.Fatal("expected only eligible linked email parent, without student email")
	}
	before := text(`SELECT md5(string_agg(row_to_json(r)::text,',' ORDER BY id)) FROM results r`)
	call(h.DeleteResult, "admin", "admin", "DELETE", "/result/1", nil, 410)
	if text(`SELECT md5(string_agg(row_to_json(r)::text,',' ORDER BY id)) FROM results r`) != before {
		t.Fatal("retired delete changed a published result")
	}
	// Withdraw before delivery: no queued announcement can be released accidentally.
	transition("unpublish", "staff", "admin_staff", 200)
	if integer(`SELECT COUNT(*) FROM parent_email_outbox WHERE release_state='suppressed'`) != 2 {
		t.Fatal("withdrawal did not suppress pending result announcements")
	}
	save(pupils[0], 409)
	destination := integer(`INSERT INTO academic_sessions(name,status) VALUES('2027/2028 audit','inactive') RETURNING id`)
	promote := NewPromotionHandler(db)
	promotionBody := map[string]any{"student_ids": []int{pupils[0], pupils[0], pupils[1]}, "academic_session_id": destination, "expected_class": "Primary 4"}
	// Concurrent identical requests serialize on pupil rows; only one moves them.
	var wg sync.WaitGroup
	responses := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, _ := json.Marshal(promotionBody)
			w := httptest.NewRecorder()
			promote.PromoteStudents(w, middleware.WithIdentity(httptest.NewRequest("POST", "/promotion/promote", strings.NewReader(string(b))), "admin", "admin"))
			responses <- w.Code
		}()
	}
	wg.Wait()
	close(responses)
	for code := range responses {
		if code != 200 {
			t.Fatalf("concurrent replay response %d", code)
		}
	}
	for _, id := range pupils {
		if text(`SELECT class||':'||session FROM students WHERE id=$1`, id) != "Primary 5:2027/2028 audit" {
			t.Fatal("promotion replay/session mismatch")
		}
	}
	if integer(`SELECT COUNT(*) FROM promotion_history WHERE academic_session_id=$1`, destination) != 2 {
		t.Fatal("duplicate promotion history")
	}
	if len(roster()["students"].([]any)) != 2 {
		t.Fatal("historical pupils disappeared after promotion")
	}
	// Another curriculum and another enrollee must not rewrite the frozen term.
	exec(`DELETE FROM class_subjects WHERE class_id=$1`, cid)
	exec(`INSERT INTO students(full_name,email,reg_number,user_name,password_hashed,class,session,status,is_active,is_first_login) VALUES('New intake','','NEW-INTAKE','NEW-INTAKE','sealed','Primary 4','2027/2028 audit','active',TRUE,FALSE)`)
	detail := call(h.WorkflowStudent, "staff", "admin_staff", "GET", "/result/workflow/student"+query+fmt.Sprintf("&student_id=%d", pupils[0]), nil, 200)
	var d struct {
		Result services.StudentTermResult `json:"result"`
	}
	if err = json.Unmarshal(detail.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Result.Subjects) != 2 || d.Result.ClassSize != 2 {
		t.Fatalf("historical subjects/size changed: %+v", d.Result)
	}
	remark(pupils[0])
	exec(`CREATE FUNCTION reject_result_mail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic queue outage'; END $$`)
	exec(`CREATE TRIGGER reject_result_mail BEFORE INSERT ON parent_email_outbox FOR EACH ROW EXECUTE FUNCTION reject_result_mail()`)
	transition("publish", "staff", "admin_staff", 409)
	if integer(`SELECT COUNT(*) FROM results WHERE is_published`) != 0 || roster()["state"].(map[string]any)["status"] != "submitted" {
		t.Fatal("queue failure partly published the class")
	}
	exec(`DROP TRIGGER reject_result_mail ON parent_email_outbox`)
	transition("publish", "staff", "admin_staff", 200)
	// An old, inactive session is writable only after an explicit office return.
	exec(`UPDATE academic_sessions SET status='inactive' WHERE id=$1`, sid)
	transition("unpublish", "admin", "admin", 200)
	save(pupils[0], 409)
	transition("return", "staff", "admin_staff", 200)
	save(pupils[0], 200)
	if text(`SELECT admin_remark FROM result_remarks WHERE student_id=$1 AND session_id=$2 AND term_id=$3`, pupils[0], sid, term) != "" {
		t.Fatal("teacher correction retained stale Principal approval")
	}
	transition("submit", "teacher", fmt.Sprint(tid), 200)
	transition("publish", "staff", "admin_staff", 409)
	remark(pupils[0])
	transition("publish", "admin", "admin", 200)
	// Queue failure rolls publication back; delivery failure does not undo it.
	var sends int
	old := sendGuardianEmail
	t.Cleanup(func() { sendGuardianEmail = old })

	// If withdrawal/revocation already owns a review lock, the worker must not
	// reverse its lock order or contact the provider with stale eligibility.
	block, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = block.Exec(`SELECT 1 FROM class_result_reviews WHERE class_id=$1 AND session_id=$2 AND term_id=$3 FOR UPDATE`, cid, sid, term); err != nil {
		t.Fatal(err)
	}
	sendGuardianEmail = func(_, _, _ string) error { t.Fatal("provider called while office review was locked"); return nil }
	if deliverOneOutboxMessage(context.Background(), db) {
		t.Fatal("locked withdrawal scope was delivered")
	}
	if err = block.Rollback(); err != nil {
		t.Fatal(err)
	}
	sendGuardianEmail = func(_, _, _ string) error { return fmt.Errorf("provider offline") }
	runNotificationPass(context.Background(), db)
	if integer(`SELECT COUNT(*) FROM parent_email_outbox WHERE last_error<>'' AND attempts=1 AND release_state='released'`) != 1 {
		t.Fatal("failure not retained for retry")
	}

	reviewHandler := &NotificationOutboxHandler{DB: db}
	listed := call(reviewHandler.ListForReview, "admin", "admin", "GET", "/api/notification-queue", nil, 200)
	if !strings.Contains(listed.Body.String(), "provider offline") || !strings.Contains(listed.Body.String(), "parent@example.invalid") {
		t.Fatal("first delivery failure was not visible to the office", listed.Body.String())
	}
	call(reviewHandler.ListForReview, "staff", "admin_staff", "GET", "/api/notification-queue", nil, 403)
	if roster()["state"].(map[string]any)["status"] != "published" {
		t.Fatal("mail failure reversed publication")
	}
	exec(`UPDATE parent_email_outbox SET next_attempt_at=NOW()-INTERVAL '1 second' WHERE release_state='released'`)
	sendGuardianEmail = func(to, subject, body string) error {
		if to != "parent@example.invalid" || !strings.Contains(body, "parent portal") || strings.Contains(body, "85") {
			t.Fatal("incorrect recipient/body")
		}
		sends++
		return nil
	}
	runNotificationPass(context.Background(), db)
	runNotificationPass(context.Background(), db)
	if sends != 2 {
		t.Fatalf("retry sent %d emails, want 2", sends)
	}
	// Revocation after queueing must suppress even an administrator-released item.
	transition("unpublish", "staff", "admin_staff", 200)
	transition("publish", "staff", "admin_staff", 200)
	exec(`UPDATE parent_children SET verification_status='revoked' WHERE parent_id=$1`, parent)
	runNotificationPass(context.Background(), db)
	if sends != 2 {
		t.Fatal("revoked parent received a result email")
	}

	// Frozen snapshots also survive subsequent transfer and graduation; stored
	// pupil records are retained, not deleted from historical result membership.
	exec(`UPDATE students SET status='transferred',class='TRANSFERRED' WHERE id=$1`, pupils[0])
	exec(`UPDATE students SET status='graduated',class='GRADUATED' WHERE id=$1`, pupils[1])
	if len(roster()["students"].([]any)) != 2 {
		t.Fatal("transfer/graduation stranded historical review")
	}
	for _, id := range pupils {
		call(h.WorkflowStudent, "staff", "admin_staff", "GET", "/result/workflow/student"+query+fmt.Sprintf("&student_id=%d", id), nil, 200)
	}
	// Published scalar marks remain identical despite promotion and curriculum edits.
	if integer(`SELECT COUNT(*) FROM results WHERE ca_score=25 AND exam_score=60 AND is_published`) != 4 {
		t.Fatal("historical marks were lost or rewritten")
	}
}

func TestDBCohortMigrationPreservesMovedPupilsAndLegacyHistory(t *testing.T) {
	db := migratedDBThrough(t, "041")
	integer := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := db.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	text := func(q string, args ...any) string {
		t.Helper()
		var s string
		if err := db.QueryRow(q, args...).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	cid := integer(`SELECT id FROM classes WHERE name='Primary 4'`)
	sid := integer(`SELECT id FROM academic_sessions WHERE status='active' LIMIT 1`)
	term := integer(`SELECT id FROM terms WHERE session_id=$1 AND status='active'`, sid)
	session := text(`SELECT name FROM academic_sessions WHERE id=$1`, sid)
	child := integer(`INSERT INTO students(full_name,email,reg_number,user_name,password_hashed,class,session,status,is_active,avatar_path,academic_result_path) VALUES('Moved Pupil','','MOVED','MOVED','sealed','Primary 5',$1,'active',TRUE,'old-private-photo.png','old-private-result.pdf') RETURNING id`, session)
	exec(`INSERT INTO results(student_id,student_reg_number,subject,ca_score,exam_score,total_score,grade,remark,term,session,class,is_published) SELECT $1,'MOVED','Historical Maths',25,60,85,'A','Excellent',name,$2,'Primary 4',TRUE FROM terms WHERE id=$3`, child, session, term)
	exec(`INSERT INTO class_result_reviews(class_id,session_id,term_id,status) VALUES($1,$2,$3,'published')`, cid, sid, term)
	exec(`INSERT INTO promotion_history(student_id,previous_class,new_class,academic_session_id,promoted_by,status) VALUES($1,'Primary 4','Primary 5',$2,'admin','promoted'),($1,'Primary 5','Primary 6',$2,'admin','promoted')`, child, sid)
	pupilBefore := text(`SELECT row_to_json(s)::text FROM students s WHERE id=$1`, child)
	marksBefore := text(`SELECT row_to_json(r)::text FROM results r WHERE student_id=$1`, child)
	if err := database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	if err := database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	if pupilBefore != text(`SELECT row_to_json(s)::text FROM students s WHERE id=$1`, child) || marksBefore != text(`SELECT row_to_json(r)::text FROM results r WHERE student_id=$1`, child) {
		t.Fatal("migration changed existing records/files/marks")
	}
	if integer(`SELECT COUNT(*) FROM result_cohort_students WHERE student_id=$1 AND class_id=$2`, child, cid) != 1 {
		t.Fatal("moved pupil not backfilled")
	}
	if text(`SELECT subject FROM result_cohort_subjects WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, cid, sid, term) != "Historical Maths" {
		t.Fatal("historical curriculum replaced by current subjects")
	}
	if integer(`SELECT COUNT(*) FROM promotion_history WHERE student_id=$1`, child) != 2 || integer(`SELECT COUNT(*) FROM promotion_operations WHERE student_id=$1`, child) != 1 {
		t.Fatal("legacy history not preserved and deduplicated in replay ledger")
	}
	if integer(`SELECT COUNT(*) FROM schema_migrations`) != 42 {
		t.Fatal("migration not ledgered exactly once")
	}
}

func TestDBPromotionRollsBackWholeBatchOnChangedSourceOrHistoryFailure(t *testing.T) {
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
	destination := integer(`INSERT INTO academic_sessions(name,status) VALUES('2028/2029 audit','inactive') RETURNING id`)
	ids := []int{}
	for i := 0; i < 2; i++ {
		ids = append(ids, integer(`INSERT INTO students(full_name,email,reg_number,user_name,password_hashed,class,session,status,is_active) VALUES('Batch Pupil','',$1,$1,'sealed',$2,'2026/2027','active',TRUE) RETURNING id`, fmt.Sprintf("BATCH-%d", i), []string{"Primary 4", "Primary 6"}[i]))
	}
	h := NewPromotionHandler(db)
	promote := func(session int, source string, want int) {
		b, _ := json.Marshal(map[string]any{"student_ids": ids, "academic_session_id": session, "expected_class": source})
		w := httptest.NewRecorder()
		h.PromoteStudents(w, middleware.WithIdentity(httptest.NewRequest("POST", "/promotion/promote", strings.NewReader(string(b))), "admin", "admin"))
		if w.Code != want {
			t.Fatalf("%d want %d: %s", w.Code, want, w.Body.String())
		}
	}
	unchanged := func() {
		if integer(`SELECT COUNT(*) FROM promotion_history`)+integer(`SELECT COUNT(*) FROM promotion_operations`) != 0 {
			t.Fatal("partial history committed")
		}
		if integer(`SELECT COUNT(*) FROM students WHERE id=$1 AND class='Primary 4' AND session='2026/2027'`, ids[0]) != 1 {
			t.Fatal("partial student change committed")
		}
	}
	promote(destination, "Primary 4", 409)
	unchanged()
	exec(`UPDATE students SET class='Primary 4' WHERE id=$1`, ids[1])
	exec(`CREATE FUNCTION reject_history() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.student_id=` + fmt.Sprint(ids[1]) + ` THEN RAISE EXCEPTION 'synthetic history outage'; END IF; RETURN NEW; END $$`)
	exec(`CREATE TRIGGER reject_history BEFORE INSERT ON promotion_history FOR EACH ROW EXECUTE FUNCTION reject_history()`)
	promote(destination, "Primary 4", 500)
	unchanged()
	exec(`DROP TRIGGER reject_history ON promotion_history`)
	promote(999999, "Primary 4", 400)
	unchanged()
	promote(destination, "", 400)
	unchanged()
}
