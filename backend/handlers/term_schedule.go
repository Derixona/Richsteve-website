package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"school-backend/middleware"
)

// TermScheduleHandler uses authenticated identity for every read/write. Browser
// filters can narrow scope, never grant access to another teacher or child.
type TermScheduleHandler struct{ DB *sql.DB }
type scheduleLesson struct {
	Day         int    `json:"day"`
	Start       string `json:"start"`
	End         string `json:"end"`
	ClassID     int    `json:"class_id"`
	SubjectID   int    `json:"subject_id"`
	TeacherID   int    `json:"teacher_id"`
	ClassName   string `json:"class_name,omitempty"`
	SubjectName string `json:"subject_name,omitempty"`
	TeacherName string `json:"teacher_name,omitempty"`
}
type scheduleBreak struct {
	Day   int    `json:"day"`
	Start string `json:"start"`
	End   string `json:"end"`
	Label string `json:"label"`
}
type scheduleEvent struct {
	Title     string `json:"title"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Time      string `json:"time"`
	Location  string `json:"location"`
	Audience  string `json:"audience"`
	ClassID   int    `json:"class_id"`
}
type scheduleDocument struct {
	Lessons []scheduleLesson `json:"lessons"`
	Breaks  []scheduleBreak  `json:"breaks"`
	Events  []scheduleEvent  `json:"events"`
}

func emptySchedule() scheduleDocument {
	return scheduleDocument{[]scheduleLesson{}, []scheduleBreak{}, []scheduleEvent{}}
}
func scheduleOffice(role string) bool { return role == "admin" || role == "staff" }
func scheduleIdentity(w http.ResponseWriter, r *http.Request, office bool) (string, string, bool) {
	role, _ := middleware.RoleFromContext(r)
	id, _ := middleware.UserIDFromContext(r)
	if id == "" {
		writeJSONError(w, 401, "Sign in to view school schedules")
		return "", "", false
	}
	if !scheduleOffice(role) && (office || (role != "teacher" && role != "parent")) {
		writeJSONError(w, 403, "This account cannot access this schedule action")
		return "", "", false
	}
	w.Header().Set("Cache-Control", "no-store")
	return role, id, true
}
func scheduleTerm(r *http.Request, tx *sql.Tx) (int, string, string, error) {
	id := 0
	if raw := r.URL.Query().Get("term_id"); raw != "" {
		var err error
		id, err = strconv.Atoi(raw)
		if err != nil || id < 1 {
			return 0, "", "", fmt.Errorf("Choose a valid term")
		}
	}
	var session, name string
	var err error
	if id == 0 {
		err = tx.QueryRowContext(r.Context(), `SELECT t.id,s.name,t.name FROM terms t JOIN academic_sessions s ON s.id=t.session_id WHERE t.status='active' AND s.status='active' ORDER BY t.id DESC LIMIT 1`).Scan(&id, &session, &name)
	} else {
		err = tx.QueryRowContext(r.Context(), `SELECT s.name,t.name FROM terms t JOIN academic_sessions s ON s.id=t.session_id WHERE t.id=$1`, id).Scan(&session, &name)
	}
	if err != nil {
		if err == sql.ErrNoRows {
			return 0, "", "", fmt.Errorf("No academic term available. Ask the office to set up the term.")
		}
		return 0, "", "", errors.New("Academic term could not be loaded. Please retry.")
	}
	return id, session, name, nil
}

type scheduleOption struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}
type scheduleTermOption struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Session string `json:"session"`
	Active  bool   `json:"active"`
}
type scheduleAssignment struct {
	ClassID     int    `json:"class_id"`
	SubjectID   int    `json:"subject_id"`
	TeacherID   int    `json:"teacher_id"`
	ClassName   string `json:"class_name"`
	SubjectName string `json:"subject_name"`
	TeacherName string `json:"teacher_name"`
}

func scheduleAssignments(tx *sql.Tx) ([]scheduleAssignment, error) {
	rows, err := tx.Query(`SELECT a.class_id,a.subject_id,a.teacher_id,c.name,s.name,t.full_name FROM teacher_assignments a JOIN classes c ON c.id=a.class_id JOIN subjects s ON s.id=a.subject_id JOIN teachers t ON t.id=a.teacher_id JOIN class_subjects cs ON cs.class_id=a.class_id AND cs.subject_id=a.subject_id WHERE t.role='teacher' ORDER BY c.name,s.name,t.full_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []scheduleAssignment{}
	for rows.Next() {
		var a scheduleAssignment
		if err = rows.Scan(&a.ClassID, &a.SubjectID, &a.TeacherID, &a.ClassName, &a.SubjectName, &a.TeacherName); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
func scheduleAssignmentKey(c, s, t int) string { return fmt.Sprintf("%d/%d/%d", c, s, t) }

// Get returns only the published snapshot outside the office. Draft/history never
// reach teachers or parents, including through manually edited query parameters.
func (h *TermScheduleHandler) Get(w http.ResponseWriter, r *http.Request) {
	role, user, ok := scheduleIdentity(w, r, false)
	if !ok {
		return
	}
	tx, err := h.DB.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		writeJSONError(w, 503, "Schedules temporarily unavailable")
		return
	}
	defer tx.Rollback()
	term, session, termName, err := scheduleTerm(r, tx)
	if err != nil {
		writeJSONError(w, 400, err.Error())
		return
	}
	classes := []scheduleOption{}
	children := []scheduleOption{}
	var childID, classID int
	if role == "parent" {
		rows, e := tx.QueryContext(r.Context(), `SELECT s.id,s.full_name,c.id,c.name FROM parent_children pc JOIN parents p ON p.id=pc.parent_id JOIN students s ON s.id=pc.student_id JOIN classes c ON c.name=s.class WHERE p.id::text=$1 AND p.status='active' AND p.is_active AND pc.verification_status='verified' AND s.status='active' ORDER BY s.full_name,s.id`, user)
		if e != nil {
			writeJSONError(w, 503, "Linked children unavailable")
			return
		}
		type childClass struct {
			id, cid     int
			name, cname string
		}
		links := []childClass{}
		for rows.Next() {
			var c childClass
			if e = rows.Scan(&c.id, &c.name, &c.cid, &c.cname); e != nil {
				break
			}
			links = append(links, c)
			children = append(children, scheduleOption{c.id, c.name + " · " + c.cname})
		}
		if e == nil {
			e = rows.Err()
		}
		rows.Close()
		if e != nil {
			writeJSONError(w, 503, "Linked children unavailable")
			return
		}
		if raw := r.URL.Query().Get("child_id"); raw != "" {
			childID, e = strconv.Atoi(raw)
			if e != nil || childID < 1 {
				writeJSONError(w, 400, "Choose a valid linked child")
				return
			}
		} else if len(links) > 0 {
			childID = links[0].id
		}
		found := false
		for _, c := range links {
			if c.id == childID {
				found = true
				classID = c.cid
				classes = append(classes, scheduleOption{c.cid, c.cname})
			}
		}
		if !found {
			writeJSONError(w, 403, "No verified active child link for this timetable")
			return
		}
	}
	if role == "teacher" {
		rows, e := tx.QueryContext(r.Context(), `SELECT c.id,c.name FROM class_teacher_assignments a JOIN classes c ON c.id=a.class_id WHERE a.teacher_id::text=$1 ORDER BY c.name`, user)
		if e != nil {
			writeJSONError(w, 503, "Class assignments unavailable")
			return
		}
		for rows.Next() {
			var c scheduleOption
			if e = rows.Scan(&c.ID, &c.Name); e != nil {
				break
			}
			classes = append(classes, c)
		}
		if e == nil {
			e = rows.Err()
		}
		rows.Close()
		if e != nil {
			writeJSONError(w, 503, "Class assignments unavailable")
			return
		}
		if raw := r.URL.Query().Get("class_id"); raw != "" {
			classID, e = strconv.Atoi(raw)
			found := false
			for _, c := range classes {
				if c.ID == classID {
					found = true
				}
			}
			if e != nil || !found {
				writeJSONError(w, 403, "This class timetable is not assigned to you")
				return
			}
		}
	}
	office := scheduleOffice(role)
	var raw []byte
	var revision int
	var publishedAt sql.NullTime
	var publishedRevision sql.NullInt64
	column := "published"
	if office {
		column = "draft"
	}
	err = tx.QueryRowContext(r.Context(), `SELECT `+column+`,revision,published_at,published_revision FROM term_schedules WHERE term_id=$1`, term).Scan(&raw, &revision, &publishedAt, &publishedRevision)
	if err != nil && err != sql.ErrNoRows {
		writeJSONError(w, 503, "Schedule unavailable")
		return
	}
	doc := emptySchedule()
	if len(raw) > 0 {
		if json.Unmarshal(raw, &doc) != nil {
			writeJSONError(w, 503, "Schedule could not be read")
			return
		}
	}
	assignments, err := scheduleAssignments(tx)
	if err != nil {
		writeJSONError(w, 503, "Teaching assignments unavailable")
		return
	}
	allowed := map[string]scheduleAssignment{}
	for _, a := range assignments {
		allowed[scheduleAssignmentKey(a.ClassID, a.SubjectID, a.TeacherID)] = a
	}
	visible := emptySchedule()
	visible.Breaks = doc.Breaks
	stale := 0
	for _, l := range doc.Lessons {
		a, valid := allowed[scheduleAssignmentKey(l.ClassID, l.SubjectID, l.TeacherID)]
		if !valid {
			stale++
			if !office {
				continue
			}
		}
		if role == "parent" && l.ClassID != classID {
			continue
		}
		if role == "teacher" {
			if classID > 0 {
				if l.ClassID != classID {
					continue
				}
			} else if strconv.Itoa(l.TeacherID) != user {
				continue
			}
		}
		if valid {
			l.ClassName = a.ClassName
			l.SubjectName = a.SubjectName
			l.TeacherName = a.TeacherName
		}
		if role == "parent" {
			l.TeacherID = 0
			l.TeacherName = ""
		}
		visible.Lessons = append(visible.Lessons, l)
	}
	for _, e := range doc.Events {
		see := office || e.Audience == "everyone" || (role == "parent" && e.Audience == "parents") || (role == "teacher" && e.Audience == "teachers")
		if e.Audience == "classes" && !office {
			see = false
			if role == "parent" {
				see = e.ClassID == classID
			}
			if role == "teacher" {
				for _, c := range classes {
					if c.ID == e.ClassID {
						see = true
					}
				}
				for _, a := range assignments {
					if strconv.Itoa(a.TeacherID) == user && a.ClassID == e.ClassID {
						see = true
					}
				}
			}
		}
		if see {
			visible.Events = append(visible.Events, e)
		}
	}
	result := map[string]any{"term_id": term, "session": session, "term": termName, "document": visible, "classes": classes, "children": children, "child_id": childID, "office": office, "published": publishedAt.Valid}
	if publishedAt.Valid {
		result["published_at"] = publishedAt.Time
		result["published_revision"] = publishedRevision.Int64
	}
	if office {
		result["revision"] = revision
		result["stale_assignments"] = stale
		result["assignments"] = assignments
		rows, e := tx.Query(`SELECT id,name FROM classes ORDER BY id`)
		if e != nil {
			writeJSONError(w, 503, "Classes unavailable")
			return
		}
		for rows.Next() {
			var c scheduleOption
			if e = rows.Scan(&c.ID, &c.Name); e != nil {
				break
			}
			classes = append(classes, c)
		}
		if e == nil {
			e = rows.Err()
		}
		rows.Close()
		if e != nil {
			writeJSONError(w, 503, "Classes unavailable")
			return
		}
		result["classes"] = classes
	}
	terms := []scheduleTermOption{}
	rows, err := tx.Query(`SELECT t.id,t.name,s.name,(t.status='active' AND s.status='active') FROM terms t JOIN academic_sessions s ON s.id=t.session_id ORDER BY s.id DESC,t.id`)
	if err != nil {
		writeJSONError(w, 503, "Terms unavailable")
		return
	}
	for rows.Next() {
		var t scheduleTermOption
		if err = rows.Scan(&t.ID, &t.Name, &t.Session, &t.Active); err != nil {
			break
		}
		terms = append(terms, t)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		writeJSONError(w, 503, "Terms unavailable")
		return
	}
	result["terms"] = terms
	if err = tx.Commit(); err != nil {
		writeJSONError(w, 503, "Schedule could not be confirmed")
		return
	}
	workflowJSON(w, result)
}

func scheduleMinutes(s string) (int, bool) {
	t, e := time.Parse("15:04", s)
	return t.Hour()*60 + t.Minute(), e == nil && len(s) == 5
}
func scheduleInterval(day int, start, end string) bool {
	a, ok := scheduleMinutes(start)
	b, ok2 := scheduleMinutes(end)
	return day >= 1 && day <= 7 && ok && ok2 && a < b
}
func scheduleOverlap(a, b, c, d string) bool { return a < d && c < b }
func validateSchedule(doc *scheduleDocument) error {
	if len(doc.Lessons) > 1500 || len(doc.Breaks) > 70 || len(doc.Events) > 300 {
		return errors.New("Schedule too large (maximum 1500 lessons, 70 breaks and 300 events)")
	}
	if doc.Lessons == nil {
		doc.Lessons = []scheduleLesson{}
	}
	if doc.Breaks == nil {
		doc.Breaks = []scheduleBreak{}
	}
	if doc.Events == nil {
		doc.Events = []scheduleEvent{}
	}
	for i, l := range doc.Lessons {
		if !scheduleInterval(l.Day, l.Start, l.End) || l.ClassID < 1 || l.SubjectID < 1 || l.TeacherID < 1 {
			return fmt.Errorf("Lesson %d: choose a valid day, time range and assigned class/subject/teacher", i+1)
		}
		// Labels are server-derived, never trusted from stored browser input.
		doc.Lessons[i].ClassName = ""
		doc.Lessons[i].SubjectName = ""
		doc.Lessons[i].TeacherName = ""
		for j := 0; j < i; j++ {
			p := doc.Lessons[j]
			if l.Day == p.Day && scheduleOverlap(l.Start, l.End, p.Start, p.End) && (l.ClassID == p.ClassID || l.TeacherID == p.TeacherID) {
				return fmt.Errorf("Lessons %d and %d clash for a class or teacher", j+1, i+1)
			}
		}
	}
	for i, b := range doc.Breaks {
		if !scheduleInterval(b.Day, b.Start, b.End) || strings.TrimSpace(b.Label) == "" || utf8.RuneCountInString(b.Label) > 60 {
			return fmt.Errorf("Break %d: enter a label and valid day/time range", i+1)
		}
		for _, l := range doc.Lessons {
			if l.Day == b.Day && scheduleOverlap(l.Start, l.End, b.Start, b.End) {
				return fmt.Errorf("Break %d overlaps a lesson", i+1)
			}
		}
		for j := 0; j < i; j++ {
			p := doc.Breaks[j]
			if b.Day == p.Day && scheduleOverlap(b.Start, b.End, p.Start, p.End) {
				return errors.New("Breaks must not overlap")
			}
		}
	}
	for i, e := range doc.Events {
		a, err := time.Parse("2006-01-02", e.StartDate)
		b, err2 := time.Parse("2006-01-02", e.EndDate)
		if strings.TrimSpace(e.Title) == "" || utf8.RuneCountInString(e.Title) > 150 || err != nil || err2 != nil || b.Before(a) || len(e.StartDate) != 10 || len(e.EndDate) != 10 || utf8.RuneCountInString(e.Location) > 180 {
			return fmt.Errorf("Event %d: enter a title, valid date range and location up to 180 characters", i+1)
		}
		if e.Time != "" {
			if _, ok := scheduleMinutes(e.Time); !ok {
				return fmt.Errorf("Event %d: invalid time", i+1)
			}
		}
		switch e.Audience {
		case "everyone", "teachers", "parents", "office":
			if e.ClassID != 0 {
				return errors.New("Only selected-class events may carry a class")
			}
		case "classes":
			if e.ClassID < 1 {
				return errors.New("Choose a class for the selected-class event")
			}
		default:
			return errors.New("Choose a valid calendar audience")
		}
	}
	return nil
}
func validateScheduleAssignments(tx *sql.Tx, doc scheduleDocument) error {
	assignments, err := scheduleAssignments(tx)
	if err != nil {
		return err
	}
	allowed := map[string]bool{}
	for _, a := range assignments {
		allowed[scheduleAssignmentKey(a.ClassID, a.SubjectID, a.TeacherID)] = true
	}
	for _, l := range doc.Lessons {
		if !allowed[scheduleAssignmentKey(l.ClassID, l.SubjectID, l.TeacherID)] {
			return errors.New("A lesson has an inactive or changed teaching assignment. Re-select it before saving/publishing.")
		}
	}
	for _, e := range doc.Events {
		if e.Audience == "classes" {
			var yes bool
			if err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM classes WHERE id=$1)`, e.ClassID).Scan(&yes); err != nil {
				return err
			}
			if !yes {
				return errors.New("An event class no longer exists")
			}
		}
	}
	return nil
}

// Change serializes office mutations, checks a revision token, preserves history
// and atomically publishes the entire validated term. No partially live edits.
func (h *TermScheduleHandler) Change(w http.ResponseWriter, r *http.Request) {
	role, user, ok := scheduleIdentity(w, r, true)
	if !ok {
		return
	}
	var body struct {
		Revision int              `json:"revision"`
		Action   string           `json:"action"`
		Document scheduleDocument `json:"document"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		writeJSONError(w, 400, "Invalid schedule request")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeJSONError(w, 400, "Send one schedule document")
		return
	}
	if body.Action != "save" && body.Action != "publish" && body.Action != "withdraw" {
		writeJSONError(w, 400, "Choose save, publish or withdraw")
		return
	}
	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSONError(w, 503, "Schedule changes unavailable")
		return
	}
	defer tx.Rollback()
	// The same key is held by every schedule writer, including first insert.
	if _, err = tx.ExecContext(r.Context(), `SELECT pg_advisory_xact_lock(73440321)`); err != nil {
		writeJSONError(w, 503, "Schedule changes unavailable")
		return
	}
	term, _, _, err := scheduleTerm(r, tx)
	if err != nil {
		writeJSONError(w, 400, err.Error())
		return
	}
	var revision int
	var raw []byte
	err = tx.QueryRowContext(r.Context(), `SELECT revision,draft FROM term_schedules WHERE term_id=$1 FOR UPDATE`, term).Scan(&revision, &raw)
	if err != nil && err != sql.ErrNoRows {
		writeJSONError(w, 503, "Schedule unavailable")
		return
	}
	if revision != body.Revision {
		writeJSONError(w, 409, "Another office user changed this term. Reload before editing; your changes have not been saved.")
		return
	}
	doc := body.Document
	if body.Action != "save" {
		doc = emptySchedule()
		if len(raw) > 0 && json.Unmarshal(raw, &doc) != nil {
			writeJSONError(w, 503, "Draft unavailable")
			return
		}
	}
	if body.Action != "withdraw" {
		if err = validateSchedule(&doc); err != nil {
			writeJSONError(w, 400, err.Error())
			return
		}
		// Assignment removals cannot race the validation/publication transaction.
		if _, err = tx.Exec(`LOCK TABLE teacher_assignments,class_subjects,teachers,classes IN SHARE MODE`); err != nil {
			writeJSONError(w, 503, "Assignments unavailable")
			return
		}
		if err = validateScheduleAssignments(tx, doc); err != nil {
			writeJSONError(w, 400, "Teaching assignments or event classes could not be verified. Re-select any changed assignments before saving or publishing.")
			return
		}
	}
	encoded, _ := json.Marshal(doc)
	revision++
	if body.Action == "save" {
		_, err = tx.Exec(`INSERT INTO term_schedules(term_id,revision,draft,updated_by) VALUES($1,$2,$3,$4) ON CONFLICT(term_id) DO UPDATE SET revision=EXCLUDED.revision,draft=EXCLUDED.draft,updated_by=EXCLUDED.updated_by,updated_at=NOW()`, term, revision, string(encoded), role+":"+user)
	} else if body.Action == "publish" {
		_, err = tx.Exec(`INSERT INTO term_schedules(term_id,revision,draft,published,published_at,published_revision,updated_by) VALUES($1,$2,$3,$3,NOW(),$2,$4) ON CONFLICT(term_id) DO UPDATE SET revision=EXCLUDED.revision,published=EXCLUDED.published,published_at=NOW(),published_revision=EXCLUDED.revision,updated_by=EXCLUDED.updated_by,updated_at=NOW()`, term, revision, string(encoded), role+":"+user)
	} else {
		_, err = tx.Exec(`UPDATE term_schedules SET revision=$2,published=NULL,published_at=NULL,published_revision=NULL,updated_by=$3,updated_at=NOW() WHERE term_id=$1`, term, revision, role+":"+user)
	}
	if err != nil {
		writeJSONError(w, 503, "Schedule was not saved")
		return
	}
	if _, err = tx.Exec(`INSERT INTO term_schedule_history(term_id,revision,action,actor_role,actor_id,document) VALUES($1,$2,$3,$4,$5,$6)`, term, revision, body.Action, role, user, string(encoded)); err != nil {
		writeJSONError(w, 503, "Schedule audit could not be saved")
		return
	}
	if err = tx.Commit(); err != nil {
		writeJSONError(w, 503, "Schedule changes were not confirmed")
		return
	}
	workflowJSON(w, map[string]any{"revision": revision, "action": body.Action})
}
