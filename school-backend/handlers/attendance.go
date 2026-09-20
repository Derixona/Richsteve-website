package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"school-backend/middleware"
)

// Teacher attendance history.
//
// WHAT THIS ADDS. Migration 005 gave attendance a (teacher_id,
// attendance_date) row whose mere existence meant "present". That is enough to
// answer "was this teacher in on Tuesday" and not enough to answer anything an
// office actually asks of the record: who was in across a week, who has been
// missing, and WHO RECORDED EACH MARK. Migration 019 added marked_by /
// marked_at; this file exposes the resulting history with the filters the
// question needs.
//
// WHAT IT DOES NOT DO. It writes nothing. Marking attendance stays exactly
// where it was -- PUT /teacher/{id}/attendance (TeacherHandler.MarkAttendance),
// unchanged apart from recording who marked it. There is no second marking path
// to disagree with the first, and no way to create an attendance record from
// this screen.
//
// ABSENCE IS DERIVED, NOT STORED. There is no "absent" row to read: absence is
// the absence of a row, and that model is kept because reinterpreting it would
// change the meaning of every record already in the table. So an absent entry
// is computed as a teacher with no row on a day ATTENDANCE WAS TAKEN FOR
// SOMEONE -- that is, a date that appears in teacher_attendance at all. Using
// the school's own recorded days as the calendar is what stops a closed school
// on a public holiday being reported as a hall of absent staff, and it invents
// no weekend or term-date policy the data does not already state.

const (
	// attendanceMaxRangeDays caps the window a single request may span. The
	// absent branch multiplies days by teachers, so an unbounded range is an
	// unbounded response -- the cap is what keeps one request from asking the
	// server to materialise a decade of rows.
	attendanceMaxRangeDays = 366
	// attendanceDefaultRangeDays is the window used when no dates are supplied.
	attendanceDefaultRangeDays = 30
	// attendanceMaxRows bounds the response regardless of the filters above.
	attendanceMaxRows = 5000
)

// attendanceMarkerLabel renders the caller as a human-readable name for the
// marked_by column.
//
// The label is resolved and STORED at write time rather than joined at read
// time, for two reasons that both matter here. First, the numeric user ID is
// not unique across the students/teachers/parents tables -- middleware/auth.go
// documents this at length -- so a stored ID joined later could attribute a
// record to whoever happens to share that number. Second, an audit field should
// say what was true when the mark was made; if the account is renamed or
// deleted next term, the history should still show who actually did it.
func attendanceMarkerLabel(r *http.Request) string {
	role, _ := middleware.RoleFromContext(r)
	userID, _ := middleware.UserIDFromContext(r)
	label := strings.TrimSpace(userID)
	switch role {
	case "admin":
		if label != "" {
			return "Admin (" + label + ")"
		}
		return "Admin"
	case "staff":
		if label != "" {
			return "Admin Staff (" + label + ")"
		}
		return "Admin Staff"
	case "teacher":
		if label != "" {
			return "Teacher (" + label + ")"
		}
		return "Teacher"
	}
	if label == "" {
		return "Unknown"
	}
	return label
}

// attendanceHistoryRow is one line of the history table.
//
// MarkedBy and MarkedAt are plain strings and may be empty. Every record
// written before migration 019 genuinely has no recorded author or time, and
// the UI renders an empty value as an em dash rather than guessing -- inventing
// "Admin" for rows nobody attributed would put a name against a record on no
// evidence.
type attendanceHistoryRow struct {
	TeacherID      int    `json:"teacher_id"`
	TeacherName    string `json:"teacher_name"`
	EmployeeNumber string `json:"employee_number"`
	Date           string `json:"date"`
	Status         string `json:"status"`
	MarkedBy       string `json:"marked_by"`
	MarkedAt       string `json:"marked_at"`
}

