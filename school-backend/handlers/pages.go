package handlers

import (
	"bytes"
	"database/sql"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"school-backend/middleware"
	"school-backend/models"
	"strconv"
	"strings"
	"sync"
	"time"
)

// debugEnabled reports whether verbose error detail should be sent to the
// browser. Set APP_DEBUG=true in .env for local development; leave it unset
// (the default) in production so only a safe, generic message reaches the
// client -- the full detail is *always* written to the server log either
// way, via log.Printf inside writePageError.
func debugEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("APP_DEBUG")), "true")
}

// writePageError logs a clearly labeled, detailed error server-side (e.g.
// "Database error: ...", "Template error: ...") and sends a response to
// the browser: the same detailed message when APP_DEBUG=true, otherwise a
// generic, safe message. This replaces the old behaviour of returning an
// unhelpful "Failed to load dashboard" for every possible failure.
func writePageError(w http.ResponseWriter, status int, label string, err error) {
	if err != nil {
		log.Printf("%s: %v", label, err)
	} else {
		log.Print(label)
	}
	message := "Something went wrong loading this page. Please try again, or contact the school if the problem continues."
	if debugEnabled() {
		if err != nil {
			message = fmt.Sprintf("%s: %v", label, err)
		} else {
			message = label
		}
	}
	http.Error(w, message, status)
}

// currentTermName returns the name of the currently active term, or a
// friendly placeholder when no term is marked active yet.
func currentTermName(db *sql.DB) string {
	var name string
	if err := db.QueryRow("SELECT name FROM terms WHERE status = 'active' ORDER BY id DESC LIMIT 1").Scan(&name); err != nil {
		return "Not set"
	}
	return name
}

// currentSessionName returns the name of the currently active academic
// session, or a friendly placeholder when none is marked active.
func currentSessionName(db *sql.DB) string {
	var name string
	if err := db.QueryRow("SELECT name FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1").Scan(&name); err != nil {
		return "Not set"
	}
	return name
}

// defaultAvatar is the image shown on a profile card when the user has not
// uploaded one. Using a real file (rather than an empty src) means the card
// never renders a broken-image icon.
const defaultAvatar = "/static/assets/img/pngwing.com.png"

// roleLabel maps an internal role to the label shown on the dashboard profile
// card. AdminStaff is spelled "Admin Staff" (with a space) to match how the
// school refers to that account on the profile card.
func roleLabel(role string) string {
	switch role {
	case "admin":
		return "Administrator"
	case "staff":
		return "Admin Staff"
	case "teacher":
		return "Teacher"
	case "student":
		return "Student"
	case "parent":
		return "Parent"
	default:
		return "User"
	}
}

// dashboardProfile resolves the sidebar profile-card data for the signed-in
// user: their real display name, a role label, an avatar URL (falling back to
// a placeholder), and whether first-login setup is still outstanding.
//
// The "NeedsSetup" flag is read from the database (is_first_login), NOT from
// localStorage, so a user cannot make the setup prompt disappear by clearing
// browser storage -- the server is the source of truth. It is cleared only
// when the user actually changes their password (see AuthHandler.ChangePassword).
func (h *PageHandler) dashboardProfile(r *http.Request) map[string]interface{} {
	role, _ := middleware.RoleFromContext(r)
	userID, _ := middleware.UserIDFromContext(r)

	profile := map[string]interface{}{
		"ProfileName":      "",
		"ProfileRoleLabel": roleLabel(role),
		"ProfileAvatar":    defaultAvatar,
		"NeedsSetup":       false,
	}

	var name, avatar string
	var firstLogin bool

	switch role {
	case "student":
		if err := h.DB.QueryRow("SELECT full_name, COALESCE(avatar_path, ''), is_first_login FROM students WHERE id = $1", userID).Scan(&name, &avatar, &firstLogin); err != nil {
			return profile
		}
	case "teacher":
		if err := h.DB.QueryRow("SELECT full_name, COALESCE(avatar_path, ''), is_first_login FROM teachers WHERE id = $1", userID).Scan(&name, &avatar, &firstLogin); err != nil {
			return profile
		}
	case "parent":
		if err := h.DB.QueryRow("SELECT full_name, COALESCE(avatar_path, ''), is_first_login FROM parents WHERE id = $1", userID).Scan(&name, &avatar, &firstLogin); err != nil {
			return profile
		}
	case "admin":
		name = "Admin"
		_ = h.DB.QueryRow("SELECT COALESCE(avatar_path, '') FROM admin_credentials WHERE account_id = $1", "admin").Scan(&avatar)
	case "staff":
		name = "AdminStaff"
		_ = h.DB.QueryRow("SELECT COALESCE(avatar_path, '') FROM admin_credentials WHERE account_id = $1", "admin_staff").Scan(&avatar)
	default:
		// Public pages have no authenticated role.
		return profile
	}

	if strings.TrimSpace(name) != "" {
		profile["ProfileName"] = name
	}
	if strings.TrimSpace(avatar) != "" {
		profile["ProfileAvatar"] = avatar
	}
	profile["NeedsSetup"] = firstLogin
	return profile
}

