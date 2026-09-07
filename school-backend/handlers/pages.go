package handlers

import (
	"bytes"
	"database/sql"
	"html/template"
	"net/http"
	"path/filepath"
	"school-backend/middleware"
	"school-backend/models"
	"strconv"
	"time"
)

type PageHandler struct{ DB *sql.DB }

func (h *PageHandler) render(w http.ResponseWriter, files []string, name string, data interface{}) {
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, filepath.Join(".", file))
	}
	if len(paths) == 0 {
		http.Error(w, "No template files provided", http.StatusInternalServerError)
		return
	}
	tmpl, err := template.ParseFiles(paths...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var output bytes.Buffer
	if err := tmpl.ExecuteTemplate(&output, name, data); err != nil {
		http.Error(w, "Failed to render page", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(output.Bytes())
}

func (h *PageHandler) Home(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/layout.html", "frontend/templates/public/home.html"}, "layout", map[string]interface{}{"Title": "Home"})
}
func (h *PageHandler) Gallery(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/layout.html", "frontend/templates/public/gallery.html"}, "layout", map[string]interface{}{"Title": "Gallery"})
}
func (h *PageHandler) LoginPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/public/login.html"}, "login", map[string]interface{}{"Title": "Login"})
}

func (h *PageHandler) AdminDashboard(w http.ResponseWriter, r *http.Request) {
	var totalStudents, teachersPresent, newRegistrations, pendingPayments int
	queries := []struct {
		query  string
		target *int
	}{
		{"SELECT COUNT(*) FROM students WHERE role = 'student'", &totalStudents},
		{"SELECT COUNT(*) FROM teachers WHERE is_present = true", &teachersPresent},
		{"SELECT COUNT(*) FROM students WHERE role = 'student' AND created_at >= DATE_SUB(NOW(), INTERVAL 7 DAY)", &newRegistrations},
		{"SELECT COUNT(*) FROM payments WHERE payment_succeed = false", &pendingPayments},
	}
	for _, item := range queries {
		if err := h.DB.QueryRow(item.query).Scan(item.target); err != nil {
			http.Error(w, "Failed to load dashboard", http.StatusInternalServerError)
			return
		}
	}
	type RecentStudent struct{ FullName, RegNumber, Role, CreatedAt string }
	recent := make([]RecentStudent, 0)
	rows, err := h.DB.Query("SELECT full_name, reg_number, role, created_at FROM students WHERE role = 'student' ORDER BY created_at DESC LIMIT 5")
	if err != nil {
		http.Error(w, "Failed to load dashboard", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var student RecentStudent
		var createdAt time.Time
		if err := rows.Scan(&student.FullName, &student.RegNumber, &student.Role, &createdAt); err != nil {
			http.Error(w, "Failed to load dashboard", http.StatusInternalServerError)
			return
		}
		student.CreatedAt = createdAt.Format("Jan 2, 2006")
		recent = append(recent, student)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Failed to load dashboard", http.StatusInternalServerError)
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
		http.Error(w, "Failed to load dashboard", http.StatusInternalServerError)
		return
	}
	defer tRows.Close()
	for tRows.Next() {
		var teacher TeacherAttendance
		if err := tRows.Scan(&teacher.ID, &teacher.FullName, &teacher.Subject, &teacher.IsPresent); err != nil {
			http.Error(w, "Failed to load dashboard", http.StatusInternalServerError)
			return
		}
		teachers = append(teachers, teacher)
	}
	if err := tRows.Err(); err != nil {
		http.Error(w, "Failed to load dashboard", http.StatusInternalServerError)
		return
	}
	tmpl, err := template.ParseFiles("frontend/templates/dashboard-layout.html", "frontend/templates/admin/dashboard.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := tmpl.ExecuteTemplate(w, "dashboard-layout", map[string]interface{}{"Title": "Admin Dashboard", "Role": "admin", "TotalStudents": totalStudents, "TeachersPresent": teachersPresent, "NewRegistrations": newRegistrations, "PendingPayments": pendingPayments, "RecentStudents": recent, "Teachers": teachers}); err != nil {
		http.Error(w, "Failed to render page", http.StatusInternalServerError)
	}
}

func (h *PageHandler) Registration(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/registration.html"}, "dashboard-layout", map[string]interface{}{"Title": "Registration", "Role": "admin", "UserName": "Admin"})
}
func (h *PageHandler) Students(w http.ResponseWriter, r *http.Request) {
	students := make([]models.Student, 0)
	rows, err := h.DB.Query("SELECT id, full_name, phone_number, email, class, session, payment, reg_number, user_name, password_hashed, is_first_login, role, created_at FROM students")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var student models.Student
			if rows.Scan(&student.ID, &student.FullName, &student.PhoneNumber, &student.Email, &student.Class, &student.Session, &student.Payment, &student.RegNumber, &student.UserName, &student.PasswordHashed, &student.IsFirstLogin, &student.Role, &student.CreatedAt) == nil {
				students = append(students, student)
			}
		}
	}
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/students.html"}, "dashboard-layout", map[string]interface{}{"Title": "Students", "Role": "admin", "UserName": "Admin", "Students": students})
}
func (h *PageHandler) Teachers(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/teachers.html"}, "dashboard-layout", map[string]interface{}{"Title": "Teachers", "Role": "admin", "UserName": "Admin", "Teachers": h.teacherList()})
}
func (h *PageHandler) teacherList() []models.Teacher {
	teachers := make([]models.Teacher, 0)
	rows, err := h.DB.Query("SELECT id, full_name, phone_number, email, employee_number, subject, employee_role, user_name, password_hashed, is_first_login, is_present, role, created_at FROM teachers")
	if err != nil {
		return teachers
	}
	defer rows.Close()
	for rows.Next() {
		var teacher models.Teacher
		if rows.Scan(&teacher.ID, &teacher.FullName, &teacher.PhoneNumber, &teacher.Email, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.UserName, &teacher.PasswordHashed, &teacher.IsFirstLogin, &teacher.IsPresent, &teacher.Role, &teacher.CreatedAt) == nil {
			teachers = append(teachers, teacher)
		}
	}
	return teachers
}
func (h *PageHandler) Emails(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/emails.html"}, "dashboard-layout", map[string]interface{}{"Title": "Send Emails", "Role": "admin", "UserName": "Admin"})
}
func (h *PageHandler) Attendance(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/teachers.html"}, "dashboard-layout", map[string]interface{}{"Title": "Attendance", "Role": "admin", "UserName": "Admin", "Teachers": h.teacherList()})
}
func (h *PageHandler) Results(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/results.html"}, "dashboard-layout", map[string]interface{}{"Title": "Results", "Role": "admin", "UserName": "Admin"})
}