// parseAttendanceDate accepts YYYY-MM-DD and nothing else, so a typo is a 400
// rather than a silently different window.
func parseAttendanceDate(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

// GetTeacherAttendanceHistory returns attendance records for a date range,
// optionally narrowed to one teacher and to present/absent.
//
// ADMIN AND ADMIN STAFF ONLY, re-checked here as well as on the route. Teacher
// attendance is every employee's record, and there is no per-teacher ownership
// rule that would let a teacher read the staff roll -- so unlike the result
// endpoints, there is no "or the person themselves" case to add.
func (h *TeacherHandler) GetTeacherAttendanceHistory(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" && role != "staff" {
		writeJSONError(w, http.StatusForbidden, "Only an admin or admin staff may view teacher attendance history")
		return
	}

	query := r.URL.Query()

	// Default window: the last 30 days, ending today. Supplied dates are used
	// as given, and either end may be omitted independently.
	to := time.Now().UTC()
	from := to.AddDate(0, 0, -attendanceDefaultRangeDays)
	if raw := strings.TrimSpace(query.Get("to")); raw != "" {
		parsed, ok := parseAttendanceDate(raw)
		if !ok {
			writeJSONError(w, http.StatusBadRequest, "The end date must be in YYYY-MM-DD format")
			return
		}
		to = parsed
	}
	if raw := strings.TrimSpace(query.Get("from")); raw != "" {
		parsed, ok := parseAttendanceDate(raw)
		if !ok {
			writeJSONError(w, http.StatusBadRequest, "The start date must be in YYYY-MM-DD format")
			return
		}
		from = parsed
	}
	if from.After(to) {
		writeJSONError(w, http.StatusBadRequest, "The start date must not be after the end date")
		return
	}
	if to.Sub(from).Hours() > float64(attendanceMaxRangeDays)*24 {
		writeJSONError(w, http.StatusBadRequest,
			"Please choose a date range of at most "+strconv.Itoa(attendanceMaxRangeDays)+" days")
		return
	}

	teacherID := 0
	if raw := strings.TrimSpace(query.Get("teacher_id")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			writeJSONError(w, http.StatusBadRequest, "Invalid teacher ID")
			return
		}
		teacherID = parsed
	}

	// Default to everything. An unrecognised value is rejected rather than
	// silently treated as "all", so a filter that disagrees with the URL is
	// never rendered as a filter that was ignored.
	status := strings.ToLower(strings.TrimSpace(query.Get("status")))
	if status == "" {
		status = "all"
	}
	switch status {
	case "all", "present", "absent":
	default:
		writeJSONError(w, http.StatusBadRequest, "Status must be present, absent or all")
		return
	}

	fromDate := from.Format("2006-01-02")
	toDate := to.Format("2006-01-02")

	rows := make([]attendanceHistoryRow, 0)

	if status == "all" || status == "present" {
		presentRows, err := h.attendancePresentRows(fromDate, toDate, teacherID)
		if err != nil {
			log.Printf("failed to load teacher attendance history: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to load attendance history")
			return
		}
		rows = append(rows, presentRows...)
	}

	if status == "all" || status == "absent" {
		absentRows, err := h.attendanceAbsentRows(fromDate, toDate, teacherID)
		if err != nil {
			log.Printf("failed to derive absent teacher attendance: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to load attendance history")
			return
		}
		rows = append(rows, absentRows...)
	}

	// Sorted newest first, then by name, so "most recent" is the top of the page
	// in every filter combination rather than only in the present-only one.
	sortAttendanceRows(rows)

	truncated := false
	if len(rows) > attendanceMaxRows {
		rows = rows[:attendanceMaxRows]
		truncated = true
	}

	// Totals describe the rows actually returned, so the header can never
	// contradict the table under it.
	presentCount, absentCount := 0, 0
	for _, row := range rows {
		if row.Status == "Present" {
			presentCount++
		} else {
			absentCount++
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"records":       rows,
		"count":         len(rows),
		"present_count": presentCount,
		"absent_count":  absentCount,
		"from":          fromDate,
		"to":            toDate,
		"status":        status,
		"teacher_id":    teacherID,
		"truncated":     truncated,
		"max_rows":      attendanceMaxRows,
	})
}