type PageHandler struct{ DB *sql.DB }

// tmplCache caches each parsed template set, keyed by the joined file paths,
// so pages are parsed once and reused instead of being re-parsed from disk on
// every request. Caching is bypassed while APP_DEBUG=true (see debugEnabled)
// so template edits take effect immediately during development. The cached
// *template.Template is only ever read (never mutated) after Store, which
// makes sharing it across concurrent requests safe.
var tmplCache sync.Map

// render parses (once, see tmplCache) and executes one server-rendered page.
// For role dashboards (any page whose data map contains a "Role" key) it
// first merges in the shared profile-card data via dashboardProfile, so the
// sidebar shows the user's real name, role, avatar, and setup state on every
// page.
func (h *PageHandler) render(w http.ResponseWriter, r *http.Request, files []string, name string, data map[string]interface{}) {
	if data == nil {
		data = map[string]interface{}{}
	}
	if _, isDashboard := data["Role"]; isDashboard {
		for key, value := range h.dashboardProfile(r) {
			// Do not clobber a value a handler already set explicitly.
			if _, exists := data[key]; !exists {
				data[key] = value
			}
		}
	}

	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, filepath.Join(".", file))
	}
	if len(paths) == 0 {
		writePageError(w, http.StatusInternalServerError, "Template error: no template files provided", fmt.Errorf("render(%q) called with an empty file list", name))
		return
	}

	cacheKey := strings.Join(paths, "|")
	var tmpl *template.Template
	if !debugEnabled() {
		if cached, ok := tmplCache.Load(cacheKey); ok {
			tmpl = cached.(*template.Template)
		}
	}
	if tmpl == nil {
		// Verify every template file actually exists *before* handing the
		// list to html/template, so a missing file is reported clearly
		// instead of a generic parse error. This only runs in debug mode:
		// a cached template is already parsed and lives in memory.
		if debugEnabled() {
			for _, p := range paths {
				if _, statErr := os.Stat(p); statErr != nil {
					writePageError(w, http.StatusInternalServerError, "Template error: missing file", fmt.Errorf("%s: %w", p, statErr))
					return
				}
			}
		}
		var parseErr error
		tmpl, parseErr = template.ParseFiles(paths...)
		if parseErr != nil {
			writePageError(w, http.StatusInternalServerError, fmt.Sprintf("Template error: failed to parse %v", paths), parseErr)
			return
		}
		if !debugEnabled() {
			tmplCache.Store(cacheKey, tmpl)
		}
	}
	if tmpl.Lookup(name) == nil {
		writePageError(w, http.StatusInternalServerError, "Template error: template name not found", fmt.Errorf("no template named %q defined in %v (check {{ define %q }} matches ExecuteTemplate)", name, paths, name))
		return
	}
	var output bytes.Buffer
	if err := tmpl.ExecuteTemplate(&output, name, data); err != nil {
		writePageError(w, http.StatusInternalServerError, fmt.Sprintf("Template error: failed to execute %q", name), err)
		return
	}
	_, _ = w.Write(output.Bytes())
}

// Home renders the public landing page with LIVE statistics pulled from the
// database instead of the hardcoded placeholder numbers that used to live in
// the template ("1,200+ Students", "65+ staff", "98% Parents satisfied").
//
// There is no "parent satisfaction" data anywhere in the schema, so that
// invented metric is deliberately dropped rather than faked; it is replaced
// with the number of registered parents, which is a real, countable fact.
// A single query with three scalar sub-selects fetches all three counts in one
// round trip (important on Neon, where each round trip carries latency).
func (h *PageHandler) Home(w http.ResponseWriter, r *http.Request) {
	var totalStudents, totalTeachers, totalParents int
	err := h.DB.QueryRow(`
		SELECT
			(SELECT COUNT(*) FROM students WHERE role = 'student' AND status = 'active'),
			(SELECT COUNT(*) FROM teachers),
			(SELECT COUNT(*) FROM parents)
	`).Scan(&totalStudents, &totalTeachers, &totalParents)
	if err != nil {
		// Statistics are decorative -- a failure here must not take down the
		// whole public home page. Log it and render with zeros.
		log.Printf("Database error: failed to load home statistics: %v", err)
	}
	h.render(w, r, []string{"frontend/templates/layout.html", "frontend/templates/public/home.html"}, "layout", map[string]interface{}{
		"Title":         "Home",
		"TotalStudents": totalStudents,
		"TotalTeachers": totalTeachers,
		"TotalParents":  totalParents,
	})
}