func (h *PageHandler) AdminSettings(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/settings.html"}, "dashboard-layout", map[string]interface{}{"Title": "Settings", "Role": "admin", "UserName": "Admin"})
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
	rows, err := h.DB.Query("SELECT id, full_name, email, phone_number FROM parents ORDER BY full_name ASC")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var p ParentRow
			if err := rows.Scan(&p.ID, &p.FullName, &p.Email, &p.PhoneNumber); err == nil {
				var count int
				if err2 := h.DB.QueryRow("SELECT COUNT(*) FROM parent_children WHERE parent_id = ?", p.ID).Scan(&count); err2 == nil {
					p.ChildrenCount = count
				}
				parents = append(parents, p)
			}
		}
	}
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/parents.html"}, "dashboard-layout", map[string]interface{}{"Title": "Parents", "Role": "admin", "UserName": "Admin", "Parents": parents})
}

func (h *PageHandler) AdminStaffDashboard(w http.ResponseWriter, r *http.Request) {
	var totalStudents, totalParents, readyResults, pendingReview int
	_ = h.DB.QueryRow("SELECT COUNT(*) FROM students WHERE role = 'student'").Scan(&totalStudents)
	_ = h.DB.QueryRow("SELECT COUNT(*) FROM parents").Scan(&totalParents)
	_ = h.DB.QueryRow("SELECT COUNT(*) FROM results WHERE status = 'published'").Scan(&readyResults)
	_ = h.DB.QueryRow("SELECT COUNT(*) FROM results WHERE status IN ('draft', 'compiled')").Scan(&pendingReview)
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin-staff/dashboard.html"}, "dashboard-layout", map[string]interface{}{"Title": "Admin Staff Dashboard", "Role": "staff", "UserName": "Admin Staff", "TotalStudents": totalStudents, "TotalParents": totalParents, "ReadyResults": readyResults, "PendingReview": pendingReview})
}