// attendancePresentRows reads the recorded attendance rows in the window.
func (h *TeacherHandler) attendancePresentRows(fromDate, toDate string, teacherID int) ([]attendanceHistoryRow, error) {
	// $2 = 0 means "every teacher", which is why the predicate is written as
	// ($2 = 0 OR ...) rather than building two query strings: one statement
	// means one plan to reason about and no chance of the two variants drifting.
	rows, err := h.DB.Query(`
		SELECT t.id, t.full_name, t.employee_number,
		       ta.attendance_date,
		       COALESCE(ta.marked_by, ''),
		       ta.marked_at
		FROM teacher_attendance ta
		JOIN teachers t ON t.id = ta.teacher_id
		WHERE ta.attendance_date BETWEEN $1::date AND $3::date
		  AND ($2 = 0 OR t.id = $2)
		  AND t.role = 'teacher'
		ORDER BY ta.attendance_date DESC, t.full_name
		LIMIT $4
	`, fromDate, teacherID, toDate, attendanceMaxRows)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]attendanceHistoryRow, 0)
	for rows.Next() {
		var row attendanceHistoryRow
		var markedAt sql.NullTime
		if err := rows.Scan(&row.TeacherID, &row.TeacherName, &row.EmployeeNumber,
			&row.Date, &row.MarkedBy, &markedAt); err != nil {
			return nil, err
		}
		row.Status = "Present"
		if markedAt.Valid {
			// Stored UTC and rendered UTC. Converting to a local zone here would
			// make the same record read differently depending on where the
			// server happened to run.
			row.MarkedAt = markedAt.Time.UTC().Format(time.RFC3339)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// attendanceAbsentRows derives the days a teacher has no attendance record on,
// restricted to days the school actually took attendance.
//
// The DISTINCT dates from teacher_attendance are the calendar. A date with no
// record for anyone is a day the register was not taken -- a holiday, a
// closure, a day before the school started using this system -- and is not
// reported as absence. Only days where SOME teacher was marked produce absence
// rows for the teachers who were not.
func (h *TeacherHandler) attendanceAbsentRows(fromDate, toDate string, teacherID int) ([]attendanceHistoryRow, error) {
	rows, err := h.DB.Query(`
		SELECT t.id, t.full_name, t.employee_number, d.day
		FROM (
			SELECT DISTINCT attendance_date AS day
			FROM teacher_attendance
			WHERE attendance_date BETWEEN $1::date AND $3::date
		) d
		CROSS JOIN teachers t
		WHERE t.role = 'teacher'
		  AND ($2 = 0 OR t.id = $2)
		  AND NOT EXISTS (
			SELECT 1 FROM teacher_attendance ta
			WHERE ta.teacher_id = t.id AND ta.attendance_date = d.day
		  )
		ORDER BY d.day DESC, t.full_name
		LIMIT $4
	`, fromDate, teacherID, toDate, attendanceMaxRows)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]attendanceHistoryRow, 0)
	for rows.Next() {
		var row attendanceHistoryRow
		if err := rows.Scan(&row.TeacherID, &row.TeacherName, &row.EmployeeNumber, &row.Date); err != nil {
			return nil, err
		}
		row.Status = "Absent"
		// MarkedBy and MarkedAt stay empty: nobody marked this, which is the
		// whole meaning of the row. There is no author to report.
		out = append(out, row)
	}
	return out, rows.Err()
}

// sortAttendanceRows orders the combined present/absent list by date
// descending, then teacher name, so the two sources merge into one coherent
// list instead of appearing as two blocks.
func sortAttendanceRows(rows []attendanceHistoryRow) {
	// A plain insertion sort: the slice is already in near-sorted order (each
	// source is individually ordered by date), and the row cap keeps it small,
	// so this avoids pulling in a comparison closure for a sort.Slice call.
	for i := 1; i < len(rows); i++ {
		current := rows[i]
		j := i - 1
		for j >= 0 && attendanceRowLess(current, rows[j]) {
			rows[j+1] = rows[j]
			j--
		}
		rows[j+1] = current
	}
}

// attendanceRowLess reports whether a should sort before b: newer dates first,
// then by teacher name, then by employee number so two teachers with the same
// name have a stable order.
func attendanceRowLess(a, b attendanceHistoryRow) bool {
	if a.Date != b.Date {
		return a.Date > b.Date
	}
	if a.TeacherName != b.TeacherName {
		return a.TeacherName < b.TeacherName
	}
	return a.EmployeeNumber < b.EmployeeNumber
}