func (h *PageHandler) Gallery(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/layout.html", "frontend/templates/public/gallery.html"}, "layout", map[string]interface{}{"Title": "Gallery"})
}

func (h *PageHandler) LoginPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/public/login.html"}, "login", map[string]interface{}{"Title": "Login"})
}

func (h *PageHandler) AdminDashboard(w http.ResponseWriter, r *http.Request) {
	var totalStudents, totalTeachers, totalParents, teachersPresent, newRegistrations, pendingPayments int
	queries := []struct {
		query  string
		target *int
	}{
		{"SELECT COUNT(*) FROM students WHERE role = 'student' AND status = 'active'", &totalStudents},
		{"SELECT COUNT(*) FROM teachers", &totalTeachers},
		{"SELECT COUNT(*) FROM parents", &totalParents},
		{"SELECT COUNT(*) FROM teachers WHERE is_present = true", &teachersPresent},
		{"SELECT COUNT(*) FROM students WHERE role = 'student' AND created_at >= NOW() - INTERVAL '7 days'", &newRegistrations},
		{"SELECT COUNT(*) FROM payments WHERE payment_status = 'pending'", &pendingPayments},
	}
	for _, item := range queries {
		if err := h.DB.QueryRow(item.query).Scan(item.target); err != nil {
			writePageError(w, http.StatusInternalServerError, fmt.Sprintf("Database error: query failed (%s)", item.query), err)
			return
		}
	}
	type RecentStudent struct {
		FullName, RegNumber, Role, CreatedAt string
	}
	recent := make([]RecentStudent, 0)
	rows, err := h.DB.Query("SELECT full_name, reg_number, role, created_at FROM students WHERE role = 'student' ORDER BY created_at DESC LIMIT 5")
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query recent students", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var student RecentStudent
		var createdAt time.Time
		if err := rows.Scan(&student.FullName, &student.RegNumber, &student.Role, &createdAt); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to scan recent student row", err)
			return
		}
		student.CreatedAt = createdAt.Format("Jan 2, 2006")
		recent = append(recent, student)
	}
	if err := rows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: error iterating recent students", err)
		return
	}
	type TeacherAttendance struct {
		ID                int
		FullName, Subject string
		IsPresent         bool
	}
	teachers := make([]TeacherAttendance, 0)
	tRows, err := h.DB.Query("SELECT id, full_name, subject, is_present FROM teachers")
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query teachers", err)
		return
	}
	defer tRows.Close()
	for tRows.Next() {
		var teacher TeacherAttendance
		if err := tRows.Scan(&teacher.ID, &teacher.FullName, &teacher.Subject, &teacher.IsPresent); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to scan teacher row", err)
			return
		}
		teachers = append(teachers, teacher)
	}
	if err := tRows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: error iterating teachers", err)
		return
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/dashboard.html"}, "dashboard-layout", map[string]interface{}{
		"Title": "Admin Dashboard", "Role": "admin",
		"TotalStudents": totalStudents, "TotalTeachers": totalTeachers, "TotalParents": totalParents,
		"TeachersPresent": teachersPresent, "NewRegistrations": newRegistrations, "PendingPayments": pendingPayments,
		"RecentStudents": recent, "Teachers": teachers,
		"CurrentSession": currentSessionName(h.DB), "CurrentTerm": currentTermName(h.DB),
	})
}

func (h *PageHandler) Registration(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/registration.html"}, "dashboard-layout", map[string]interface{}{"Title": "Registration", "Role": "admin", "UserName": "Admin"})
}

