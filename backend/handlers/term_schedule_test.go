package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"school-backend/database"
	"school-backend/middleware"
)

func TestScheduleValidation(t *testing.T) {
	lesson := scheduleLesson{Day: 1, Start: "08:00", End: "08:40", ClassID: 1, SubjectID: 2, TeacherID: 3}
	tests := []struct {
		name string
		doc  scheduleDocument
		bad  bool
	}{
		{"valid", scheduleDocument{Lessons: []scheduleLesson{lesson}}, false},
		{"invalid day", scheduleDocument{Lessons: []scheduleLesson{{Day: 0, Start: "08:00", End: "08:40", ClassID: 1, SubjectID: 2, TeacherID: 3}}}, true},
		{"bad time", scheduleDocument{Lessons: []scheduleLesson{{Day: 1, Start: "8:00", End: "08:40", ClassID: 1, SubjectID: 2, TeacherID: 3}}}, true},
		{"teacher clash", scheduleDocument{Lessons: []scheduleLesson{lesson, {Day: 1, Start: "08:20", End: "09:00", ClassID: 4, SubjectID: 2, TeacherID: 3}}}, true},
		{"class clash", scheduleDocument{Lessons: []scheduleLesson{lesson, {Day: 1, Start: "08:20", End: "09:00", ClassID: 1, SubjectID: 2, TeacherID: 4}}}, true},
		{"back to back", scheduleDocument{Lessons: []scheduleLesson{lesson, {Day: 1, Start: "08:40", End: "09:00", ClassID: 1, SubjectID: 2, TeacherID: 3}}}, false},
		{"break clash", scheduleDocument{Lessons: []scheduleLesson{lesson}, Breaks: []scheduleBreak{{Day: 1, Start: "08:30", End: "08:50", Label: "Short break"}}}, true},
		{"calendar audience", scheduleDocument{Events: []scheduleEvent{{Title: "Meeting", StartDate: "2026-12-01", EndDate: "2026-12-01", Audience: "secret"}}}, true},
		{"calendar range", scheduleDocument{Events: []scheduleEvent{{Title: "Meeting", StartDate: "2026-12-02", EndDate: "2026-12-01", Audience: "everyone"}}}, true},
		{"selected class required", scheduleDocument{Events: []scheduleEvent{{Title: "Meeting", StartDate: "2026-12-01", EndDate: "2026-12-01", Audience: "classes"}}}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateSchedule(&tc.doc); (err != nil) != tc.bad {
				t.Fatalf("validation %v", err)
			}
		})
	}
}
func TestScheduleRejectsInactiveRolesBeforeDatabase(t *testing.T) {
	h := &TermScheduleHandler{}
	for _, role := range []string{"student", "visitor", ""} {
		r := middleware.WithIdentity(httptest.NewRequest("GET", "/api/schedules", nil), "7", role)
		w := httptest.NewRecorder()
		h.Get(w, r)
		if w.Code != 403 {
			t.Fatal(role, w.Code)
		}
	}
	for _, role := range []string{"teacher", "parent", "student", "visitor"} {
		r := middleware.WithIdentity(httptest.NewRequest("POST", "/api/schedules", strings.NewReader(`{}`)), "7", role)
		w := httptest.NewRecorder()
		h.Change(w, r)
		if w.Code != 403 {
			t.Fatal(role, w.Code)
		}
	}
	for _, handler := range []http.HandlerFunc{h.Get, h.Change} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("GET", "/api/schedules", nil))
		if w.Code != 401 {
			t.Fatal(w.Code)
		}
	}
}
func TestDBTermSchedulePublicationIsolationAudiencesAndAssignments(t *testing.T) {
	db := migratedDB(t)
	h := &TermScheduleHandler{DB: db}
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
	otherClass := integer(`SELECT id FROM classes WHERE name='Primary 5'`)
	term := integer(`SELECT t.id FROM terms t JOIN academic_sessions s ON s.id=t.session_id WHERE s.status='active' AND t.status='active' LIMIT 1`)
	subject := integer(`INSERT INTO subjects(name) VALUES('Schedule mathematics') RETURNING id`)
	teacher := insertActivationTeacher(t, db, "scheduleteacher@example.invalid")
	otherTeacher := insertActivationTeacher(t, db, "otherschedule@example.invalid")
	exec(`INSERT INTO class_subjects(class_id,subject_id) VALUES($1,$3),($2,$3)`, cid, otherClass, subject)
	exec(`INSERT INTO teacher_assignments(class_id,subject_id,teacher_id) VALUES($1,$3,$4),($2,$3,$5)`, cid, otherClass, subject, teacher, otherTeacher)
	exec(`INSERT INTO class_teacher_assignments(class_id,teacher_id) VALUES($1,$2)`, cid, teacher)
	parent := integer(`INSERT INTO parents(full_name,email,user_name,password_hashed,status,is_active) VALUES('Schedule Parent','','scheduleparent','sealed','active',TRUE) RETURNING id`)
	child := insertPendingStudent(t, db, "schedulechild@example.invalid")
	exec(`UPDATE students SET class='Primary 4',status='active' WHERE id=$1`, child)
	exec(`INSERT INTO parent_children(parent_id,student_id,verification_status) VALUES($1,$2,'verified')`, parent, child)
	call := func(role string, user int, method, query string, body any, want int) map[string]json.RawMessage {
		t.Helper()
		raw := ""
		if body != nil {
			b, _ := json.Marshal(body)
			raw = string(b)
		}
		r := middleware.WithIdentity(httptest.NewRequest(method, fmt.Sprintf("/api/schedules?term_id=%d%s", term, query), strings.NewReader(raw)), fmt.Sprint(user), role)
		w := httptest.NewRecorder()
		if method == "GET" {
			h.Get(w, r)
		} else {
			h.Change(w, r)
		}
		if w.Code != want {
			t.Fatalf("%s %s %s got %d: %s", role, method, query, w.Code, w.Body.String())
		}
		out := map[string]json.RawMessage{}
		if json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Body.String())
		}
		return out
	}
	doc := emptySchedule()
	doc.Lessons = []scheduleLesson{{Day: 1, Start: "08:00", End: "08:40", ClassID: cid, SubjectID: subject, TeacherID: teacher}, {Day: 1, Start: "08:00", End: "08:40", ClassID: otherClass, SubjectID: subject, TeacherID: otherTeacher}}
	doc.Breaks = []scheduleBreak{{Day: 1, Start: "12:00", End: "12:20", Label: "Short break"}}
	for _, a := range []string{"everyone", "teachers", "parents", "office", "classes"} {
		e := scheduleEvent{Title: a, StartDate: "2026-12-10", EndDate: "2026-12-10", Audience: a}
		if a == "classes" {
			e.ClassID = cid
		}
		doc.Events = append(doc.Events, e)
	}
	mutation := func(action string, rev int) map[string]any {
		return map[string]any{"action": action, "revision": rev, "document": doc}
	}
	call("admin", 7, "POST", "", mutation("save", 0), 200)
	draftRead := call("teacher", teacher, "GET", "&draft=true", nil, 200)
	var received scheduleDocument
	json.Unmarshal(draftRead["document"], &received)
	if len(received.Lessons) != 0 || len(received.Events) != 0 {
		t.Fatal("draft leaked")
	}
	if draftRead["revision"] != nil || draftRead["assignments"] != nil {
		t.Fatal("office metadata leaked")
	}
	call("staff", 7, "POST", "", mutation("save", 0), 409)
	call("staff", 7, "POST", "", mutation("publish", 1), 200)
	r := call("parent", parent, "GET", fmt.Sprintf("&child_id=%d&class_id=%d&draft=true", child, otherClass), nil, 200)
	json.Unmarshal(r["document"], &received)
	if len(received.Lessons) != 1 || received.Lessons[0].ClassID != cid || received.Lessons[0].TeacherID != 0 || received.Lessons[0].TeacherName != "" || len(received.Events) != 3 {
		t.Fatalf("parent scope wrong %+v", received)
	}
	r = call("teacher", teacher, "GET", "", nil, 200)
	json.Unmarshal(r["document"], &received)
	if len(received.Lessons) != 1 || len(received.Events) != 3 {
		t.Fatalf("teacher scope wrong %+v", received)
	}
	r = call("teacher", otherTeacher, "GET", "", nil, 200)
	json.Unmarshal(r["document"], &received)
	if len(received.Lessons) != 1 || received.Lessons[0].ClassID != otherClass || len(received.Events) != 2 {
		t.Fatal("subject-only teacher own timetable scope", received)
	}
	call("teacher", otherTeacher, "GET", fmt.Sprintf("&class_id=%d", cid), nil, 403)
	call("parent", parent, "GET", fmt.Sprintf("&child_id=%d", child+9999), nil, 403)
	for _, role := range []string{"teacher", "parent", "student"} {
		call(role, teacher, "POST", "", mutation("save", 2), 403)
	}
	doc.Events = append(doc.Events, scheduleEvent{Title: "Private draft change", StartDate: "2026-12-11", EndDate: "2026-12-11", Audience: "everyone"})
	call("staff", 7, "POST", "", mutation("save", 2), 200)
	r = call("parent", parent, "GET", "", nil, 200)
	if strings.Contains(string(r["document"]), "Private draft change") {
		t.Fatal("draft replaced live publication")
	}
	// Assignment revocation takes effect on reads and blocks republication.
	exec(`DELETE FROM teacher_assignments WHERE teacher_id=$1`, teacher)
	r = call("teacher", teacher, "GET", "", nil, 200)
	json.Unmarshal(r["document"], &received)
	if len(received.Lessons) != 0 {
		t.Fatal("revoked subject assignment visible")
	}
	call("admin", 7, "POST", "", mutation("publish", 3), 400)
	// Audit failure rolls back the publication withdrawal as well.
	exec(`CREATE FUNCTION reject_schedule_history() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic failure'; END $$`)
	exec(`CREATE TRIGGER reject_schedule_history BEFORE INSERT ON term_schedule_history FOR EACH ROW EXECUTE FUNCTION reject_schedule_history()`)
	call("admin", 7, "POST", "", mutation("withdraw", 3), 503)
	if integer(`SELECT revision FROM term_schedules WHERE term_id=$1`, term) != 3 {
		t.Fatal("failed action partly committed")
	}
	exec(`DROP TRIGGER reject_schedule_history ON term_schedule_history`)
	call("staff", 7, "POST", "", mutation("withdraw", 3), 200)
	r = call("parent", parent, "GET", "", nil, 200)
	json.Unmarshal(r["document"], &received)
	if len(received.Events) != 0 || len(received.Lessons) != 0 {
		t.Fatal("withdrawn document leaked")
	}
	exec(`UPDATE parent_children SET verification_status='pending_verification' WHERE parent_id=$1`, parent)
	call("parent", parent, "GET", "", nil, 403)
	if integer(`SELECT COUNT(*) FROM term_schedule_history WHERE term_id=$1`, term) != 4 {
		t.Fatal("unexpected history")
	}
}
func TestDBScheduleMigrationAdditive(t *testing.T) {
	db := migratedDBThrough(t, "043")
	child := insertPendingStudent(t, db, "preservedschedule@example.invalid")
	var before, after string
	if err := db.QueryRow(`SELECT row_to_json(s)::text FROM students s WHERE id=$1`, child).Scan(&before); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := database.RunMigrationsUpTo(db, "044"); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.QueryRow(`SELECT row_to_json(s)::text FROM students s WHERE id=$1`, child).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatal("student record changed")
	}
	var schedules, ledger int
	db.QueryRow(`SELECT COUNT(*) FROM term_schedules`).Scan(&schedules)
	db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version LIKE '044_%'`).Scan(&ledger)
	if schedules != 0 || ledger != 1 {
		t.Fatal("migration replayed or created schedules")
	}
}
func TestScheduleNavigationIsRoleScoped(t *testing.T) {
	for _, role := range []string{"admin", "staff", "teacher", "parent"} {
		_, module := portalPageFor("/"+role+"/dashboard", "schedule", role)
		if module != "timetable" {
			t.Fatal(role, module)
		}
	}
	if _, module := portalPageFor("/student/dashboard", "schedule", "student"); module == "timetable" {
		t.Fatal("retired student activated")
	}
	for _, classTeacher := range []bool{true, false} {
		menu := teacherWorkflowMenu(classTeacher, "/teacher/dashboard", "schedule")
		if len(menu) > 5 || !menu[1].Current {
			t.Fatal("teacher navigation grouping")
		}
		tools := teacherTeachingTools(classTeacher, "/teacher/dashboard", "schedule")
		for _, tool := range tools {
			if !classTeacher && (strings.Contains(tool.Href, "attendance") && !strings.Contains(tool.Href, "own-attendance") || strings.Contains(tool.Href, "classroom")) {
				t.Fatal("class tools leaked")
			}
		}
	}
}

func TestDBClassRosterMultipleAssignmentsCannotSelectOtherClass(t *testing.T) {
	db := migratedDB(t)
	teacher := insertActivationTeacher(t, db, "rosterschedule@example.invalid")
	ids := []int{}
	for _, name := range []string{"Primary 4", "Primary 5", "Primary 6"} {
		var id int
		if err := db.QueryRow(`SELECT id FROM classes WHERE name=$1`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if _, err := db.Exec(`INSERT INTO class_teacher_assignments(class_id,teacher_id) VALUES($1,$3),($2,$3)`, ids[0], ids[1], teacher); err != nil {
		t.Fatal(err)
	}
	child := insertPendingStudent(t, db, "rosterchild@example.invalid")
	if _, err := db.Exec(`UPDATE students SET class='Primary 5',status='active' WHERE id=$1`, child); err != nil {
		t.Fatal(err)
	}
	h := NewResultHandler(db)
	for _, tc := range []struct{ class, want int }{{ids[0], 200}, {ids[1], 200}, {ids[2], 403}} {
		r := middleware.WithIdentity(httptest.NewRequest("GET", fmt.Sprintf("/teacher/my-class?class_id=%d", tc.class), nil), fmt.Sprint(teacher), "teacher")
		w := httptest.NewRecorder()
		h.GetMyClass(w, r)
		if w.Code != tc.want {
			t.Fatal(w.Code, w.Body.String())
		}
		if tc.want == 200 {
			var response struct {
				ClassID int              `json:"class_id"`
				Count   int              `json:"student_count"`
				Classes []scheduleOption `json:"assigned_classes"`
			}
			if json.Unmarshal(w.Body.Bytes(), &response) != nil {
				t.Fatal(w.Body.String())
			}
			if response.ClassID != tc.class || len(response.Classes) != 2 {
				t.Fatal("wrong assigned roster")
			}
			if tc.class == ids[1] && response.Count != 1 {
				t.Fatal("assigned pupil missing")
			}
			if tc.class == ids[0] && response.Count != 0 {
				t.Fatal("other class pupil leaked")
			}
		}
	}
}

func TestDBConcurrentOfficeScheduleEditsHaveOneWinner(t *testing.T) {
	db := migratedDB(t)
	h := &TermScheduleHandler{DB: db}
	start := make(chan struct{})
	results := make(chan int, 2)
	for _, role := range []string{"admin", "staff"} {
		go func(role string) {
			<-start
			r := middleware.WithIdentity(httptest.NewRequest("POST", "/api/schedules", strings.NewReader(`{"action":"save","revision":0,"document":{"lessons":[],"breaks":[],"events":[]}}`)), "7", role)
			w := httptest.NewRecorder()
			h.Change(w, r)
			results <- w.Code
		}(role)
	}
	close(start)
	a, b := <-results, <-results
	if !((a == 200 && b == 409) || (a == 409 && b == 200)) {
		t.Fatalf("concurrent changes got %d,%d", a, b)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM term_schedule_history`).Scan(&count); err != nil || count != 1 {
		t.Fatal("concurrent edits not atomic", err, count)
	}
}