func (h *PageHandler) AdminStaffAddStudent(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin-staff/add-student.html"}, "dashboard-layout", map[string]interface{}{"Title": "Add Student", "Role": "staff", "UserName": "Admin Staff"})
}

func (h *PageHandler) AdminStaffAddParent(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin-staff/add-parent.html"}, "dashboard-layout", map[string]interface{}{"Title": "Add Parent", "Role": "staff", "UserName": "Admin Staff"})
}

func (h *PageHandler) AdminStaffResults(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/results.html"}, "dashboard-layout", map[string]interface{}{"Title": "Results", "Role": "staff", "UserName": "Admin Staff"})
}

func (h *PageHandler) AdminStaffResultEntry(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin-staff/result-entry.html"}, "dashboard-layout", map[string]interface{}{"Title": "Result Entry", "Role": "staff", "UserName": "Admin Staff"})
}

func (h *PageHandler) AdminStaffResultCompilation(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/results.html"}, "dashboard-layout", map[string]interface{}{"Title": "Result Compilation", "Role": "staff", "UserName": "Admin Staff"})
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
		http.Error(w, "Failed to load payments", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var payment PaymentRow
		var datePaid time.Time
		if err := rows.Scan(&payment.ID, &payment.StudentID, &payment.StudentName, &payment.StudentRegNumber, &payment.StudentClass, &payment.PaidBy, &payment.AmountPaid, &datePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.ApprovedBy); err != nil {
			http.Error(w, "Failed to read payments", http.StatusInternalServerError)
			return
		}
		payment.DatePaid = datePaid.Format("Jan 2, 2006")
		payments = append(payments, payment)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Failed to read payments", http.StatusInternalServerError)
		return
	}
	var pendingCount int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM payments WHERE payment_succeed = false").Scan(&pendingCount); err != nil {
		http.Error(w, "Failed to count pending payments", http.StatusInternalServerError)
		return
	}
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/admin/payments.html"}, "dashboard-layout", map[string]interface{}{"Title": "Payments", "Role": "admin", "UserName": "Admin", "Payments": payments, "PendingCount": pendingCount})
}