func (h *PageHandler) Students(w http.ResponseWriter, r *http.Request) {
	// Graduated/inactive/transferred students have their own dedicated view
	// (Graduated Students); the normal student directory only ever shows
	// currently active students.
	students := make([]models.Student, 0)
	rows, err := h.DB.Query("SELECT id, full_name, phone_number, email, class, session, payment, reg_number, user_name, password_hashed, is_first_login, role, status, COALESCE(gender, ''), created_at, COALESCE(avatar_path, '') FROM students WHERE status = 'active' ORDER BY full_name")
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query students", err)
		return
	}
	defer rows.Close()
	var firstLoginPending, maleCount, femaleCount int
	for rows.Next() {
		var student models.Student
		if err := rows.Scan(&student.ID, &student.FullName, &student.PhoneNumber, &student.Email, &student.Class, &student.Session, &student.Payment, &student.RegNumber, &student.UserName, &student.PasswordHashed, &student.IsFirstLogin, &student.Role, &student.Status, &student.Gender, &student.CreatedAt, &student.AvatarPath); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to scan student row", err)
			return
		}
		if student.IsFirstLogin {
			firstLoginPending++
		}
		switch student.Gender {
		case "male":
			maleCount++
		case "female":
			femaleCount++
		}
		students = append(students, student)
	}
	if err := rows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: error iterating students", err)
		return
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/students.html"}, "dashboard-layout", map[string]interface{}{
		"Title": "Students", "Role": "admin", "UserName": "Admin", "Students": students,
		"FirstLoginPending": firstLoginPending, "MaleCount": maleCount, "FemaleCount": femaleCount,
	})
}

func (h *PageHandler) Teachers(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/teachers.html"}, "dashboard-layout", map[string]interface{}{"Title": "Teachers", "Role": "admin", "UserName": "Admin", "Teachers": h.teacherList()})
}

func (h *PageHandler) teacherList() []models.Teacher {
	teachers := make([]models.Teacher, 0)
	rows, err := h.DB.Query("SELECT id, full_name, phone_number, email, employee_number, subject, employee_role, user_name, password_hashed, is_first_login, is_present, role, created_at, COALESCE(avatar_path, '') FROM teachers")
	if err != nil {
		log.Printf("Database error: failed to query teachers: %v", err)
		return teachers
	}
	defer rows.Close()
	for rows.Next() {
		var teacher models.Teacher
		if err := rows.Scan(&teacher.ID, &teacher.FullName, &teacher.PhoneNumber, &teacher.Email, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.UserName, &teacher.PasswordHashed, &teacher.IsFirstLogin, &teacher.IsPresent, &teacher.Role, &teacher.CreatedAt, &teacher.AvatarPath); err != nil {
			log.Printf("Database error: failed to scan teacher row: %v", err)
			continue
		}
		teachers = append(teachers, teacher)
	}
	if err := rows.Err(); err != nil {
		log.Printf("Database error: error iterating teachers: %v", err)
	}
	return teachers
}

func (h *PageHandler) Emails(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/emails.html"}, "dashboard-layout", map[string]interface{}{"Title": "Send Emails", "Role": "admin", "UserName": "Admin"})
}

func (h *PageHandler) Attendance(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/teachers.html"}, "dashboard-layout", map[string]interface{}{"Title": "Attendance", "Role": "admin", "UserName": "Admin", "Teachers": h.teacherList()})
}

func (h *PageHandler) Results(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/results.html"}, "dashboard-layout", map[string]interface{}{"Title": "Results", "Role": "admin", "UserName": "Admin"})
}

// AdminSettings serves the account settings page for both the admin and the
// admin-staff accounts. The two are configured the same way (environment
// credentials with a database override) and share the same avatar/password
// endpoints, so they share one page instead of a duplicated staff copy.
func (h *PageHandler) AdminSettings(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "staff" {
		role = "admin"
	}
	name := "Admin"
	if role == "staff" {
		name = "AdminStaff"
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/settings.html"}, "dashboard-layout", map[string]interface{}{"Title": "Settings", "Role": role, "UserName": name})
}

func (h *PageHandler) AdminParents(w http.ResponseWriter, r *http.Request) {
	type ParentRow struct {
		ID            int
		FullName      string
		Email         string
		PhoneNumber   string
		ChildrenCount int
	}
	parents := make([]ParentRow, 0)
	// One query reports every parent together with how many children are
	// linked to them (LEFT JOIN keeps parents with zero child links). This
	// avoids a separate COUNT(*) round trip per parent (important on Neon).
	rows, err := h.DB.Query(`
		SELECT p.id, p.full_name, p.email, p.phone_number, COUNT(pc.student_id)
		FROM parents p
		LEFT JOIN parent_children pc ON pc.parent_id = p.id
		GROUP BY p.id, p.full_name, p.email, p.phone_number
		ORDER BY p.full_name ASC
	`)
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query parents", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var p ParentRow
		if err := rows.Scan(&p.ID, &p.FullName, &p.Email, &p.PhoneNumber, &p.ChildrenCount); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to scan parent row", err)
			return
		}
		parents = append(parents, p)
	}
	if err := rows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: error iterating parents", err)
		return
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/parents.html"}, "dashboard-layout", map[string]interface{}{"Title": "Parents", "Role": "admin", "UserName": "Admin", "Parents": parents})
}
func (h *PageHandler) Payments(w http.ResponseWriter, r *http.Request) {
	type PaymentRow struct {
		ID                                                  int
		StudentID                                           int
		StudentName, StudentRegNumber, StudentClass, PaidBy string
		AmountPaid                                          float64
		DatePaid                                            string
		PaymentSucceed                                      bool
		PaymentMethod, ApprovedBy                           string
	}
	payments := make([]PaymentRow, 0)
	rows, err := h.DB.Query("SELECT id, student_id, student_name, student_reg_number, student_class, paid_by, amount_paid, date_paid, payment_succeed, payment_method, COALESCE(approved_by, '') FROM payments ORDER BY payment_succeed ASC, date_paid DESC")
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query payments", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var payment PaymentRow
		var datePaid time.Time
		if err := rows.Scan(&payment.ID, &payment.StudentID, &payment.StudentName, &payment.StudentRegNumber, &payment.StudentClass, &payment.PaidBy, &payment.AmountPaid, &datePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.ApprovedBy); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to scan payment row", err)
			return
		}
		payment.DatePaid = datePaid.Format("Jan 2, 2006")
		payments = append(payments, payment)
	}
	if err := rows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: error iterating payments", err)
		return
	}
	var pendingCount int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM payments WHERE payment_succeed = false").Scan(&pendingCount); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to count pending payments", err)
		return
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/payments.html"}, "dashboard-layout", map[string]interface{}{"Title": "Payments", "Role": "admin", "UserName": "Admin", "Payments": payments, "PendingCount": pendingCount})
}

