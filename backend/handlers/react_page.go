package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"school-backend/middleware"
	"school-backend/models"
)

func readReactShell() ([]byte, error) {
	for _, candidate := range []string{
		"../frontend/static/react/index.html",
		"../../frontend/static/react/index.html",
		"frontend/static/react/index.html",
	} {
		if content, err := os.ReadFile(candidate); err == nil {
			return content, nil
		}
	}
	return nil, os.ErrNotExist
}

// renderReactPublic is the default public page renderer. The existing handler has
// already loaded the page's data; no new database query or authentication path is added.
func renderReactPublic(w http.ResponseWriter, r *http.Request, data map[string]interface{}) bool {
	switch r.URL.Path {
	case "/", "/login", "/register", "/gallery", "/feedback":
	default:
		return false
	}
	shell, err := readReactShell()
	marker := []byte("__RCCU_PAGE_DATA__")
	if err != nil || bytes.Count(shell, marker) != 1 {
		return false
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
		return false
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
	expected, ok := roles[r.URL.Path]
	if !ok {
		return false
	}
	role, authenticated := middleware.RoleFromContext(r)
	if !authenticated {
		if rRole, ok := data["Role"].(string); ok && rRole == expected {
			role = rRole
			authenticated = true
		}
	}
	if !authenticated || role != expected {
		return false
	}
	shell, err := readReactShell()
	marker := []byte("__RCCU_PAGE_DATA__")
	if err != nil || bytes.Count(shell, marker) != 1 {
		return false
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
		return false
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(bytes.Replace(shell, marker, encoded, 1))
	return true
}
