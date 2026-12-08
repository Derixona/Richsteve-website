package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"school-backend/helpers"
	"school-backend/middleware"
)

type StudentAttendanceHandler struct {
	DB *sql.DB
}

func NewStudentAttendanceHandler(db *sql.DB) *StudentAttendanceHandler {
	return &StudentAttendanceHandler{DB: db}
}

// StudentAttendanceEntry is a single student's status for a session/period
type StudentAttendanceEntry struct {
	StudentID int    `json:"student_id"`
	Status    string `json:"status"` // "present" or "absent"
}

// SaveAttendanceRequest is the payload from the class teacher
type SaveAttendanceRequest struct {
	ClassID int                      `json:"class_id"`
	Date    string                   `json:"date"`   // YYYY-MM-DD
	Period  string                   `json:"period"` // "morning" or "closing"
	Records []StudentAttendanceEntry `json:"records"`
}

// SaveClassAttendance records student attendance twice daily (morning or closing).
// Only the assigned Class Teacher for this class may record attendance.
func (h *StudentAttendanceHandler) SaveClassAttendance(w http.ResponseWriter, r *http.Request) {
	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "Only an authenticated teacher can record class attendance")
		return
	}

	var req SaveAttendanceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	req.Period = strings.ToLower(strings.TrimSpace(req.Period))
	if req.Period != "morning" && req.Period != "closing" {
		writeJSONError(w, http.StatusBadRequest, "Period must be 'morning' or 'closing'")
		return
	}

	parsedDate, err := time.Parse("2006-01-02", strings.TrimSpace(req.Date))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid date format, expected YYYY-MM-DD")
		return
	}
	dateStr := parsedDate.Format("2006-01-02")

	// Server-side enforcement: Teacher must be assigned Class Teacher for this class
	isClassTeacher, err := TeacherIsClassTeacher(h.DB, teacherID, req.ClassID)
	if err != nil {
		log.Printf("failed to check class teacher assignment for teacher %d class %d: %v", teacherID, req.ClassID, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not verify class teacher assignment")
		return
	}
	if !isClassTeacher {
		writeJSONError(w, http.StatusForbidden, "You are not assigned as the class teacher for this class")
		return
	}

	// Every student named must actually be IN this class. The check above
	// proves the teacher owns the class; without this one they could mark
	// attendance for students in other classes by naming their IDs, writing
	// register rows under this class for children who were never in the room.
	// (The same membership rule the score writes enforce via the roster.)
	if len(req.Records) == 0 {
		writeJSONError(w, http.StatusBadRequest, "No attendance records were submitted")
		return
	}
	var className string
	if err := h.DB.QueryRow("SELECT name FROM classes WHERE id = $1", req.ClassID).Scan(&className); err != nil {
		if err == sql.ErrNoRows {
			writeJSONError(w, http.StatusBadRequest, "Class not found")
			return
		}
		log.Printf("failed to resolve class %d for attendance: %v", req.ClassID, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not verify the class roster")
		return
	}
	roster := make(map[int]bool)
	rosterRows, err := h.DB.Query("SELECT id FROM students WHERE class = $1", className)
	if err != nil {
		log.Printf("failed to load roster for class %s: %v", className, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not verify the class roster")
		return
	}
	for rosterRows.Next() {
		var id int
		if err := rosterRows.Scan(&id); err == nil {
			roster[id] = true
		}
	}
	rosterRows.Close()
	if err := rosterRows.Err(); err != nil {
		log.Printf("failed to read roster for class %s: %v", className, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not verify the class roster")
		return
	}
	for _, record := range req.Records {
		status := strings.ToLower(strings.TrimSpace(record.Status))
		if status != "present" && status != "absent" {
			writeJSONError(w, http.StatusBadRequest, "Attendance status must be 'present' or 'absent'")
			return
		}
		if !roster[record.StudentID] {
			writeJSONError(w, http.StatusBadRequest, "A student in this attendance submission is not in the selected class")
			return
		}
	}

	// Resolve active academic session and term
	sessionID, _, _ := helpers.ActiveAcademicSession(h.DB)
	var termID int
	if sessionID > 0 {
		termID, _, _ = helpers.ActiveTerm(h.DB, sessionID)
	}

	marker := attendanceMarkerLabel(r)

	tx, err := h.DB.Begin()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to start database transaction")
		return
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
		INSERT INTO student_attendance (student_id, class_id, attendance_date, period, status, session_id, term_id, marked_by, marked_at)
		VALUES ($1, $2, $3::date, $4, $5, $6, $7, $8, NOW())
		ON CONFLICT (student_id, attendance_date, period) DO UPDATE SET
			status = EXCLUDED.status,
			marked_by = EXCLUDED.marked_by,
			marked_at = NOW()
	`)
	if err != nil {
		log.Printf("failed to prepare attendance upsert statement: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to prepare attendance save")
		return
	}
	defer stmt.Close()

	for _, record := range req.Records {
		// Status and membership were validated against the roster above, so
		// nothing is silently skipped here: every submitted record is written
		// or the whole save fails.
		status := strings.ToLower(strings.TrimSpace(record.Status))
		var sID, tID interface{}
		if sessionID > 0 {
			sID = sessionID
		}
		if termID > 0 {
			tID = termID
		}

		if _, err := stmt.Exec(record.StudentID, req.ClassID, dateStr, req.Period, status, sID, tID, marker); err != nil {
			log.Printf("failed to upsert attendance for student %d: %v", record.StudentID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to save attendance records")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		log.Printf("failed to commit attendance: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to commit attendance")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Class attendance recorded successfully",
		"date":    dateStr,
		"period":  req.Period,
		"count":   len(req.Records),
	})
}

// GetClassAttendanceRecords returns the attendance statuses for students in the class on a specific date and period
func (h *StudentAttendanceHandler) GetClassAttendanceRecords(w http.ResponseWriter, r *http.Request) {
	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "Only a teacher can view class attendance records")
		return
	}

	classIDStr := r.URL.Query().Get("class_id")
	classID, _ := strconv.Atoi(classIDStr)
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	period := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("period")))

	if period == "" {
		period = "morning"
	}
	if dateStr == "" {
		dateStr = time.Now().Format("2006-01-02")
	}

	// If classID is not supplied, use caller's assigned class
	if classID <= 0 {
		err := h.DB.QueryRow("SELECT class_id FROM class_teacher_assignments WHERE teacher_id = $1 ORDER BY class_id LIMIT 1", teacherID).Scan(&classID)
		if err == sql.ErrNoRows {
			writeJSONError(w, http.StatusForbidden, "No class is assigned to you as Class Teacher. Ask the admin to select your class under Change employee role.")
			return
		}
		if err != nil {
			log.Printf("failed to resolve class teacher assignment for teacher %d: %v", teacherID, err)
			writeJSONError(w, http.StatusInternalServerError, "Could not load your class assignment. Please try again.")
			return
		}
	}

	isClassTeacher, err := TeacherIsClassTeacher(h.DB, teacherID, classID)
	if err != nil {
		log.Printf("failed to verify class teacher %d class %d: %v", teacherID, classID, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not verify your class assignment. Please try again.")
		return
	}
	if !isClassTeacher {
		writeJSONError(w, http.StatusForbidden, "You are not the class teacher for this class")
		return
	}

	var className string
	_ = h.DB.QueryRow("SELECT name FROM classes WHERE id = $1", classID).Scan(&className)

	// Fetch active students and their status for this date/period
	rows, err := h.DB.Query(`
		SELECT s.id, s.full_name, s.reg_number, COALESCE(sa.status, 'unrecorded')
		FROM students s
		LEFT JOIN student_attendance sa ON sa.student_id = s.id 
		       AND sa.attendance_date = $1::date 
		       AND sa.period = $2
		WHERE s.class = $3 AND s.status = 'active'
		ORDER BY s.full_name
	`, dateStr, period, className)
	if err != nil {
		log.Printf("failed to query class attendance records: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load attendance records")
		return
	}
	defer rows.Close()

	type studentRow struct {
		ID        int    `json:"student_id"`
		FullName  string `json:"full_name"`
		RegNumber string `json:"reg_number"`
		Status    string `json:"status"` // "present", "absent", or "unrecorded"
	}

	students := make([]studentRow, 0)
	for rows.Next() {
		var s studentRow
		if err := rows.Scan(&s.ID, &s.FullName, &s.RegNumber, &s.Status); err != nil {
			log.Printf("failed to scan student attendance row: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to read attendance records")
			return
		}
		students = append(students, s)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"class_id":   classID,
		"class_name": className,
		"date":       dateStr,
		"period":     period,
		"students":   students,
	})
}

// StudentAttendanceDay represents a single day on the monthly calendar
type StudentAttendanceDay struct {
	Date           string `json:"date"` // YYYY-MM-DD
	DayNumber      int    `json:"day_number"`
	DayOfWeek      int    `json:"day_of_week"` // 0=Sun, 6=Sat
	IsCurrentMonth bool   `json:"is_current_month"`
	IsWeekend      bool   `json:"is_weekend"`
	Morning        string `json:"morning"`      // "present", "absent", or "not_recorded"
	Closing        string `json:"closing"`      // "present", "absent", or "not_recorded"
	DailyStatus    string `json:"daily_status"` // "present", "absent", "partial", "not_recorded"
}

// GetStudentMyAttendance returns the student's personal attendance metrics and monthly calendar.
// Strictly scopes to the authenticated student ID.
func (h *StudentAttendanceHandler) GetStudentMyAttendance(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	userIDStr, ok := middleware.UserIDFromContext(r)
	if !ok || role != "student" {
		writeJSONError(w, http.StatusForbidden, "Only authenticated students can view their attendance dashboard")
		return
	}

	studentID, err := strconv.Atoi(userIDStr)
	if err != nil || studentID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid student session")
		return
	}

	h.writeStudentAttendance(w, r, studentID)
}

// GetParentChildAttendance is read-only and fails closed unless this exact
// parent/child relationship is verified. Never trust a child_id from the page.
func (h *StudentAttendanceHandler) GetParentChildAttendance(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	parentID, ok := middleware.UserIDFromContext(r)
	if !ok || parentID == "" || role != "parent" {
		writeJSONError(w, http.StatusForbidden, "Only parents can view their child's attendance")
		return
	}
	childID, err := strconv.Atoi(r.URL.Query().Get("child_id"))
	if err != nil || childID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "A valid child ID is required")
		return
	}
	var verified bool
	err = h.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM parent_children WHERE parent_id = $1 AND student_id = $2 AND verification_status = 'verified')`, parentID, childID).Scan(&verified)
	if err != nil {
		log.Printf("failed to verify parent-child attendance access: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Could not verify access to this child's attendance")
		return
	}
	if !verified {
		writeJSONError(w, http.StatusForbidden, "You may only view attendance for your verified linked children")
		return
	}
	h.writeStudentAttendance(w, r, childID)
}

// Both the child's page and the parent's compact calendar use the same data
// builder so month navigation, daily statuses and statistics cannot diverge.
func (h *StudentAttendanceHandler) writeStudentAttendance(w http.ResponseWriter, r *http.Request, studentID int) {
	// Month filter: defaults to current month
	monthParam := strings.TrimSpace(r.URL.Query().Get("month"))
	var targetTime time.Time
	if monthParam != "" {
		var parseErr error
		targetTime, parseErr = time.Parse("2006-01", monthParam)
		if parseErr != nil {
			targetTime = time.Now()
		}
	} else {
		targetTime = time.Now()
	}

	year, month, _ := targetTime.Date()
	firstOfMonth := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	lastOfMonth := firstOfMonth.AddDate(0, 1, -1)

	// Fetch all recorded attendance rows for this student
	rows, err := h.DB.Query(`
		SELECT attendance_date, period, status
		FROM student_attendance
		WHERE student_id = $1
		ORDER BY attendance_date ASC, period ASC
	`, studentID)
	if err != nil {
		log.Printf("failed to query student attendance for student %d: %v", studentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load attendance")
		return
	}
	defer rows.Close()

	type sessionRecord struct {
		Morning string
		Closing string
	}
	recordsByDate := make(map[string]*sessionRecord)

	for rows.Next() {
		var aDate time.Time
		var period, status string
		if err := rows.Scan(&aDate, &period, &status); err != nil {
			continue
		}
		dStr := aDate.Format("2006-01-02")
		rec, exists := recordsByDate[dStr]
		if !exists {
			rec = &sessionRecord{Morning: "not_recorded", Closing: "not_recorded"}
			recordsByDate[dStr] = rec
		}
		if period == "morning" {
			rec.Morning = status
		} else if period == "closing" {
			rec.Closing = status
		}
	}

	// Calculate overall statistics across all historical recorded school days
	var totalDaysRecorded, daysPresentCount, daysAbsentCount int
	var currentStreak, bestStreak, tempStreak int

	// Sorted list of all recorded dates
	type dailyResult struct {
		Date   string
		Status string
	}
	var allDailyResults []dailyResult

	// Query distinct dates where attendance was recorded for this student or class
	dateRows, err := h.DB.Query(`
		SELECT DISTINCT attendance_date
		FROM student_attendance
		WHERE student_id = $1
		ORDER BY attendance_date ASC
	`, studentID)
	if err == nil {
		defer dateRows.Close()
		for dateRows.Next() {
			var d time.Time
			if err := dateRows.Scan(&d); err != nil {
				continue
			}
			dStr := d.Format("2006-01-02")
			rec := recordsByDate[dStr]
			if rec == nil {
				continue
			}

			var status string
			if rec.Morning == "present" && rec.Closing == "present" {
				status = "present"
			} else if rec.Morning == "absent" && rec.Closing == "absent" {
				status = "absent"
			} else if rec.Morning == "present" || rec.Closing == "present" {
				status = "partial"
			} else {
				status = "not_recorded"
			}

			if status != "not_recorded" {
				allDailyResults = append(allDailyResults, dailyResult{Date: dStr, Status: status})
				totalDaysRecorded++
				if status == "present" || status == "partial" {
					daysPresentCount++
					tempStreak++
					if tempStreak > bestStreak {
						bestStreak = tempStreak
					}
				} else if status == "absent" {
					daysAbsentCount++
					tempStreak = 0
				}
			}
		}
	}

	currentStreak = tempStreak

	var overallRate int
	if totalDaysRecorded > 0 {
		overallRate = int((float64(daysPresentCount) / float64(totalDaysRecorded)) * 100.0)
	} else {
		overallRate = 100 // default clean state
	}

	// Construct monthly calendar grid matching Reference BA53C17A:
	// Includes leading days from previous month and trailing days of next month to fill grid
	startWeekday := int(firstOfMonth.Weekday()) // 0 = Sunday
	calendarStart := firstOfMonth.AddDate(0, 0, -startWeekday)

	endWeekday := int(lastOfMonth.Weekday())
	calendarEnd := lastOfMonth.AddDate(0, 0, 6-endWeekday)

	var calendarDays []StudentAttendanceDay
	var monthPresentCount, monthAbsentCount int

	for cur := calendarStart; !cur.After(calendarEnd); cur = cur.AddDate(0, 0, 1) {
		dStr := cur.Format("2006-01-02")
		isCurMonth := cur.Month() == month
		isWeekend := cur.Weekday() == time.Saturday || cur.Weekday() == time.Sunday

		morning := "not_recorded"
		closing := "not_recorded"
		dailyStatus := "not_recorded"

		if rec, found := recordsByDate[dStr]; found {
			morning = rec.Morning
			closing = rec.Closing
			if morning == "present" && closing == "present" {
				dailyStatus = "present"
			} else if morning == "absent" && closing == "absent" {
				dailyStatus = "absent"
			} else if morning == "present" || closing == "present" {
				dailyStatus = "partial"
			}
		}

		if isCurMonth {
			if dailyStatus == "present" || dailyStatus == "partial" {
				monthPresentCount++
			} else if dailyStatus == "absent" {
				monthAbsentCount++
			}
		}

		calendarDays = append(calendarDays, StudentAttendanceDay{
			Date:           dStr,
			DayNumber:      cur.Day(),
			DayOfWeek:      int(cur.Weekday()),
			IsCurrentMonth: isCurMonth,
			IsWeekend:      isWeekend,
			Morning:        morning,
			Closing:        closing,
			DailyStatus:    dailyStatus,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"student_id":     studentID,
		"month":          firstOfMonth.Format("January 2006"),
		"month_param":    firstOfMonth.Format("2006-01"),
		"prev_month":     firstOfMonth.AddDate(0, -1, 0).Format("2006-01"),
		"next_month":     firstOfMonth.AddDate(0, 1, 0).Format("2006-01"),
		"overall_rate":   overallRate,
		"days_present":   daysPresentCount,
		"days_absent":    daysAbsentCount,
		"current_streak": currentStreak,
		"best_streak":    bestStreak,
		"month_summary": map[string]interface{}{
			"present": monthPresentCount,
			"absent":  monthAbsentCount,
			"streak":  currentStreak,
		},
		"days": calendarDays,
	})
}

// GetClassAttendanceHistory lists saved student marks for the assigned class.
// Month filtering and pagination bound both the query and the response size.
func (h *StudentAttendanceHandler) GetClassAttendanceHistory(w http.ResponseWriter, r *http.Request) {
	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "Only teachers can view class attendance history")
		return
	}
	month := strings.TrimSpace(r.URL.Query().Get("month"))
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	start, err := time.Parse("2006-01", month)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Month must use YYYY-MM format")
		return
	}
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 || offset > 1000000 {
			writeJSONError(w, http.StatusBadRequest, "Invalid history offset")
			return
		}
	}
	classID := 0
	if raw := r.URL.Query().Get("class_id"); raw != "" {
		classID, err = strconv.Atoi(raw)
		if err != nil || classID <= 0 {
			writeJSONError(w, http.StatusBadRequest, "Invalid class ID")
			return
		}
	} else {
		err := h.DB.QueryRow("SELECT class_id FROM class_teacher_assignments WHERE teacher_id = $1 ORDER BY class_id LIMIT 1", teacherID).Scan(&classID)
		if err == sql.ErrNoRows {
			writeJSONError(w, http.StatusForbidden, "No class is assigned to you as Class Teacher")
			return
		}
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Could not load your class assignment")
			return
		}
	}
	allowed, err := TeacherIsClassTeacher(h.DB, teacherID, classID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Could not verify your class assignment")
		return
	}
	if !allowed {
		writeJSONError(w, http.StatusForbidden, "You are not the class teacher for this class")
		return
	}
	const pageSize = 100
	rows, err := h.DB.Query(`
		SELECT sa.student_id, s.full_name, s.reg_number,
		       TO_CHAR(sa.attendance_date, 'YYYY-MM-DD'), sa.period, sa.status, sa.marked_at
		FROM student_attendance sa
		JOIN students s ON s.id = sa.student_id
		WHERE sa.class_id = $1 AND sa.attendance_date >= $2::date AND sa.attendance_date < $3::date
		ORDER BY sa.attendance_date DESC, sa.period DESC, s.full_name, sa.student_id
		LIMIT $4 OFFSET $5
	`, classID, start.Format("2006-01-02"), start.AddDate(0, 1, 0).Format("2006-01-02"), pageSize+1, offset)
	if err != nil {
		log.Printf("failed to load class %d attendance history: %v", classID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load attendance history")
		return
	}
	defer rows.Close()
	type historyRow struct {
		StudentID int       `json:"student_id"`
		FullName  string    `json:"full_name"`
		RegNumber string    `json:"reg_number"`
		Date      string    `json:"date"`
		Period    string    `json:"period"`
		Status    string    `json:"status"`
		MarkedAt  time.Time `json:"marked_at"`
	}
	records := make([]historyRow, 0)
	for rows.Next() {
		var rec historyRow
		if err := rows.Scan(&rec.StudentID, &rec.FullName, &rec.RegNumber, &rec.Date, &rec.Period, &rec.Status, &rec.MarkedAt); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to read attendance history")
			return
		}
		records = append(records, rec)
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to read attendance history")
		return
	}
	hasMore := len(records) > pageSize
	if hasMore {
		records = records[:pageSize]
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"class_id": classID, "month": month, "records": records,
		"offset": offset, "page_size": pageSize, "has_more": hasMore,
	})
}
