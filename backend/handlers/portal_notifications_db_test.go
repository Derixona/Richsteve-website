package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"school-backend/database"
	"school-backend/middleware"
	"school-backend/services"
)

func TestPortalNotificationsRejectInactiveRolesBeforeDatabaseAccess(t *testing.T) {
	h := &PortalNotificationHandler{}
	for _, role := range []string{"student", "visitor", ""} {
		for _, handler := range []http.HandlerFunc{h.List, h.Read, h.ReadAll} {
			r := middleware.WithIdentity(httptest.NewRequest("POST", "/api/notifications", strings.NewReader(`{}`)), "7", role)
			w := httptest.NewRecorder()
			handler(w, r)
			if w.Code != 403 {
				t.Fatalf("%s got %d", role, w.Code)
			}
		}
	}
	w := httptest.NewRecorder()
	h.List(w, httptest.NewRequest("GET", "/api/notifications", nil))
	if w.Code != 401 {
		t.Fatal("anonymous inbox allowed")
	}
}

func TestDBRoleResultNotificationsVisibilityReadIsolationAndAtomicity(t *testing.T) {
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
	term := integer(`SELECT id FROM terms WHERE session_id=$1 AND status='active'`, sid)
	tid := insertActivationTeacher(t, db, "assigned@example.invalid")
	otherTeacher := insertActivationTeacher(t, db, "subject-only@example.invalid")
	exec(`INSERT INTO class_teacher_assignments(class_id,teacher_id) VALUES($1,$2)`, cid, tid)
	pupil := insertPendingStudent(t, db, "pupil@example.invalid")
	parent := integer(`INSERT INTO parents(full_name,email,user_name,password_hashed,status,is_active) VALUES('Phone parent','','phone-parent','sealed','active',TRUE) RETURNING id`)
	stranger := integer(`INSERT INTO parents(full_name,email,user_name,password_hashed,status,is_active) VALUES('Other parent','other@example.invalid','other-parent','sealed','active',TRUE) RETURNING id`)
	exec(`INSERT INTO parent_children(parent_id,student_id,verification_status) VALUES($1,$2,'verified'),($3,$2,'pending_verification')`, parent, pupil, stranger)
	exec(`INSERT INTO class_result_reviews(class_id,session_id,term_id,status,version,cohort_frozen) VALUES($1,$2,$3,'submitted',1,TRUE)`, cid, sid, term)
	exec(`INSERT INTO result_cohort_students SELECT $1,$2,$3,id,full_name,reg_number FROM students WHERE id=$4`, cid, sid, term, pupil)
	queue := func(action string, version int, commit bool) {
		t.Helper()
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err = services.QueueResultPortalNotifications(tx, cid, sid, term, version, action); err != nil {
			t.Fatal(err)
		}
		if commit {
			if err = tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}
	}
	h := &PortalNotificationHandler{DB: db}
	type inbox struct {
		Items  []portalNotificationItem `json:"items"`
		Unread int                      `json:"unread_count"`
		Latest int64                    `json:"latest_id"`
	}
	list := func(role, user string) inbox {
		t.Helper()
		w := httptest.NewRecorder()
		h.List(w, middleware.WithIdentity(httptest.NewRequest("GET", "/api/notifications?role=admin&recipient_id=anyone", nil), user, role))
		if w.Code != 200 {
			t.Fatalf("%s list %d %s", role, w.Code, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("private inbox response cacheable")
		}
		var d inbox
		if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	read := func(role, user string, id int64, want int) {
		t.Helper()
		r := mux.SetURLVars(httptest.NewRequest("POST", "/api/notifications/read", nil), map[string]string{"id": fmt.Sprint(id)})
		w := httptest.NewRecorder()
		h.Read(w, middleware.WithIdentity(r, user, role))
		if w.Code != want {
			t.Fatalf("%s read %d: %d %s", role, id, w.Code, w.Body.String())
		}
	}
	readAll := func(role, user string, through int64) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ReadAll(w, middleware.WithIdentity(httptest.NewRequest("POST", "/api/notifications/read-all", strings.NewReader(fmt.Sprintf(`{"through_id":%d,"role":"admin"}`, through))), user, role))
		if w.Code != 200 {
			t.Fatalf("read-all %d %s", w.Code, w.Body.String())
		}
	}
	teacherID, parentID, otherTeacherID, strangerID := fmt.Sprint(tid), fmt.Sprint(parent), fmt.Sprint(otherTeacher), fmt.Sprint(stranger)
	queue("submit", 1, false)
	if integer(`SELECT COUNT(*) FROM portal_notifications`) != 0 {
		t.Fatal("rolled-back workflow leaked a notification")
	}
	queue("submit", 1, true)
	queue("submit", 1, true)
	if integer(`SELECT COUNT(*) FROM portal_notifications`) != 2 {
		t.Fatal("duplicate event was not deduplicated")
	}
	admin := list("admin", "office-admin")
	staff := list("staff", "office-staff")
	if admin.Unread != 1 || staff.Unread != 1 {
		t.Fatal("submission did not reach both office roles")
	}
	if list("teacher", teacherID).Unread != 0 || list("parent", parentID).Unread != 0 {
		t.Fatal("submission leaked to non-office roles")
	}
	read("staff", "office-staff", admin.Items[0].ID, 404)
	read("parent", parentID, admin.Items[0].ID, 404)
	read("admin", "office-admin", admin.Items[0].ID, 200)
	read("admin", "office-admin", admin.Items[0].ID, 200)
	if list("admin", "office-admin").Unread != 0 || list("staff", "office-staff").Unread != 1 || list("admin", "another-admin-identity").Unread != 1 {
		t.Fatal("one user's read cleared another user's bell")
	}
	queue("return", 2, true)
	teacher := list("teacher", teacherID)
	if teacher.Unread != 1 || teacher.Items[0].Event != "return" || list("teacher", otherTeacherID).Unread != 0 {
		t.Fatal("return not restricted to assigned class teacher")
	}
	read("teacher", otherTeacherID, teacher.Items[0].ID, 404)
	exec(`UPDATE class_result_reviews SET status='published',version=3 WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, cid, sid, term)
	queue("publish", 3, true)
	// A historical row may contain old role-inappropriate prose. The response
	// must use the authenticated role and scoped child, without rewriting history.
	exec(`UPDATE portal_notifications SET message='The Principal review is read-only; teacher editing remains locked.' WHERE recipient_role='parent'`)
	parents := list("parent", parentID)
	if parents.Unread != 1 || parents.Items[0].Href != fmt.Sprintf("/parent/result?child_id=%d", pupil) || list("parent", strangerID).Unread != 0 {
		t.Fatal("publication not restricted to verified linked parent")
	}
	if parents.Items[0].Title != "Results available" || !strings.Contains(parents.Items[0].Message, "Fee-clearance rules apply") || strings.Contains(parents.Items[0].Message, "teacher") || strings.Contains(parents.Items[0].Message, "Principal") {
		t.Fatalf("parent received office/teacher instructions: %+v", parents.Items[0])
	}
	if admin.Items[0].Title != "Results ready for review" || !strings.Contains(staff.Items[0].Message, "add Principal remarks") {
		t.Fatal("office notification lacks review action")
	}
	if integer(`SELECT COUNT(*) FROM parent_email_outbox`)+integer(`SELECT COUNT(*) FROM sms_outbox`) != 0 {
		t.Fatal("in-app bell queued external delivery")
	}
	read("parent", strangerID, parents.Items[0].ID, 404)
	exec(`UPDATE parent_children SET verification_status='revoked' WHERE parent_id=$1`, parent)
	if list("parent", parentID).Unread != 0 {
		t.Fatal("revoked parent retained notification visibility")
	}
	read("parent", parentID, parents.Items[0].ID, 404)
	exec(`UPDATE parent_children SET verification_status='verified' WHERE parent_id=$1`, parent)
	exec(`UPDATE parents SET is_active=FALSE WHERE id=$1`, parent)
	if list("parent", parentID).Unread != 0 {
		t.Fatal("inactive parent retained notifications")
	}
	exec(`UPDATE parents SET is_active=TRUE WHERE id=$1`, parent)
	exec(`UPDATE class_result_reviews SET status='submitted',version=4 WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, cid, sid, term)
	queue("unpublish", 4, true)
	if list("parent", parentID).Unread != 0 {
		t.Fatal("withdrawn result notice still visible")
	}
	read("parent", parentID, parents.Items[0].ID, 404)
	exec(`UPDATE class_result_reviews SET status='published',version=5 WHERE class_id=$1 AND session_id=$2 AND term_id=$3`, cid, sid, term)
	queue("publish", 5, true)
	if p := list("parent", parentID); p.Unread != 1 || len(p.Items) != 1 {
		t.Fatal("old published version resurfaced after republication")
	}
	// Deassignment removes even historically addressed teacher events.
	exec(`UPDATE class_teacher_assignments SET teacher_id=$1 WHERE class_id=$2`, otherTeacher, cid)
	if list("teacher", teacherID).Unread != 0 {
		t.Fatal("deassigned teacher retained result notification access")
	}
	exec(`UPDATE class_teacher_assignments SET teacher_id=$1 WHERE class_id=$2`, tid, cid)
	// More than a dropdown page: count includes all; read-all is snapshot-bounded.
	for v := 6; v < 41; v++ {
		queue("submit", v, true)
	}
	snapshot := list("admin", "office-admin")
	if len(snapshot.Items) != 30 || snapshot.Unread != 35 {
		t.Fatalf("count was capped to dropdown page: %+v", snapshot)
	}
	queue("submit", 41, true)
	readAll("admin", "office-admin", snapshot.Latest)
	after := list("admin", "office-admin")
	if after.Unread != 1 || after.Items[0].ID <= snapshot.Latest {
		t.Fatal("mark-all consumed a concurrently arriving event")
	}
	if list("staff", "office-staff").Unread != 37 {
		t.Fatal("admin read-all changed staff inbox")
	}
	readAll("parent", parentID, after.Latest)
	if list("admin", "office-admin").Unread != 1 {
		t.Fatal("parent bulk action changed office reads")
	}
	// Stored event contents cannot choose arbitrary redirect URLs.
	if notificationHref("teacher", cid, sid, term, sql.NullInt64{}) != fmt.Sprintf("/teacher/score-entry?class_id=%d&session_id=%d&term_id=%d", cid, sid, term) {
		t.Fatal("incorrect role-local destination")
	}
}

func TestDBNotificationMigrationIsAdditiveAndDoesNotReplayOldEvents(t *testing.T) {
	db := migratedDBThrough(t, "042")
	pupil := insertPendingStudent(t, db, "stored-before-bell@example.invalid")
	queueOutbox(t, db, "pre-bell-email", "1 hour")
	var studentBefore, emailBefore string
	if err := db.QueryRow(`SELECT row_to_json(s)::text FROM students s WHERE id=$1`, pupil).Scan(&studentBefore); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT row_to_json(e)::text FROM parent_email_outbox e WHERE dedupe_key='pre-bell-email'`).Scan(&emailBefore); err != nil {
		t.Fatal(err)
	}
	if err := database.RunMigrationsUpTo(db, "043"); err != nil {
		t.Fatal(err)
	}
	if err := database.RunMigrationsUpTo(db, "043"); err != nil {
		t.Fatal(err)
	}
	var studentAfter, emailAfter string
	var count int
	if err := db.QueryRow(`SELECT row_to_json(s)::text FROM students s WHERE id=$1`, pupil).Scan(&studentAfter); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT row_to_json(e)::text FROM parent_email_outbox e WHERE dedupe_key='pre-bell-email'`).Scan(&emailAfter); err != nil {
		t.Fatal(err)
	}
	if studentBefore != studentAfter || emailBefore != emailAfter {
		t.Fatal("new bell migration changed old records or delivery queue")
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM portal_notifications`).Scan(&count); err != nil || count != 0 {
		t.Fatal("old events replayed into the new inbox", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version LIKE '043_%'`).Scan(&count); err != nil || count != 1 {
		t.Fatal("migration not ledgered exactly once", err)
	}
}