// ClassManagement renders the centralized class list. Clicking a class in
// this page shows only the active students currently in it (via the
// /classes/{id}/students API) -- never students from other classes.
func (h *PageHandler) ClassManagement(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/classes.html"}, "dashboard-layout", map[string]interface{}{"Title": "Class Management", "Role": role, "UserName": "Admin"})
}

// AcademicSessions renders the academic session & term management page.
func (h *PageHandler) AcademicSessions(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/academic-sessions.html"}, "dashboard-layout", map[string]interface{}{"Title": "Academic Sessions", "Role": "admin", "UserName": "Admin"})
}

// Promotion renders the end-of-term promotion workflow: pick a class, see
// who is eligible, and promote them to the next class (or graduate SS 3).
func (h *PageHandler) Promotion(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/promotion.html"}, "dashboard-layout", map[string]interface{}{"Title": "Promotion", "Role": role, "UserName": "Admin"})
}

// GraduatedStudents renders the dedicated list of graduated students --
// searchable, with academic history, kept separate from active-class lists.
func (h *PageHandler) GraduatedStudents(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/graduated-students.html"}, "dashboard-layout", map[string]interface{}{"Title": "Graduated Students", "Role": role, "UserName": "Admin"})
}

// FeeStructures renders the admin page for defining what is due per
// class/session/term -- the source of truth the student payment page and
// Paystack initialization both read from.
func (h *PageHandler) FeeStructures(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/fees.html"}, "dashboard-layout", map[string]interface{}{"Title": "Fee Structures", "Role": "admin", "UserName": "Admin"})
}

