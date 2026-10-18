// Command tmp_rccu_render renders the site's pages to static HTML so a browser
// can lay them out without a server, a session or a database.
//
// WHY THIS EXISTS. Three things have to be true before a page can be looked at
// in a browser: it must render (so the handler's data shape has to be supplied),
// it must not immediately redirect to /login (the dashboard shell's own guard
// reads localStorage), and it must not depend on an API that is not running.
// This supplies all three: fixture data, a pre-seeded token/role pair, and a
// fetch stub that answers every request with an empty JSON body. The result is a
// page whose LAYOUT can be measured and screenshotted, with no database and no
// network.
//
// IT IS DELIBERATELY A SEPARATE PACKAGE from the server: nothing here can touch
// backend/.env, and the fixture values are plainly synthetic. It is temporary
// tooling and is deleted when the audit is done.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
)

const tplRoot = "../frontend/templates"
const outRoot = "/tmp/rccu_render"

type page struct {
	name  string
	role  string
	data  map[string]interface{}
	files []string
	// stub answers a specific endpoint with a fixture body, for the pages whose
	// tables are built by JavaScript rather than by the template.
	stub map[string]string
}

func classes() interface{} {
	return []string{"Primary 1", "Primary 2", "Primary 3", "Primary 4", "Primary 5", "Primary 6",
		"JSS 1", "JSS 2", "JSS 3", "SS 1", "SS 2", "SS 3"}
}

func dash(name string) []string {
	return []string{filepath.Join(tplRoot, "dashboard-layout.html"), filepath.Join(tplRoot, name)}
}

func rows(list ...map[string]interface{}) interface{} { return list }

