package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
)

func reactShellSearchPaths() []string {
	var paths []string
	if envPath := os.Getenv("REACT_SHELL_PATH"); envPath != "" {
		paths = append(paths, "REACT_SHELL_PATH="+envPath)
	}
	if staticDir := os.Getenv("STATIC_DIR"); staticDir != "" {
		paths = append(paths, filepath.Join(staticDir, "react", "index.html"))
	}
	candidates := []string{
		"../frontend/static/react/index.html",
		"../../frontend/static/react/index.html",
		"frontend/static/react/index.html",
		"./static/react/index.html",
		"../static/react/index.html",
		"static/react/index.html",
	}
	paths = append(paths, candidates...)
	if wd, err := os.Getwd(); err == nil {
		paths = append(paths, filepath.Join(wd, "frontend", "static", "react", "index.html"))
	}
	return paths
}

func readReactShell() ([]byte, error) {
	// 1. Direct environment variable overrides
	if envPath := os.Getenv("REACT_SHELL_PATH"); envPath != "" {
		if content, err := os.ReadFile(envPath); err == nil {
			return content, nil
		}
	}
	if staticDir := os.Getenv("STATIC_DIR"); staticDir != "" {
		p := filepath.Join(staticDir, "react", "index.html")
		if content, err := os.ReadFile(p); err == nil {
			return content, nil
		}
	}

	// 2. Common relative paths from current working directory
	candidates := []string{
		"../frontend/static/react/index.html",
		"../../frontend/static/react/index.html",
		"frontend/static/react/index.html",
		"./static/react/index.html",
		"../static/react/index.html",
		"static/react/index.html",
	}
	for _, candidate := range candidates {
		if content, err := os.ReadFile(candidate); err == nil {
			return content, nil
		}
	}

	// 3. Search up parent directories from current working directory
	if wd, err := os.Getwd(); err == nil {
		dir := wd
		for i := 0; i < 6; i++ {
			p1 := filepath.Join(dir, "frontend", "static", "react", "index.html")
			if content, err := os.ReadFile(p1); err == nil {
				return content, nil
			}
			p2 := filepath.Join(dir, "static", "react", "index.html")
			if content, err := os.ReadFile(p2); err == nil {
				return content, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}

	// 4. Search relative to executable directory
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for i := 0; i < 6; i++ {
			p1 := filepath.Join(dir, "frontend", "static", "react", "index.html")
			if content, err := os.ReadFile(p1); err == nil {
				return content, nil
			}
			p2 := filepath.Join(dir, "static", "react", "index.html")
			if content, err := os.ReadFile(p2); err == nil {
				return content, nil
			}
			p3 := filepath.Join(dir, "..", "frontend", "static", "react", "index.html")
			if content, err := os.ReadFile(p3); err == nil {
				return content, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}

	return nil, os.ErrNotExist
}

func isPublicReactRoute(path string) bool {
	clean := strings.TrimSuffix(path, "/")
	if clean == "" {
		clean = "/"
	}
	switch clean {
	case "/", "/login", "/register", "/apply", "/gallery", "/feedback", "/admissions", "/contact",
		"/about", "/quality-education", "/experienced-teachers", "/safe-environment", "/holistic-development",
		"/academics", "/academics/early-years", "/academics/primary", "/academics/junior-secondary", "/academics/senior-secondary":
		return true
	default:
		return false
	}
}

// renderReactPublic is the default public page renderer. The existing handler has
// already loaded the page's data; no new database query or authentication path is added.
func renderReactPublic(w http.ResponseWriter, r *http.Request, data map[string]interface{}) bool {
	if !isPublicReactRoute(r.URL.Path) {
		return false
	}
	shell, err := readReactShell()
	if err != nil {
		log.Printf("ERROR: React production shell missing for public route %s (searched paths: %v): %v", r.URL.Path, reactShellSearchPaths(), err)
		writePageError(w, http.StatusInternalServerError, "React frontend build unavailable: frontend/static/react/index.html not found. Please ensure frontend assets are built with 'npm run build'.", err)
		return true
	}
	marker := []byte("__RCCU_PAGE_DATA__")
	if bytes.Count(shell, marker) != 1 {
		log.Printf("ERROR: React shell marker mismatch in index.html for public route %s (count=%d)", r.URL.Path, bytes.Count(shell, marker))
		writePageError(w, http.StatusInternalServerError, "React shell configuration error: __RCCU_PAGE_DATA__ marker missing or invalid in index.html", fmt.Errorf("invalid marker count: %d", bytes.Count(shell, marker)))
		return true
	}
	// An explicit allowlist prevents future handler additions (or portal data)
	// from silently becoming public bootstrap fields.
	public := map[string]interface{}{"Path": r.URL.Path}
	for _, key := range []string{"Title", "Classes", "ActiveSession", "RegistrationOpen", "RegistrationUnavailable", "ClosedMessage", "TotalStudents", "TotalTeachers", "TotalParents", "StatisticsAvailable", "Categories", "FormStarted", "NoticeMessage", "NoticeKind", "Submitted", "FormVisible"} {
		if value, ok := data[key]; ok {
			public[key] = value
		}
	}
	encoded, err := json.Marshal(public) // HTML escaping must remain enabled.
	if err != nil {
		log.Printf("ERROR: Failed to marshal React public bootstrap data for %s: %v", r.URL.Path, err)
		writePageError(w, http.StatusInternalServerError, "Failed to encode React public data", err)
		return true
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(bytes.Replace(shell, marker, encoded, 1))
	return true
}

// Portal opt-in is deliberately enumerated. Unknown and unfinished pages keep
// their original renderer, while every known route still passes its mux guard.
func renderReactPortal(w http.ResponseWriter, r *http.Request, data map[string]interface{}) bool {
	roles := map[string]string{
		"/admin/emails": "admin", "/admin/feedback": "admin",
		"/admin/promotion": "admin", "/admin-staff/promotion": "staff", "/admin/graduated-students": "admin", "/admin-staff/graduated-students": "staff", "/admin/payments": "admin", "/student/payment": "student", "/student/payment-history": "student",
		"/admin/registration": "admin", "/admin-staff/add-parent": "staff", "/admin/students": "admin", "/admin/teachers": "admin", "/admin/attendance": "admin", "/admin/parents": "admin",
		"/admin/results": "admin", "/admin-staff/result-entry": "staff", "/admin/attendance-history": "admin", "/admin-staff/attendance-history": "staff",
		"/admin/classes": "admin", "/admin-staff/classes": "staff", "/admin/pending-students": "admin", "/admin-staff/pending-students": "staff", "/admin/fees": "admin", "/admin/academic-sessions": "admin",
		"/admin/dashboard": "admin", "/admin-staff/dashboard": "staff", "/teacher/dashboard": "teacher", "/student/dashboard": "student", "/parent/dashboard": "parent", "/parent/children": "parent", "/student/result": "student", "/parent/result": "parent",
		"/admin/settings": "admin", "/admin-staff/settings": "staff",
		"/teacher/settings": "teacher", "/student/settings": "student",
		"/teacher/score-entry": "teacher", "/student/timetable": "student", "/parent/news": "parent",
	}
	cleanPath := strings.TrimSuffix(r.URL.Path, "/")
	if cleanPath == "" {
		cleanPath = "/"
	}
	expected, ok := roles[cleanPath]
	if !ok {
		expected, ok = roles[r.URL.Path]
	}
	if !ok {
		switch cleanPath {
		case "/admin/noticeboard", "/admin/onboard":
			expected, ok = "admin", true
		case "/admin-staff/noticeboard":
			expected, ok = "staff", true
		case "/teacher/noticeboard", "/teacher/my-class", "/teacher/attendance", "/teacher/ca", "/teacher/ca-review", "/teacher/result-prep", "/teacher/publish-results":
			expected, ok = "teacher", true
		case "/student/noticeboard", "/student/attendance":
			expected, ok = "student", true
		case "/parent/noticeboard":
			expected, ok = "parent", true
		}
	}
	if !ok {
		return false
	}
	role, authenticated := middleware.RoleFromContext(r)
	if !authenticated {
		if rRole, ok := data["Role"].(string); ok && rRole != "" {
			role = rRole
			authenticated = true
		}
	}
	normRole := helpers.NormalizeRole(role)
	normExpected := helpers.NormalizeRole(expected)
	if normRole == "" {
		normRole = strings.ToLower(strings.TrimSpace(role))
	}
	if normExpected == "" {
		normExpected = strings.ToLower(strings.TrimSpace(expected))
	}
	if !authenticated || normRole != normExpected {
		return false
	}
	shell, err := readReactShell()
	if err != nil {
		log.Printf("ERROR: React shell not found for portal %s: %v", r.URL.Path, err)
		writePageError(w, http.StatusInternalServerError, "React frontend build unavailable: frontend/static/react/index.html not found. Please ensure frontend assets are built with 'npm run build'.", err)
		return true
	}
	marker := []byte("__RCCU_PAGE_DATA__")
	if bytes.Count(shell, marker) != 1 {
		log.Printf("ERROR: React shell marker mismatch in index.html for portal %s (count=%d)", r.URL.Path, bytes.Count(shell, marker))
		writePageError(w, http.StatusInternalServerError, "React shell configuration error: __RCCU_PAGE_DATA__ marker missing or invalid in index.html", fmt.Errorf("invalid marker count: %d", bytes.Count(shell, marker)))
		return true
	}
	safe := map[string]interface{}{"Path": r.URL.Path, "Role": role}
	if role == "admin" || role == "staff" {
		_, supported := currentAdminAccount(r)
		safe["OfficeSettingsAvailable"] = supported
	}
	for _, key := range []string{"Title", "ProfileName", "ProfileRoleLabel", "ProfileAvatar", "NeedsSetup", "NeedsPassword", "NeedsPhoto", "PassportExists", "SetupScenario", "NewFeedbackCount", "UserName", "Class", "Children", "StudentName", "RegNumber", "CurrentSession", "CurrentTerm", "Session", "Term", "TotalStudents", "TotalTeachers", "TotalParents", "TeachersPresent", "NewRegistrations", "PendingPayments", "TotalAmountPaid", "RecentStudents", "Teachers", "PendingApplications", "TeachersNotMarked", "CollectionThisMonth", "AwaitingApprovalAmt", "ReceiptsAvailable", "FeeCollectionMonths", "FeeCollectionPeak", "FeeCollectionPeakMonth", "CollectedLast12", "ClassPopulation", "ReadyResults", "PendingReview", "DaysPresent", "SubjectsTeaching", "AttendanceDates", "RecentResults", "PublishedCount", "AverageScore", "PaymentStatus", "FeeTotalDue", "FeeTotalPaid", "FeeOutstanding", "FeeStatus", "FeesAvailable", "FeeOutstandingCard", "SubjectScores", "SubjectCount", "ScoreTermLabel", "CAAverage", "ExamAverage", "HasTermAverage", "TermAverage", "ChildName", "ChildClass", "SelectedChildID", "View"} {
		if value, ok := data[key]; ok {
			safe[key] = value
		}
	}
	// Export only fields needed by the account UI, not entire database models.
	if student, ok := data["Student"].(models.Student); ok {
		safe["Student"] = map[string]interface{}{"id": student.ID, "full_name": student.FullName, "phone_number": student.PhoneNumber, "email": student.Email, "reg_number": student.RegNumber, "class": student.Class}
	}
	if teacher, ok := data["Teacher"].(models.Teacher); ok {
		safe["Teacher"] = map[string]interface{}{"full_name": teacher.FullName, "employee_number": teacher.EmployeeNumber, "subject": teacher.Subject, "employee_role": teacher.EmployeeRole, "is_present": teacher.IsPresent}
	}
	encoded, err := json.Marshal(safe)
	if err != nil {
		log.Printf("ERROR: Failed to marshal React portal bootstrap data for %s: %v", r.URL.Path, err)
		writePageError(w, http.StatusInternalServerError, "Failed to encode React portal data", err)
		return true
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(bytes.Replace(shell, marker, encoded, 1))
	return true
}