func (h *PageHandler) AdminStaffDashboard(w http.ResponseWriter, r *http.Request) {
	var totalStudents, totalParents, readyResults, pendingReview int
	// NOTE: publication status lives on result_publications (one row per
	// class/session/term), not on the individual `results` rows -- there is
	// no `results.status` column. Querying that non-existent column used to
	// be silently ignored (`_ = ...`), so this dashboard always showed 0/0
	// without ever surfacing the failure.
	queries := []struct {
		label  string
		query  string
		target *int
	}{
		{"count students", "SELECT COUNT(*) FROM students WHERE role = 'student'", &totalStudents},
		{"count parents", "SELECT COUNT(*) FROM parents", &totalParents},
		{"count published result publications", "SELECT COUNT(*) FROM result_publications WHERE status = 'published'", &readyResults},
		{"count pending result publications", "SELECT COUNT(*) FROM result_publications WHERE status IN ('draft', 'compiled')", &pendingReview},
	}
	for _, item := range queries {
		if err := h.DB.QueryRow(item.query).Scan(item.target); err != nil {
			writePageError(w, http.StatusInternalServerError, fmt.Sprintf("Database error: failed to %s", item.label), err)
			return
		}
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin-staff/dashboard.html"}, "dashboard-layout", map[string]interface{}{"Title": "Admin Staff Dashboard", "Role": "staff", "UserName": "Admin Staff", "TotalStudents": totalStudents, "TotalParents": totalParents, "ReadyResults": readyResults, "PendingReview": pendingReview})
}

func (h *PageHandler) AdminStaffAddStudent(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin-staff/add-student.html"}, "dashboard-layout", map[string]interface{}{"Title": "Add Student", "Role": "staff", "UserName": "Admin Staff"})
}

func (h *PageHandler) AdminStaffAddParent(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin-staff/add-parent.html"}, "dashboard-layout", map[string]interface{}{"Title": "Add Parent", "Role": "staff", "UserName": "Admin Staff"})
}

func (h *PageHandler) AdminStaffResults(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/results.html"}, "dashboard-layout", map[string]interface{}{"Title": "Results", "Role": "staff", "UserName": "Admin Staff"})
}

func (h *PageHandler) AdminStaffResultEntry(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin-staff/result-entry.html"}, "dashboard-layout", map[string]interface{}{"Title": "Result Entry", "Role": "staff", "UserName": "Admin Staff"})
}

func (h *PageHandler) AdminStaffResultCompilation(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/results.html"}, "dashboard-layout", map[string]interface{}{"Title": "Result Compilation", "Role": "staff", "UserName": "Admin Staff"})
}

// currentStudent loads the authenticated student's own profile row using the
// user ID stored in the request context by the auth middleware.
func (h *PageHandler) currentStudent(r *http.Request) (models.Student, bool) {
	var student models.Student
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		return student, false
	}
	if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, class, session, payment, reg_number, user_name, is_first_login, role, created_at FROM students WHERE id = $1",
		userID).Scan(&student.ID, &student.FullName, &student.PhoneNumber, &student.Email, &student.Class, &student.Session, &student.Payment, &student.RegNumber, &student.UserName, &student.IsFirstLogin, &student.Role, &student.CreatedAt); err != nil {
		log.Printf("Database error: failed to load student profile for user %q: %v", userID, err)
		return student, false
	}
	return student, true
}

func (h *PageHandler) StudentDashboard(w http.ResponseWriter, r *http.Request) {
	student, ok := h.currentStudent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: student record not found for the logged-in user", nil)
		return
	}

	// Real published results (replaces the previous hardcoded Mathematics/
	// English rows and fabricated "94% attendance / B+ average" stats).
	type recentResultRow struct {
		Subject    string
		TotalScore float64
		Grade      string
		Term       string
	}
	recentResults := make([]recentResultRow, 0)
	var publishedCount int
	var averageScore float64
	rows, err := h.DB.Query("SELECT subject, total_score, grade, term FROM results WHERE student_id = $1 AND is_published = TRUE ORDER BY id DESC LIMIT 5", student.ID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var row recentResultRow
			if rows.Scan(&row.Subject, &row.TotalScore, &row.Grade, &row.Term) == nil {
				recentResults = append(recentResults, row)
			}
		}
	}
	_ = h.DB.QueryRow("SELECT COUNT(*), COALESCE(AVG(total_score), 0) FROM results WHERE student_id = $1 AND is_published = TRUE", student.ID).Scan(&publishedCount, &averageScore)

	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/dashboard.html"}, "dashboard-layout", map[string]interface{}{
		"Title": "Student Dashboard", "Role": "student", "UserName": student.FullName, "StudentName": student.FullName,
		"RegNumber": student.RegNumber, "Class": student.Class, "Session": currentSessionName(h.DB), "Term": currentTermName(h.DB),
		"RecentResults": recentResults, "PublishedCount": publishedCount, "AverageScore": fmt.Sprintf("%.1f", averageScore),
	})
}

func (h *PageHandler) TeacherDashboard(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		writePageError(w, http.StatusUnauthorized, "Authentication error: no user ID in request context", nil)
		return
	}

	teacherID, err := strconv.Atoi(userID)
	if err != nil {
		writePageError(w, http.StatusUnauthorized, "Authentication error: teacher user ID is not numeric", err)
		return
	}

	var teacher models.Teacher
	var lastPresentAt sql.NullTime
	err = h.DB.QueryRow("SELECT full_name, employee_number, subject, employee_role, is_present, last_present_at, avatar_path FROM teachers WHERE id = $1 AND role = 'teacher'", teacherID).Scan(&teacher.FullName, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.IsPresent, &lastPresentAt, &teacher.AvatarPath)
	if err != nil {
		writePageError(w, http.StatusNotFound, "Database error: teacher record not found", err)
		return
	}
	if lastPresentAt.Valid {
		teacher.LastPresentAt = lastPresentAt.Time
	}

	var daysPresent int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM teacher_attendance WHERE teacher_id = $1", teacherID).Scan(&daysPresent); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to count teacher attendance", err)
		return
	}
	rows, err := h.DB.Query("SELECT attendance_date FROM teacher_attendance WHERE teacher_id = $1 ORDER BY attendance_date DESC LIMIT 10", teacherID)
	if err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: failed to query teacher attendance history", err)
		return
	}
	defer rows.Close()
	attendanceDates := make([]string, 0, 10)
	for rows.Next() {
		var date time.Time
		if err := rows.Scan(&date); err != nil {
			writePageError(w, http.StatusInternalServerError, "Database error: failed to scan attendance date", err)
			return
		}
		attendanceDates = append(attendanceDates, date.Format("Monday, January 2, 2006"))
	}
	if err := rows.Err(); err != nil {
		writePageError(w, http.StatusInternalServerError, "Database error: error iterating attendance history", err)
		return
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/teacher/dashboard.html"}, "dashboard-layout", map[string]interface{}{"Title": "Teacher Dashboard", "Role": "teacher", "Teacher": teacher, "DaysPresent": daysPresent, "AttendanceDates": attendanceDates})
}