// resultFixture is the body /result/my-results answers with when the result
// page is measured with its table filled in. It is a FIXTURE: synthetic names
// and synthetic marks, chosen to span the range a bar has to be able to draw
// (a near-perfect mark and a weak one), to include a subject name long enough
// to have to truncate at 375px, and to cover two terms so the chart's
// one-group-per-term behaviour is on screen. It is not, and must not be read
// as, anything the school has recorded.
func resultFixture() string {
	subject := func(name string, ca, exam int, grade, term string, remark string) map[string]interface{} {
		return map[string]interface{}{
			"subject": name, "ca_score": ca, "exam_score": exam,
			"total_score": ca + exam, "grade": grade,
			"session": "2026/2027", "term": term, "position": 4,
			"class": "JSS 1", "admin_remark": remark,
		}
	}
	list := []map[string]interface{}{
		subject("Mathematics", 32, 58, "A", "First Term", "A steady term's work. Keep the practice up over the holiday."),
		subject("English Language", 28, 46, "B", "First Term", ""),
		subject("Basic Science", 26, 42, "C", "First Term", ""),
		subject("Christian Religious Studies", 30, 50, "B", "First Term", ""),
		subject("Social Studies", 34, 57, "A", "First Term", ""),
		subject("Computer Studies", 24, 41, "C", "First Term", ""),
		subject("Civic Education", 29, 49, "B", "First Term", ""),
		subject("Business Studies", 18, 24, "E", "First Term", ""),
		subject("Agricultural Science", 22, 33, "D", "First Term", ""),
		subject("Mathematics", 35, 62, "A", "Second Term", ""),
		subject("English Language", 31, 52, "B", "Second Term", ""),
		subject("Basic Science", 33, 55, "A", "Second Term", ""),
	}
	b, err := json.Marshal(list)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func main() {
	avatar := "/static/assets/img/default-avatar.svg"

	pages := []page{
		// ---------------------------------------------------------------- public
		{name: "public_home", role: "", files: []string{filepath.Join(tplRoot, "layout.html"), filepath.Join(tplRoot, "public/home.html"), filepath.Join(tplRoot, "public/partials/register-fields.html")}, data: map[string]interface{}{
			"Title": "Home", "RegistrationOpen": true, "ClosedMessage": "", "Classes": classes(),
			"ActiveSession": "2026/2027", "SubmitLabel": "Submit application",
			"TotalStudents": 128, "TotalTeachers": 14, "TotalParents": 96,
		}},
		{name: "public_home_closed", role: "", files: []string{filepath.Join(tplRoot, "layout.html"), filepath.Join(tplRoot, "public/home.html"), filepath.Join(tplRoot, "public/partials/register-fields.html")}, data: map[string]interface{}{
			"Title": "Home", "RegistrationOpen": false, "Classes": classes(),
			"ActiveSession": "2026/2027", "SubmitLabel": "Submit application",
			"ClosedMessage": "Registration for the 2026/2027 academic session is now closed. Please contact the school office for admission enquiries.",
			"TotalStudents": 128, "TotalTeachers": 14, "TotalParents": 96,
		}},
		{name: "public_login", role: "", files: []string{filepath.Join(tplRoot, "public/login.html")}, data: map[string]interface{}{"Title": "Login"}},
		{name: "public_register_open", role: "", files: []string{filepath.Join(tplRoot, "public/register.html"), filepath.Join(tplRoot, "public/partials/register-fields.html")}, data: map[string]interface{}{
			"Title": "Register", "RegistrationOpen": true, "Classes": classes(),
			"ActiveSession": "2026/2027", "SubmitLabel": "Submit application",
		}},
		{name: "public_register_closed", role: "", files: []string{filepath.Join(tplRoot, "public/register.html"), filepath.Join(tplRoot, "public/partials/register-fields.html")}, data: map[string]interface{}{
			"Title": "Register", "RegistrationOpen": false, "Classes": classes(),
			"ClosedMessage": "Registration for the 2026/2027 academic session is now closed. Please contact the school office for admission enquiries.",
		}},
		{name: "public_gallery", role: "", files: []string{filepath.Join(tplRoot, "layout.html"), filepath.Join(tplRoot, "public/gallery.html")}, data: map[string]interface{}{"Title": "Gallery"}},
		{name: "public_feedback", role: "", files: []string{filepath.Join(tplRoot, "layout.html"), filepath.Join(tplRoot, "public/feedback.html")}, data: map[string]interface{}{
			"Title": "Feedback", "Submitted": false, "FormVisible": true, "FormStarted": "0",
			"NoticeKind": "", "NoticeMessage": "",
			"Categories": []map[string]interface{}{{"Value": "academic", "Label": "Academic"}, {"Value": "facilities", "Label": "Facilities"}, {"Value": "staff", "Label": "Staff"}, {"Value": "other", "Label": "Other"}},
		}},

		// ----------------------------------------------------------------- admin
		{name: "admin_dashboard", role: "admin", files: dash("admin/dashboard.html"), data: map[string]interface{}{
			"Title": "Admin Dashboard", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator",
			"ProfileRoleLabel": "Administrator", "ProfileAvatar": avatar,
			"TotalStudents": 128, "TotalTeachers": 14, "TotalParents": 96,
			"TeachersPresent": 11, "NewRegistrations": 4, "PendingPayments": 3, "TotalAmountPaid": "₦1,284,500",
			"CurrentSession": "2026/2027", "CurrentTerm": "First Term",
			"PendingApplications": 12, "TeachersNotMarked": 4,
			"CollectionThisMonth": "₦184,000", "AwaitingApprovalAmt": "₦96,500", "ReceiptsAvailable": true,
			"FeeCollectionPeak": "₦412,000", "FeeCollectionPeakMonth": "October 2026", "CollectedLast12": "₦2,844,000",
			"FeeCollectionMonths": rows(
				map[string]interface{}{"FullLabel": "November 2025", "ShortLabel": "Nov", "Amount": "₦118,000", "Percent": 28.6},
				map[string]interface{}{"FullLabel": "December 2025", "ShortLabel": "Dec", "Amount": "₦204,000", "Percent": 49.5},
				map[string]interface{}{"FullLabel": "January 2026", "ShortLabel": "Jan", "Amount": "₦336,000", "Percent": 81.6},
				map[string]interface{}{"FullLabel": "February 2026", "ShortLabel": "Feb", "Amount": "₦162,000", "Percent": 39.3},
				map[string]interface{}{"FullLabel": "March 2026", "ShortLabel": "Mar", "Amount": "₦148,000", "Percent": 35.9},
				map[string]interface{}{"FullLabel": "April 2026", "ShortLabel": "Apr", "Amount": "₦124,000", "Percent": 30.1},
				map[string]interface{}{"FullLabel": "May 2026", "ShortLabel": "May", "Amount": "₦96,000", "Percent": 23.3},
				map[string]interface{}{"FullLabel": "June 2026", "ShortLabel": "Jun", "Amount": "₦88,000", "Percent": 21.4},
				map[string]interface{}{"FullLabel": "July 2026", "ShortLabel": "Jul", "Amount": "₦142,000", "Percent": 34.5},
				map[string]interface{}{"FullLabel": "August 2026", "ShortLabel": "Aug", "Amount": "₦286,000", "Percent": 69.4},
				map[string]interface{}{"FullLabel": "September 2026", "ShortLabel": "Sep", "Amount": "₦316,000", "Percent": 76.7},
				map[string]interface{}{"FullLabel": "October 2026", "ShortLabel": "Oct", "Amount": "₦412,000", "Percent": 100},
			),
			"ClassPopulation": rows(
				map[string]interface{}{"ClassName": "JSS 1", "Count": 26, "Percent": 100},
				map[string]interface{}{"ClassName": "JSS 2", "Count": 24, "Percent": 92.3},
				map[string]interface{}{"ClassName": "JSS 3", "Count": 19, "Percent": 73.1},
				map[string]interface{}{"ClassName": "SS 1", "Count": 18, "Percent": 69.2},
				map[string]interface{}{"ClassName": "Primary 6", "Count": 21, "Percent": 80.8},
			),
			"RecentStudents": rows(
				map[string]interface{}{"ID": 1, "FullName": "Ada Okoro", "RegNumber": "RCCU/2026/00001", "Class": "JSS 1", "CreatedAt": "2026-10-14"},
				map[string]interface{}{"ID": 2, "FullName": "Chidi Eze", "RegNumber": "RCCU/2026/00002", "Class": "JSS 2", "CreatedAt": "2026-10-12"},
				map[string]interface{}{"ID": 3, "FullName": "Bola Ade", "RegNumber": "RCCU/2026/00003", "Class": "Primary 6", "CreatedAt": "2026-10-09"},
			),
			"Teachers": rows(
				map[string]interface{}{"ID": 4, "FullName": "Grace Unogwu", "Subject": "Mathematics", "AvatarPath": avatar, "IsPresent": true},
				map[string]interface{}{"ID": 5, "FullName": "Peter Idoko", "Subject": "English Language", "AvatarPath": avatar, "IsPresent": false},
				map[string]interface{}{"ID": 6, "FullName": "Mary Alachi", "Subject": "Basic Science", "AvatarPath": avatar, "IsPresent": true},
			),
		}},
		// The dashboard as a first-login account sees it: the setup dialog is up
		// over the page, which is the only state in which its focus handling can
		// be exercised.
		{name: "admin_dashboard_setup", role: "admin", files: dash("admin/dashboard.html"), data: map[string]interface{}{
			"Title": "Admin Dashboard", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator",
			"ProfileRoleLabel": "Administrator", "ProfileAvatar": avatar,
			"NeedsSetup": true, "NeedsPassword": true, "NeedsPhoto": true,
			"TotalStudents": 128, "TotalTeachers": 14, "TotalParents": 96,
			"TeachersPresent": 11, "NewRegistrations": 4, "PendingPayments": 3, "TotalAmountPaid": "₦1,284,500",
			"CurrentSession": "2026/2027", "CurrentTerm": "First Term",
		}},
		{name: "admin_students", role: "admin", files: dash("admin/students.html"), data: map[string]interface{}{
			"Title": "Students", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
			"FirstLoginPending": 2, "MaleCount": 61, "FemaleCount": 67,
			"Students": rows(
				map[string]interface{}{"ID": 1, "FullName": "Ada Okoro", "RegNumber": "RCCU/2026/00001", "Class": "JSS 1", "Gender": "female", "Email": "ada@example.com", "PhoneNumber": "08031234567", "IsFirstLogin": true},
				map[string]interface{}{"ID": 2, "FullName": "Chidi Eze", "RegNumber": "RCCU/2026/00002", "Class": "JSS 2", "Gender": "male", "Email": "chidi@example.com", "PhoneNumber": "08031234568", "IsFirstLogin": false},
				map[string]interface{}{"ID": 3, "FullName": "Bola Ade", "RegNumber": "RCCU/2026/00003", "Class": "Primary 6", "Gender": "female", "Email": "bola@example.com", "PhoneNumber": "08031234569", "IsFirstLogin": false},
			),
		}},
		{name: "admin_students_empty", role: "admin", files: dash("admin/students.html"), data: map[string]interface{}{
			"Title": "Students", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
			"FirstLoginPending": 0, "MaleCount": 0, "FemaleCount": 0, "Students": []interface{}{},
		}},
		{name: "admin_teachers", role: "admin", files: dash("admin/teachers.html"), data: map[string]interface{}{
			"Title": "Teachers", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
			"Teachers": rows(
				map[string]interface{}{"ID": 4, "FullName": "Grace Unogwu", "Email": "grace@example.com", "EmployeeNumber": "EMP-004", "Subject": "Mathematics", "EmployeeRole": "Class teacher", "IsPresent": true, "AvatarPath": avatar},
				map[string]interface{}{"ID": 5, "FullName": "Peter Idoko", "Email": "peter@example.com", "EmployeeNumber": "EMP-005", "Subject": "English Language", "EmployeeRole": "Subject teacher", "IsPresent": false, "AvatarPath": avatar},
			),
		}},
		{name: "admin_payments", role: "admin", files: dash("admin/payments.html"), data: map[string]interface{}{
			"Title": "Payments", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
			"PendingCount": 1, "AwaitingApproval": 1,
			"Payments": rows(
				map[string]interface{}{"ID": 2, "StudentName": "Ada Okoro", "StudentRegNumber": "RCCU/2026/00001", "StudentClass": "JSS 1", "AmountPaid": 25000, "PaymentMethod": "Paystack", "DatePaid": "2026-10-02", "Verified": true, "PaymentStatus": "success", "ApprovalStatus": "pending"},
				map[string]interface{}{"ID": 3, "StudentName": "Chidi Eze", "StudentRegNumber": "RCCU/2026/00002", "StudentClass": "JSS 2", "AmountPaid": 18000, "PaymentMethod": "Paystack", "DatePaid": "2026-10-03", "Verified": true, "PaymentStatus": "success", "ApprovalStatus": "approved"},
				map[string]interface{}{"ID": 4, "StudentName": "Bola Ade", "StudentRegNumber": "RCCU/2026/00003", "StudentClass": "Primary 6", "AmountPaid": 9000, "PaymentMethod": "Transfer", "DatePaid": "2026-10-04", "Verified": false, "PaymentStatus": "pending", "ApprovalStatus": "rejected"},
			),
		}},
		{name: "admin_parents", role: "admin", files: dash("admin/parents.html"), data: map[string]interface{}{
			"Title": "Parents", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
			"Parents": rows(
				map[string]interface{}{"ID": 3, "FullName": "Mrs Ene Okoro", "Email": "ene@example.com", "PhoneNumber": "08031234567", "ChildrenCount": 2},
				map[string]interface{}{"ID": 4, "FullName": "Mr Simon Eze", "Email": "simon@example.com", "PhoneNumber": "08031234568", "ChildrenCount": 1},
			),
		}},
		{name: "admin_classes", role: "admin", files: dash("admin/classes.html"), data: map[string]interface{}{
			"Title": "Classes", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
		}},
		{name: "admin_academic_sessions", role: "admin", files: dash("admin/academic-sessions.html"), data: map[string]interface{}{
			"Title": "Academic Sessions", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
		}},
		{name: "admin_pending_students", role: "admin", files: dash("admin/pending-students.html"), data: map[string]interface{}{
			"Title": "Pending Registrations", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
		}},
		{name: "admin_promotion", role: "admin", files: dash("admin/promotion.html"), data: map[string]interface{}{
			"Title": "Promotion", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
		}},
		{name: "admin_graduated", role: "admin", files: dash("admin/graduated-students.html"), data: map[string]interface{}{
			"Title": "Archived Students", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
		}},
		{name: "admin_fees", role: "admin", files: dash("admin/fees.html"), data: map[string]interface{}{
			"Title": "Fee Structures", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
		}},
		{name: "admin_emails", role: "admin", files: dash("admin/emails.html"), data: map[string]interface{}{
			"Title": "Send Email", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
		}},
		{name: "admin_registration", role: "admin", files: dash("admin/registration.html"), data: map[string]interface{}{
			"Title": "New Registration", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
		}},
		{name: "admin_attendance_history", role: "admin", files: dash("admin/attendance-history.html"), data: map[string]interface{}{
			"Title": "Teacher Attendance", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
			"Teachers": rows(
				map[string]interface{}{"ID": 4, "FullName": "Grace Unogwu", "EmployeeNumber": "EMP-004"},
				map[string]interface{}{"ID": 5, "FullName": "Peter Idoko", "EmployeeNumber": "EMP-005"},
			),
		}},
		{name: "admin_settings", role: "admin", files: dash("admin/settings.html"), data: map[string]interface{}{
			"Title": "Settings", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator",
			"ProfileRoleLabel": "Administrator", "ProfileAvatar": avatar,
		}},
		{name: "admin_feedback", role: "admin", files: dash("admin/feedback.html"), data: map[string]interface{}{
			"Title": "Visitor Feedback", "Role": "admin", "UserName": "Administrator", "ProfileName": "RCCU Administrator", "ProfileAvatar": avatar,
			"NewFeedbackCount": 2,
			"View": map[string]interface{}{
				"Statuses":   []map[string]interface{}{{"Value": "", "Label": "All statuses"}, {"Value": "new", "Label": "New"}, {"Value": "reviewed", "Label": "Reviewed"}, {"Value": "resolved", "Label": "Resolved"}},
				"Categories": []map[string]interface{}{{"Value": "", "Label": "All categories"}, {"Value": "academic", "Label": "Academic"}},
				"Total":      2, "Filtered": 2, "Shown": 2, "Page": 1, "TotalPages": 1, "PrevPage": 0, "NextPage": 1,
				"PageQuery": "", "Summary": map[string]interface{}{"Total": 2, "New": 1, "Reviewed": 1, "Resolved": 0},
				"Filter": map[string]interface{}{"Search": "", "Status": "", "Category": "", "RatingValue": 0, "HasRating": false},
				"Rows": rows(
					map[string]interface{}{"ID": 1, "Name": "Mrs Ene Okoro", "IsAnonymous": false, "CategoryLabel": "Academic", "Rating": 5, "HasRating": true, "Message": "The teachers are patient with the pupils.", "Status": "new", "StatusLabel": "New", "StatusClass": "badge-pending", "SubmittedAt": "2026-10-14 09:12"},
					map[string]interface{}{"ID": 2, "Name": "Anonymous", "IsAnonymous": true, "CategoryLabel": "Facilities", "Rating": 0, "HasRating": false, "Message": "Please repair the science laboratory benches.", "Status": "reviewed", "StatusLabel": "Reviewed", "StatusClass": "badge-paid", "SubmittedAt": "2026-10-15 14:40"},
				),
			},
		}},

		// ------------------------------------------------------------ admin staff
		{name: "staff_dashboard", role: "staff", files: dash("admin-staff/dashboard.html"), data: map[string]interface{}{
			"Title": "Staff Dashboard", "Role": "staff", "UserName": "AdminStaff", "ProfileName": "Admin Staff", "ProfileAvatar": avatar,
			"TotalStudents": 128, "TotalParents": 96, "ReadyResults": 5, "PendingReview": 3,
		}},
		{name: "staff_result_entry", role: "staff", files: dash("admin-staff/result-entry.html"), data: map[string]interface{}{
			"Title": "Result Entry", "Role": "staff", "UserName": "AdminStaff", "ProfileName": "Admin Staff", "ProfileAvatar": avatar,
		}},
		{name: "staff_add_parent", role: "staff", files: dash("admin-staff/add-parent.html"), data: map[string]interface{}{
			"Title": "Add Parent", "Role": "staff", "UserName": "AdminStaff", "ProfileName": "Admin Staff", "ProfileAvatar": avatar,
		}},

		// --------------------------------------------------------------- teacher
		{name: "teacher_dashboard", role: "teacher", files: dash("teacher/dashboard.html"), data: map[string]interface{}{
			"Title": "Teacher Dashboard", "Role": "teacher", "UserName": "Grace Unogwu", "ProfileName": "Grace Unogwu", "ProfileAvatar": avatar,
			"Teacher":          map[string]interface{}{"FullName": "Grace Unogwu", "EmployeeNumber": "EMP-004", "Subject": "Mathematics", "AvatarPath": avatar},
			"SubjectsTeaching": rows(), "DaysPresent": 42,
			"AttendanceDates": []string{"2026-10-14", "2026-10-13", "2026-10-12", "2026-10-09"},
		}},
		{name: "teacher_score_entry", role: "teacher", files: dash("teacher/score-entry.html"), data: map[string]interface{}{
			"Title": "Score Entry", "Role": "teacher", "UserName": "Grace Unogwu", "ProfileName": "Grace Unogwu", "ProfileAvatar": avatar,
			"Teacher": map[string]interface{}{"ID": 4, "FullName": "Grace Unogwu", "EmployeeNumber": "EMP-004"},
		}},
		{name: "teacher_settings", role: "teacher", files: dash("teacher/settings.html"), data: map[string]interface{}{
			"Title": "Settings", "Role": "teacher", "UserName": "Grace Unogwu", "ProfileName": "Grace Unogwu", "ProfileRoleLabel": "Teacher", "ProfileAvatar": avatar,
			"Teacher": map[string]interface{}{"ID": 4, "FullName": "Grace Unogwu", "EmployeeNumber": "EMP-004", "Email": "grace@example.com", "PhoneNumber": "08031234567"},
		}},

		// --------------------------------------------------------------- student
		{name: "student_dashboard", role: "student", files: dash("student/dashboard.html"), data: map[string]interface{}{
			"Title": "Student Dashboard", "Role": "student", "UserName": "Ada Okoro", "ProfileName": "Ada Okoro", "ProfileAvatar": avatar,
			"StudentName": "Ada Okoro", "RegNumber": "RCCU/2026/00001", "Class": "JSS 1", "Session": "2026/2027",
			"PaymentStatus": "Part payment", "FeeOutstanding": "₦15,000", "Term": "First Term",
			"PublishedCount": 8, "AverageScore": 76.4, "HasTermAverage": true, "TermAverage": "74.0",
			"ScoreTermLabel": "2026/2027 · First Term", "SubjectCount": 8, "SubjectWord": "subjects",
			"CAAverage": "22.6", "ExamAverage": "52.4", "CAPercent": 75.3, "ExamPercent": 74.9,
			"SubjectScores": rows(
				map[string]interface{}{"Subject": "Mathematics", "CA": 26, "Exam": 56, "Total": 82, "Grade": "A", "Percent": 82},
				map[string]interface{}{"Subject": "English Language", "CA": 22, "Exam": 52, "Total": 74, "Grade": "B", "Percent": 74},
				map[string]interface{}{"Subject": "Christian Religious Studies", "CA": 21, "Exam": 51, "Total": 72, "Grade": "B", "Percent": 72},
				map[string]interface{}{"Subject": "Basic Science", "CA": 20, "Exam": 48, "Total": 68, "Grade": "C", "Percent": 68},
			),
			"FeesAvailable": true, "FeeTotalDueText": "₦22,000", "FeeTotalPaidText": "₦7,000", "FeeOutstandingText": "₦15,000",
			"FeeOutstandingCard": "₦15,000", "FeeChipText": "Outstanding: ₦15,000",
			"FeePaid": false, "FeeUnpaid": true, "FeeNoStructure": false, "FeeUnknown": false,
			"RecentResults": rows(
				map[string]interface{}{"Subject": "Mathematics", "TotalScore": 82, "Grade": "A", "Term": "First Term"},
				map[string]interface{}{"Subject": "English Language", "TotalScore": 74, "Grade": "B", "Term": "First Term"},
				map[string]interface{}{"Subject": "Basic Science", "TotalScore": 68, "Grade": "C", "Term": "First Term"},
			),
		}, stub: map[string]string{"/payment/outstanding": `{"status":"UNPAID","status_text":"Part payment","outstanding":15000}`}},
		// The same page for a term the school has not published yet, which is the
		// only state in which the chart's and the table's empty states are on
		// screen: the fee balance is unreadable here too, so the "could not be
		// read" wording is measured alongside them.
		{name: "student_dashboard_empty", role: "student", files: dash("student/dashboard.html"), data: map[string]interface{}{
			"Title": "Student Dashboard", "Role": "student", "UserName": "Ada Okoro", "ProfileName": "Ada Okoro", "ProfileAvatar": avatar,
			"StudentName": "Ada Okoro", "RegNumber": "RCCU/2026/00001", "Class": "JSS 1", "Session": "2026/2027",
			"PaymentStatus": "Unknown", "Term": "First Term",
			"PublishedCount": 0, "AverageScore": "0.0", "HasTermAverage": false, "TermAverage": "0.0",
			"ScoreTermLabel": "2026/2027 · First Term", "SubjectCount": 0, "SubjectWord": "subjects",
			"CAAverage": "0.0", "ExamAverage": "0.0", "CAPercent": 0, "ExamPercent": 0,
			"SubjectScores": rows(),
			"FeesAvailable": false, "FeeTotalDueText": "₦0.00", "FeeTotalPaidText": "₦0.00", "FeeOutstandingText": "₦0.00",
			"FeeOutstandingCard": "Not available", "FeeChipText": "Unknown",
			"FeePaid": false, "FeeUnpaid": false, "FeeNoStructure": false, "FeeUnknown": true,
		}},
		{name: "student_result", role: "student", files: dash("student/result.html"), data: map[string]interface{}{
			"Title": "My Results", "Role": "student", "UserName": "Ada Okoro", "ProfileName": "Ada Okoro", "ProfileAvatar": avatar,
			"RegNumber": "RCCU/2026/00001", "Class": "JSS 1", "Children": []interface{}{},
		}},
		// The same page with its table filled in, so the score-profile chart has
		// something to draw and the empty state above stays measurable too.
		{name: "student_result_with_data", role: "student", files: dash("student/result.html"), data: map[string]interface{}{
			"Title": "My Results", "Role": "student", "UserName": "Ada Okoro", "ProfileName": "Ada Okoro", "ProfileAvatar": avatar,
			"RegNumber": "RCCU/2026/00001", "Class": "JSS 1", "Children": []interface{}{},
		}, stub: map[string]string{"/result/my-results": resultFixture()}},
		{name: "student_payment", role: "student", files: dash("student/payment.html"), data: map[string]interface{}{
			"Title": "Payment", "Role": "student", "UserName": "Ada Okoro", "ProfileName": "Ada Okoro", "ProfileAvatar": avatar,
			"StudentName": "Ada Okoro", "RegNumber": "RCCU/2026/00001", "Class": "JSS 1", "Session": "2026/2027",
			"PaystackPublicKey": "pk_test_render_harness",
		}},
		{name: "student_payment_history", role: "student", files: dash("student/payment-history.html"), data: map[string]interface{}{
			"Title": "Payment History", "Role": "student", "UserName": "Ada Okoro", "ProfileName": "Ada Okoro", "ProfileAvatar": avatar,
			"StudentName": "Ada Okoro", "RegNumber": "RCCU/2026/00001",
		}},
		{name: "student_settings", role: "student", files: dash("student/settings.html"), data: map[string]interface{}{
			"Title": "Settings", "Role": "student", "UserName": "Ada Okoro", "ProfileName": "Ada Okoro", "ProfileRoleLabel": "Student", "ProfileAvatar": avatar,
			"Student": map[string]interface{}{"ID": 7, "FullName": "Ada Okoro", "Email": "ada@example.com", "RegNumber": "RCCU/2026/00001", "PhoneNumber": "08031234567"},
		}},
		{name: "student_timetable", role: "student", files: dash("student/timetables.html"), data: map[string]interface{}{
			"Title": "Timetable", "Role": "student", "UserName": "Ada Okoro", "ProfileName": "Ada Okoro", "ProfileAvatar": avatar,
			"StudentName": "Ada Okoro", "Class": "JSS 1",
		}},

		// ---------------------------------------------------------------- parent
		{name: "parent_dashboard", role: "parent", files: dash("parent/dashboard.html"), data: map[string]interface{}{
			"Title": "Parent Dashboard", "Role": "parent", "UserName": "Mrs Ene Okoro", "ProfileName": "Mrs Ene Okoro", "ParentName": "Mrs Ene Okoro", "ProfileAvatar": avatar,
			"ChildName": "Ada Okoro", "ChildClass": "JSS 1", "PaymentStatus": "Part payment",
			"CurrentSession": "2026/2027", "CurrentTerm": "First Term", "FeeOutstanding": "₦15,000",
			"Children": rows(
				map[string]interface{}{"ID": 1, "FullName": "Ada Okoro", "RegNumber": "RCCU/2026/00001", "Class": "JSS 1"},
				map[string]interface{}{"ID": 2, "FullName": "Chidi Okoro", "RegNumber": "RCCU/2026/00002", "Class": "Primary 6"},
			),
			"RecentResults": rows(
				map[string]interface{}{"Subject": "Mathematics", "TotalScore": 82, "Grade": "A"},
				map[string]interface{}{"Subject": "English Language", "TotalScore": 74, "Grade": "B"},
			),
		}},
		{name: "parent_result", role: "parent", files: dash("student/result.html"), data: map[string]interface{}{
			"Title": "Child Results", "Role": "parent", "UserName": "Mrs Ene Okoro", "ProfileName": "Mrs Ene Okoro", "ParentName": "Mrs Ene Okoro", "ProfileAvatar": avatar,
			"Children": rows(
				map[string]interface{}{"ID": 1, "FullName": "Ada Okoro", "RegNumber": "RCCU/2026/00001", "Class": "JSS 1", "AvatarPath": avatar},
				map[string]interface{}{"ID": 2, "FullName": "Chidi Okoro", "RegNumber": "RCCU/2026/00002", "Class": "Primary 6", "AvatarPath": avatar},
			),
		}},
		{name: "parent_news", role: "parent", files: dash("parent/news.html"), data: map[string]interface{}{
			"Title": "School News", "Role": "parent", "UserName": "Mrs Ene Okoro", "ProfileName": "Mrs Ene Okoro", "ParentAvatar": avatar, "ProfileAvatar": avatar,
		}},
	}

	if err := os.MkdirAll(outRoot, 0o755); err != nil {
		panic(err)
	}
	for _, p := range pages {
		if err := render(p); err != nil {
			fmt.Printf("FAILED %-26s %v\n", p.name, err)
			continue
		}
		fmt.Printf("rendered %-26s -> %s/%s.html\n", p.name, outRoot, p.name)
	}
}

func render(p page) error {
	tmpl, err := template.ParseFiles(p.files...)
	if err != nil {
		return fmt.Errorf("parse: %w", err)
	}
	name := "dashboard-layout"
	for _, f := range p.files {
		switch filepath.Base(f) {
		case "layout.html":
			name = "layout"
		case "login.html":
			name = "login"
		case "register.html":
			name = "register"
		}
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, name, p.data); err != nil {
		return fmt.Errorf("execute %s: %w", name, err)
	}
	out := instrument(buf.String(), p)
	return os.WriteFile(filepath.Join(outRoot, p.name+".html"), []byte(out), 0o644)
}

// instrument makes a rendered page viewable outside a server: it plants a
// session so the shell's own guard does not bounce it to /login, answers every
// fetch with an empty JSON body, and measures the finished layout into a <pre>
// so a headless browser can report overflow without an inspector.
//
// The script goes into the HEAD, not the end of the body, because a page that
// loads its own data does it in an inline script that runs as it is parsed --
// which is before any script at the foot of the body. Placed there, the fetch
// stub arrived after the first request had already gone to the static server
// and come back as its 404 HTML page. The measuring half still waits for load.
func instrument(html string, p page) string {
	head := "<script>\n" +
		"try {\n" +
		"  localStorage.setItem('token','render-harness');\n" +
		"  localStorage.setItem('role'," + jsString(p.role) + ");\n" +
		"} catch (e) {}\n" +
		"</script>\n"
	html = strings.Replace(html, "<head>", "<head>\n"+head, 1)

	// A stub value is the RESPONSE TEXT, so it is quoted here: emitted raw it
	// would be a JS array literal, and Response() would stringify that to
	// "[object Object]" instead of serving the fixture's JSON.
	stubs := ""
	for url, body := range p.stub {
		stubs += "  " + jsString(url) + ":" + jsString(body) + ",\n"
	}
	script := `<script>
(function () {
  var STUBS = {
` + stubs + `  };
  window.fetch = function (input) {
    var url = typeof input === "string" ? input : (input && input.url) || "";
    var body = "[]";
    for (var key in STUBS) {
      if (url.indexOf(key) !== -1) { body = STUBS[key]; break; }
    }
    return Promise.resolve(new Response(body, {status: 200, headers: {"Content-Type": "application/json"}}));
  };
  window.addEventListener("load", function () {
    setTimeout(function () {
      var vw = document.documentElement.clientWidth;
      var over = [];
      var nodes = document.querySelectorAll("body *");
      for (var i = 0; i < nodes.length; i++) {
        var el = nodes[i];
        var cs = getComputedStyle(el);
        if (cs.position === "fixed" || cs.display === "none" || cs.visibility === "hidden") continue;
        var r = el.getBoundingClientRect();
        if (r.width === 0 || r.height === 0) continue;
        if (r.width > vw + 1 || r.right > vw + 1 || r.left < -1) {
          var cls = (typeof el.className === "string" ? el.className.trim().split(/\s+/).slice(0, 3).join(".") : "");
          var label = el.tagName.toLowerCase() + (el.id ? "#" + el.id : "") + (cls ? "." + cls : "");
          label += " w=" + Math.round(r.width) + " left=" + Math.round(r.left) + " right=" + Math.round(r.right);
          // What the element is inside tells a reader whether being wider than
          // the viewport is a defect or the point. A row inside a scrollable
          // table, a control inside the off-canvas drawer and the feedback form's
          // honeypot are all wider than (or parked outside) the viewport by
          // design; nothing else is. Guessing from the class name got this wrong,
          // so the ancestry is measured here instead.
          var holder = el.closest("table.data-table, .table-scroll, .sidebar, .feedback-honeypot, .setup-modal");
          if (holder) {
            var hcls = (typeof holder.className === "string" ? holder.className.trim().split(/\s+/)[0] : "");
            label += " in:" + holder.tagName.toLowerCase() + (hcls ? "." + hcls : "");
          }
          if (over.indexOf(label) === -1) over.push(label);
        }
      }
      var out = {
        page: ` + jsString(p.name) + `,
        viewport: vw,
        scrollWidth: document.documentElement.scrollWidth,
        horizontalScroll: document.documentElement.scrollWidth > vw + 1,
        overflowing: over.slice(0, 40)
      };
      var pre = document.createElement("pre");
      pre.id = "HARNESS_METRICS";
      pre.textContent = JSON.stringify(out);
      document.body.appendChild(pre);

      // Grid geometry. A grid can be right at every width and still be laying
      // its children out one per row, so the overflow check above says nothing
      // about whether the cards actually formed a row. Report, per grid, how
      // many distinct child offsets there are: that is the column count.
      var sel = ".stats-grid,.summary-grid,.dashboard-grid,.settings-grid," +
                ".registration-shell,.communication-grid,.feature-grid";
      var grids = document.querySelectorAll(sel);
      var geom = [];
      for (var g = 0; g < grids.length; g++) {
        var gel = grids[g];
        var gcs = getComputedStyle(gel);
        var kids = gel.children;
        var lefts = [], tops = [], widths = [];
        for (var c = 0; c < kids.length; c++) {
          var kcs = getComputedStyle(kids[c]);
          if (kcs.display === "none") continue;
          var kr = kids[c].getBoundingClientRect();
          if (lefts.indexOf(Math.round(kr.left)) === -1) lefts.push(Math.round(kr.left));
          if (tops.indexOf(Math.round(kr.top)) === -1) tops.push(Math.round(kr.top));
          widths.push(Math.round(kr.width));
        }
        geom.push({
          cls: (typeof gel.className === "string" ? gel.className.trim() : ""),
          display: gcs.display,
          template: gcs.gridTemplateColumns,
          gap: gcs.gap,
          children: kids.length,
          columns: lefts.length,
          rows: tops.length,
          childWidths: widths.slice(0, 8)
        });
      }
      var gpre = document.createElement("pre");
      gpre.id = "HARNESS_GEOM";
      gpre.textContent = JSON.stringify(geom);
      document.body.appendChild(gpre);

      // Tables. A table wider than its card is CLIPPED, because .card carries
      // overflow: hidden -- so whether it fits the viewport is not the
      // question. The question is whether what does not fit can be reached,
      // which is what scrollable says. firstThLeft against firstTdLeft is the
      // other half: a table made scrollable with display: block must still lay
      // its header and body out in the same columns.
      var tables = document.querySelectorAll("table.data-table");
      var tinfo = [];
      for (var t = 0; t < tables.length; t++) {
        var tel = tables[t];
        var tcs = getComputedStyle(tel);
        var tr = tel.getBoundingClientRect();
        var card = tel.closest(".card, .report-sheet");
        var cr = card ? card.getBoundingClientRect() : null;
        var th = tel.querySelector("thead tr th");
        var td = tel.querySelector("tbody tr td");
        tinfo.push({
          display: tcs.display,
          overflowX: tcs.overflowX,
          width: Math.round(tr.width),
          cardWidth: cr ? Math.round(cr.width) : null,
          scrollWidth: tel.scrollWidth,
          clientWidth: tel.clientWidth,
          scrollable: tel.scrollWidth > tel.clientWidth + 1,
          pastCard: cr ? Math.round(tr.right - cr.right) : null,
          thLeft: th ? Math.round(th.getBoundingClientRect().left) : null,
          tdLeft: td ? Math.round(td.getBoundingClientRect().left) : null
        });
      }
      var tpre = document.createElement("pre");
      tpre.id = "HARNESS_TABLES";
      tpre.textContent = JSON.stringify(tinfo);
      document.body.appendChild(tpre);

      // Score-profile chart. It is drawn from the same rows the table holds, so
      // the question is not whether it has data but whether each bar is inside
      // its own track and whether the row still reads on one line at 375px --
      // the width where the subject column is capped and has to truncate.
      var charts = document.querySelectorAll(".score-chart");
      var cinfo = [];
      for (var ch = 0; ch < charts.length; ch++) {
        var cel = charts[ch];
        var crows = cel.querySelectorAll(".score-chart-row");
        var bars = [];
        for (var cr2 = 0; cr2 < crows.length; cr2++) {
          var track = crows[cr2].querySelector(".score-chart-track");
          var bar = crows[cr2].querySelector(".score-chart-bar");
          var subj = crows[cr2].querySelector(".score-chart-subject");
          var val = crows[cr2].querySelector(".score-chart-value");
          var br2 = bar.getBoundingClientRect();
          var tr2 = track.getBoundingClientRect();
          var rr2 = crows[cr2].getBoundingClientRect();
          bars.push({
            subject: subj ? subj.textContent : null,
            value: val ? val.textContent : null,
            barWidth: Math.round(br2.width),
            trackWidth: Math.round(tr2.width),
            barOutsideTrack: Math.round(br2.width) > Math.round(tr2.width) + 1 || Math.round(br2.left) < Math.round(tr2.left) - 1,
            subjectTruncated: subj ? subj.scrollWidth > subj.clientWidth + 1 : null,
            rowHeight: Math.round(rr2.height),
            rowRight: Math.round(rr2.right)
          });
        }
        var cr3 = cel.getBoundingClientRect();
        cinfo.push({
          hidden: cel.hidden,
          groups: cel.querySelectorAll(".score-chart-group").length,
          rows: crows.length,
          width: Math.round(cr3.width),
          pastViewport: Math.round(cr3.right) > vw + 1,
          bars: bars
        });
      }
      var cpre = document.createElement("pre");
      cpre.id = "HARNESS_CHART";
      cpre.textContent = JSON.stringify(cinfo);
      document.body.appendChild(cpre);

      // The setup dialog. It claims aria-modal="true", so the questions are
      // whether focus starts inside it, whether it stays inside when something
      // outside is focused, and where it lands when the dialog closes. Every
      // answer is read off document.activeElement in a real browser.
      var sm = document.getElementById("setupModal");
      if (sm) {
        var describe = function (el) {
          if (!el) return "none";
          var s = el.tagName.toLowerCase() + (el.id ? "#" + el.id : "");
          if (typeof el.className === "string" && el.className.trim()) {
            s += "." + el.className.trim().split(/\s+/)[0];
          }
          return s;
        };
        var dlginfo = {
          visible: getComputedStyle(sm).display !== "none",
          focusInside: sm.contains(document.activeElement),
          focusOn: describe(document.activeElement)
        };
        var outside = document.querySelector(".sidebar-nav-link") || document.querySelector(".sidebar a");
        if (outside) {
          outside.focus();
          dlginfo.afterFocusingOutside = sm.contains(document.activeElement)
            ? "kept inside: " + describe(document.activeElement)
            : "ESCAPED to " + describe(document.activeElement);
        }
        var skip = document.getElementById("setupSkipBtn");
        if (skip) {
          skip.click();
          setTimeout(function () {
            dlginfo.afterClose = {
              dialogHidden: sm.hidden,
              focusOn: describe(document.activeElement),
              focusOnMainContent: document.activeElement === document.getElementById("main-content")
            };
            var dpre = document.createElement("pre");
            dpre.id = "HARNESS_MODAL";
            dpre.textContent = JSON.stringify(dlginfo);
            document.body.appendChild(dpre);
          }, 200);
        }
      }

      // Motion. What matters for prefers-reduced-motion is not the media query
      // but what the browser then computes: a duration of 0.01ms on every
      // animated element on the page, and animation-name: none where an
      // entrance is skipped outright.
      var want = [".stat-card", ".card", ".summary-grid > *", ".site-footer", ".ftr-doodle",
                  ".ftr-doodle-art path", ".ftr-doodle-hand", ".score-chart-bar", ".sidebar",
                  ".topbar", ".badge"];
      var minfo = [];
      for (var mi = 0; mi < want.length; mi++) {
        var mel = document.querySelector(want[mi]);
        if (!mel) { minfo.push({sel: want[mi], present: false}); continue; }
        var mcs = getComputedStyle(mel);
        minfo.push({
          sel: want[mi], present: true,
          animationName: mcs.animationName,
          animationDuration: mcs.animationDuration,
          transitionDuration: mcs.transitionDuration,
          transitionProperty: mcs.transitionProperty
        });
      }
      var spre = document.createElement("pre");
      spre.id = "HARNESS_MOTION";
      spre.textContent = JSON.stringify({
        reducedMotion: window.matchMedia("(prefers-reduced-motion: reduce)").matches,
        elements: minfo
      });
      document.body.appendChild(spre);

      // Chrome refuses to make a window narrower than about 500px, so the only
      // way to measure a true 375px layout viewport is to load the page in an
      // iframe of that width. A framed page hands its measurements to __frame.html,
      // which is the document the browser is actually told to dump.
      if (window.parent !== window) {
        try { window.parent.postMessage({metrics: out, geom: geom, tables: tinfo, chart: cinfo}, "*"); } catch (e) {}
      }
    }, 400);
  });
})();
</script>
`
	return strings.Replace(html, "</head>", script+"</head>", 1)
}

func jsString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}