func (h *PageHandler) StudentDashboard(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/dashboard.html"}, "dashboard-layout", map[string]interface{}{"Title": "Student Dashboard", "Role": "student", "UserName": "Student", "StudentName": "Student", "RegNumber": "STU-2025-001", "Class": "JSS 1", "Term": "Second Term"})
}
func (h *PageHandler) TeacherDashboard(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	teacherID, err := strconv.Atoi(userID)
	if err != nil {
		http.Error(w, "Invalid teacher account", http.StatusUnauthorized)
		return
	}

	var teacher models.Teacher
	var lastPresentAt sql.NullTime
	err = h.DB.QueryRow("SELECT full_name, employee_number, subject, employee_role, is_present, last_present_at, avatar_path FROM teachers WHERE id = ? AND role = 'teacher'", teacherID).Scan(&teacher.FullName, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.IsPresent, &lastPresentAt, &teacher.AvatarPath)
	if err != nil {
		http.Error(w, "Teacher not found", http.StatusNotFound)
		return
	}
	if lastPresentAt.Valid {
		teacher.LastPresentAt = lastPresentAt.Time
	}

	var daysPresent int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM teacher_attendance WHERE teacher_id = ?", teacherID).Scan(&daysPresent); err != nil {
		http.Error(w, "Failed to load attendance", http.StatusInternalServerError)
		return
	}
	rows, err := h.DB.Query("SELECT attendance_date FROM teacher_attendance WHERE teacher_id = ? ORDER BY attendance_date DESC LIMIT 10", teacherID)
	if err != nil {
		http.Error(w, "Failed to load attendance", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	attendanceDates := make([]string, 0, 10)
	for rows.Next() {
		var date time.Time
		if err := rows.Scan(&date); err != nil {
			http.Error(w, "Failed to read attendance", http.StatusInternalServerError)
			return
		}
		attendanceDates = append(attendanceDates, date.Format("Monday, January 2, 2006"))
	}
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/teacher/dashboard.html"}, "dashboard-layout", map[string]interface{}{"Title": "Teacher Dashboard", "Role": "teacher", "Teacher": teacher, "DaysPresent": daysPresent, "AttendanceDates": attendanceDates})
}
func (h *PageHandler) TeacherSettings(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	var teacher models.Teacher
	if err := h.DB.QueryRow("SELECT full_name, employee_number, subject, employee_role, avatar_path FROM teachers WHERE id = ? AND role = 'teacher'", userID).Scan(&teacher.FullName, &teacher.EmployeeNumber, &teacher.Subject, &teacher.EmployeeRole, &teacher.AvatarPath); err != nil {
		http.Error(w, "Teacher not found", http.StatusNotFound)
		return
	}
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/teacher/settings.html"}, "dashboard-layout", map[string]interface{}{"Title": "Teacher Settings", "Role": "teacher", "Teacher": teacher})
}
func (h *PageHandler) Result(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/result.html"}, "dashboard-layout", map[string]interface{}{"Title": "My Results", "Role": "student", "UserName": "Student"})
}
func (h *PageHandler) Payment(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/payment.html"}, "dashboard-layout", map[string]interface{}{"Title": "Make Payment", "Role": "student", "UserName": "Student"})
}
func (h *PageHandler) PaymentHistory(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/payment-history.html"}, "dashboard-layout", map[string]interface{}{"Title": "Payment History", "Role": "student", "UserName": "Student"})
}
func (h *PageHandler) Timetable(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/timetables.html"}, "dashboard-layout", map[string]interface{}{"Title": "Timetable", "Role": "student", "UserName": "Student"})
}
func (h *PageHandler) Settings(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/settings.html"}, "dashboard-layout", map[string]interface{}{"Title": "Settings", "Role": "student", "UserName": "Student"})
}
func (h *PageHandler) ParentDashboard(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/parent/dashboard.html"}, "dashboard-layout", map[string]interface{}{"Title": "Parent Dashboard", "Role": "parent", "UserName": "Parent", "ParentName": "Parent", "ChildName": "Student", "ChildClass": "JSS 2"})
}
func (h *PageHandler) ParentChildren(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/parent/dashboard.html"}, "dashboard-layout", map[string]interface{}{"Title": "My Children", "Role": "parent", "UserName": "Parent", "ParentName": "Parent", "ChildName": "Student", "ChildClass": "JSS 2"})
}
func (h *PageHandler) ParentResult(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/student/result.html"}, "dashboard-layout", map[string]interface{}{"Title": "Child Results", "Role": "parent", "UserName": "Parent"})
}
func (h *PageHandler) News(w http.ResponseWriter, r *http.Request) {
	h.render(w, []string{"frontend/templates/dashboard-layout.html", "frontend/templates/parent/news.html"}, "dashboard-layout", map[string]interface{}{"Title": "School News", "Role": "parent", "UserName": "Parent"})
}