func (h *PageHandler) TeacherSettings(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		writePageError(w, http.StatusUnauthorized, "Authentication error: no user ID in request context", nil)
		return
	}
	var teacher models.Teacher
	if err := h.DB.QueryRow("SELECT full_name, employee_number, subject, employee_role, avatar_path FROM teachers WHERE id = $1 AND role = 'teacher'", userID).Scan(&teacher.FullName, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.AvatarPath); err != nil {
		writePageError(w, http.StatusNotFound, "Database error: teacher record not found", err)
		return
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/teacher/settings.html"}, "dashboard-layout", map[string]interface{}{"Title": "Teacher Settings", "Role": "teacher", "Teacher": teacher})
}

func (h *PageHandler) Result(w http.ResponseWriter, r *http.Request) {
	student, ok := h.currentStudent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: student record not found for the logged-in user", nil)
		return
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/result.html"}, "dashboard-layout", map[string]interface{}{"Title": "My Results", "Role": "student", "UserName": student.FullName, "StudentName": student.FullName, "RegNumber": student.RegNumber, "Class": student.Class})
}

func (h *PageHandler) Payment(w http.ResponseWriter, r *http.Request) {
	student, ok := h.currentStudent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: student record not found for the logged-in user", nil)
		return
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/payment.html"}, "dashboard-layout", map[string]interface{}{
		"Title": "Make Payment", "Role": "student", "UserName": student.FullName, "StudentName": student.FullName,
		"RegNumber": student.RegNumber, "Class": student.Class, "Session": student.Session, "Email": student.Email,
		"PaystackPublicKey": strings.TrimSpace(os.Getenv("PAYSTACK_PUBLIC_KEY")),
	})
}

func (h *PageHandler) PaymentHistory(w http.ResponseWriter, r *http.Request) {
	student, ok := h.currentStudent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: student record not found for the logged-in user", nil)
		return
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/payment-history.html"}, "dashboard-layout", map[string]interface{}{
		"Title": "Payment History", "Role": "student", "UserName": student.FullName, "StudentName": student.FullName,
		"RegNumber": student.RegNumber, "Class": student.Class, "Session": student.Session,
	})
}

func (h *PageHandler) Timetable(w http.ResponseWriter, r *http.Request) {
	student, ok := h.currentStudent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: student record not found for the logged-in user", nil)
		return
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/timetables.html"}, "dashboard-layout", map[string]interface{}{"Title": "Timetable", "Role": "student", "UserName": student.FullName, "StudentName": student.FullName, "Class": student.Class})
}

func (h *PageHandler) Settings(w http.ResponseWriter, r *http.Request) {
	student, ok := h.currentStudent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: student record not found for the logged-in user", nil)
		return
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/settings.html"}, "dashboard-layout", map[string]interface{}{"Title": "Settings", "Role": "student", "UserName": student.FullName, "Student": student})
}

// currentParent loads the authenticated parent's own profile row, plus a
// summary of their first linked child (if any) for dashboard display.
func (h *PageHandler) currentParent(r *http.Request) (models.Parent, bool) {
	var parent models.Parent
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		return parent, false
	}
	if err := h.DB.QueryRow("SELECT id, full_name, phone_number, email, user_name, is_first_login, role, child_reg_number, created_at FROM parents WHERE id = $1",
		userID).Scan(&parent.ID, &parent.FullName, &parent.PhoneNumber, &parent.Email, &parent.UserName, &parent.IsFirstLogin, &parent.Role, &parent.ChildRegNumber, &parent.CreatedAt); err != nil {
		log.Printf("Database error: failed to load parent profile for user %q: %v", userID, err)
		return parent, false
	}
	return parent, true
}

type childSummary struct {
	ID         int
	FullName   string
	RegNumber  string
	Class      string
	AvatarPath string
}

// linkedChildren returns every student linked to the given parent via
// parent_children, ordered by name.
func (h *PageHandler) linkedChildren(parentID int) []childSummary {
	children := make([]childSummary, 0)
	rows, err := h.DB.Query(`
		SELECT s.id, s.full_name, s.reg_number, s.class, COALESCE(s.avatar_path, '')
		FROM students s
		JOIN parent_children pc ON s.id = pc.student_id
		WHERE pc.parent_id = $1
		ORDER BY s.full_name
	`, parentID)
	if err != nil {
		return children
	}
	defer rows.Close()
	for rows.Next() {
		var c childSummary
		if rows.Scan(&c.ID, &c.FullName, &c.RegNumber, &c.Class, &c.AvatarPath) == nil {
			children = append(children, c)
		}
	}
	return children
}

func (h *PageHandler) ParentDashboard(w http.ResponseWriter, r *http.Request) {
	parent, ok := h.currentParent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: parent record not found for the logged-in user", nil)
		return
	}
	children := h.linkedChildren(parent.ID)
	childName, childClass := "No child linked yet", "-"
	var childID int
	if len(children) > 0 {
		childName = children[0].FullName
		childClass = children[0].Class
		childID = children[0].ID
	}

	// Real payment status for the first linked child, for the current
	// active session/term -- replaces the previous hardcoded "Paid".
	paymentStatus := "No fees on record"
	if childID != 0 {
		var pendingCount int
		if err := h.DB.QueryRow("SELECT COUNT(*) FROM payments WHERE student_id = $1 AND payment_status = 'pending'", childID).Scan(&pendingCount); err == nil {
			if pendingCount > 0 {
				paymentStatus = "Pending"
			} else {
				var successCount int
				if err := h.DB.QueryRow("SELECT COUNT(*) FROM payments WHERE student_id = $1 AND payment_status = 'success'", childID).Scan(&successCount); err == nil && successCount > 0 {
					paymentStatus = "Paid"
				}
			}
		}
	}

	// Real recent published results for the first linked child -- replaces
	// the previous hardcoded Mathematics/English rows.
	type recentResultRow struct {
		Subject, Grade string
		TotalScore     float64
	}
	recentResults := make([]recentResultRow, 0)
	if childID != 0 {
		rows, err := h.DB.Query("SELECT subject, total_score, grade FROM results WHERE student_id = $1 AND is_published = TRUE ORDER BY id DESC LIMIT 5", childID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var row recentResultRow
				if rows.Scan(&row.Subject, &row.TotalScore, &row.Grade) == nil {
					recentResults = append(recentResults, row)
				}
			}
		}
	}

	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/parent/dashboard.html"}, "dashboard-layout", map[string]interface{}{
		"Title": "Parent Dashboard", "Role": "parent", "UserName": parent.FullName, "ParentName": parent.FullName,
		"ChildName": childName, "ChildClass": childClass, "Children": children,
		"PaymentStatus": paymentStatus, "RecentResults": recentResults,
		"CurrentSession": currentSessionName(h.DB), "CurrentTerm": currentTermName(h.DB),
	})
}

func (h *PageHandler) ParentChildren(w http.ResponseWriter, r *http.Request) {
	parent, ok := h.currentParent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: parent record not found for the logged-in user", nil)
		return
	}
	children := h.linkedChildren(parent.ID)
	childName, childClass := "No child linked yet", "-"
	if len(children) > 0 {
		childName = children[0].FullName
		childClass = children[0].Class
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/parent/dashboard.html"}, "dashboard-layout", map[string]interface{}{"Title": "My Children", "Role": "parent", "UserName": parent.FullName, "ParentName": parent.FullName, "ChildName": childName, "ChildClass": childClass, "Children": children})
}

func (h *PageHandler) ParentResult(w http.ResponseWriter, r *http.Request) {
	parent, ok := h.currentParent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: parent record not found for the logged-in user", nil)
		return
	}
	children := h.linkedChildren(parent.ID)
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/result.html"}, "dashboard-layout", map[string]interface{}{"Title": "Child Results", "Role": "parent", "UserName": parent.FullName, "Children": children})
}

func (h *PageHandler) News(w http.ResponseWriter, r *http.Request) {
	parent, ok := h.currentParent(r)
	if !ok {
		writePageError(w, http.StatusNotFound, "Database error: parent record not found for the logged-in user", nil)
		return
	}
	h.render(w, r, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/parent/news.html"}, "dashboard-layout", map[string]interface{}{"Title": "School News", "Role": "parent", "UserName": parent.FullName})
}
