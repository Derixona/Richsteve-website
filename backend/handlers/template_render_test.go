package handlers

import (
	"bytes"
	"html/template"
	"os"
	"school-backend/models"
	"testing"
)

// TestNewAndModifiedTemplatesRender guards against template/data-shape
// mismatches (e.g. referencing a field that doesn't exist in the data map,
// or a route/endpoint typo) in templates added or modified for the
// Postgres/Neon production-readiness pass: the Fee Structures admin page,
// the live-data-driven student/parent results page, and the admin-staff
// registration forms (which must not reference removed fields).
func TestNewAndModifiedTemplatesRender(t *testing.T) {
	if _, err := os.Stat("../../frontend/templates/dashboard-layout.html"); os.IsNotExist(err) {
		t.Skip("legacy frontend templates removed")
	}
	cases := []struct {
		name  string
		files []string
		tmpl  string
		data  map[string]interface{}
	}{
		{
			name:  "admin fee structures page",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/fees.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "Fee Structures", "Role": "admin", "UserName": "Admin"},
		},
		{
			name:  "student results page (student role)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/student/result.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "My Results", "Role": "student", "UserName": "Test Student", "RegNumber": "RC-001",
				// Class and ProfileAvatar are what the print sheet reads, so the
				// test supplies them exactly as the page handler does.
				"Class": "JSS 1", "ProfileAvatar": "/static/assets/img/default-avatar.svg",
			},
		},
		{
			name:  "student results page (parent role, with children)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/student/result.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Child Results", "Role": "parent", "UserName": "Test Parent", "ParentName": "Test Parent",
				"Children": []childSummary{{ID: 1, FullName: "Test Child", RegNumber: "RC-101", Class: "JSS 1", AvatarPath: "/static/assets/img/default-avatar.svg"}},
			},
		},
		{
			name:  "student results page (parent role, no children)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/student/result.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "Child Results", "Role": "parent", "UserName": "Test Parent", "ParentName": "Test Parent", "Children": []childSummary{}},
		},
		{
			name:  "student settings page (profile forms)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/student/settings.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Settings", "Role": "student", "UserName": "Test Student",
				"ProfileAvatar": "/static/assets/img/default-avatar.svg",
				"Student":       models.Student{ID: 7, FullName: "Test Student", Email: "test@example.com", RegNumber: "RC-007", PhoneNumber: "08000000000"},
			},
		},
		{
			name:  "dashboard layout with first-login setup modal",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/student/dashboard.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Student Dashboard", "Role": "student", "UserName": "Test Student",
				"NeedsSetup": true,
			},
		},
		{
			// The manual add-student page used to be rendered here. It and its
			// template were retired with the workflow; the page the office
			// actually uses for intake is this queue, which is where an
			// application is approved or rejected.
			name:  "admin-staff pending registrations page",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/pending-students.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "Pending Registrations", "Role": "staff", "UserName": "Admin Staff"},
		},
		{
			name:  "admin-staff add-parent page",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin-staff/add-parent.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "Add Parent", "Role": "staff", "UserName": "Admin Staff"},
		},
		{
			// The same template renders for both roles, so both role values are
			// exercised: an admin-only field or a staff-only branch in the shared
			// sidebar would break one of these two.
			name:  "result entry workspace (admin-staff role)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin-staff/result-entry.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "Result Entry", "Role": "staff", "UserName": "Admin Staff"},
		},
		{
			name:  "result entry workspace (admin role)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin-staff/result-entry.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "Result Entry", "Role": "admin", "UserName": "Admin"},
		},
		{
			// Score entry is a teacher page. It was moved out of admin-staff/
			// because entering marks is the teacher's job now, and admin and
			// admin staff review and publish instead -- so this case renders the
			// teacher page under the teacher role, which is the only role that
			// can reach it.
			name:  "score entry page (teacher role)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/teacher/score-entry.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Score Entry", "Role": "teacher", "UserName": "Test Teacher",
				"Teacher": models.Teacher{ID: 4, FullName: "Test Teacher", EmployeeNumber: "EMP-004"},
			},
		},
		{
			// The attendance register, rendered under both role values for the
			// same reason as the result workspace below: it is one template
			// mounted under /admin/ and /admin-staff/, and the sidebar differs.
			name:  "attendance history (admin role)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/attendance-history.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Teacher Attendance", "Role": "admin", "UserName": "Admin",
				"Teachers": []models.Teacher{{ID: 4, FullName: "Test Teacher", EmployeeNumber: "EMP-004", Role: "teacher"}},
			},
		},
		{
			name:  "attendance history (admin staff role)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/attendance-history.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Teacher Attendance", "Role": "staff", "UserName": "Admin Staff",
				"Teachers": []models.Teacher{{ID: 4, FullName: "Test Teacher", EmployeeNumber: "EMP-004", Role: "teacher"}},
			},
		},
		{
			name:  "admin parents page (view + delete actions)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/parents.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Parents", "Role": "admin", "UserName": "Admin",
				"Parents": []struct {
					ID            int
					FullName      string
					Email         string
					PhoneNumber   string
					ChildrenCount int
				}{
					{ID: 3, FullName: "Test Parent", Email: "parent@example.com", PhoneNumber: "08000000000", ChildrenCount: 2},
				},
			},
		},
		{
			name:  "admin parents page (no parents)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/parents.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "Parents", "Role": "admin", "UserName": "Admin", "Parents": []interface{}{}},
		},
		{
			name:  "account settings page (admin role)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/settings.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Settings", "Role": "admin", "UserName": "Admin",
				"ProfileName": "Admin", "ProfileRoleLabel": "Administrator",
				"ProfileAvatar": "/static/assets/img/default-avatar.svg",
			},
		},
		{
			name:  "account settings page (admin staff role)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/settings.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Settings", "Role": "staff", "UserName": "AdminStaff",
				"ProfileName": "AdminStaff", "ProfileRoleLabel": "Admin Staff",
				"ProfileAvatar": "/static/assets/img/default-avatar.svg",
			},
		},
		{
			name:  "teacher settings page",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/teacher/settings.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Teacher Settings", "Role": "teacher", "UserName": "Test Teacher",
				"ProfileRoleLabel": "Teacher",
				"ProfileAvatar":    "/static/assets/img/default-avatar.svg",
				"Teacher":          models.Teacher{ID: 4, FullName: "Test Teacher", EmployeeNumber: "EMP-004"},
			},
		},
		{
			name:  "admin students page (view / departure / delete actions)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/students.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Students", "Role": "admin", "UserName": "Admin",
				"Students": []models.Student{
					{ID: 9, FullName: "Test Student", Email: "s@example.com", RegNumber: "RC-009", Class: "JSS 1", Gender: "male"},
				},
				"FirstLoginPending": 1, "MaleCount": 1, "FemaleCount": 0,
			},
		},
		{
			name:  "admin students page (no students)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/students.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Students", "Role": "admin", "UserName": "Admin",
				"Students":          []models.Student{},
				"FirstLoginPending": 0, "MaleCount": 0, "FemaleCount": 0,
			},
		},
		{
			name:  "archived students page (history modal)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/graduated-students.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "Archived Students", "Role": "admin", "UserName": "Admin"},
		},
		{
			name:  "admin teachers page (attendance + actions)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/teachers.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Teachers", "Role": "admin", "UserName": "Admin",
				"Teachers": []models.Teacher{
					{ID: 4, FullName: "Test Teacher", Email: "t@example.com", EmployeeNumber: "EMP-004", Subject: "Mathematics", EmployeeRole: "Class teacher", IsPresent: true},
				},
			},
		},
		{
			name:  "admin teachers page (no teachers)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/teachers.html"},
			tmpl:  "dashboard-layout",
			data:  map[string]interface{}{"Title": "Teachers", "Role": "admin", "UserName": "Admin", "Teachers": []models.Teacher{}},
		},
		{
			// One row per state the page has to be able to draw. The old
			// fixture was a single row behind an anonymous struct, which meant
			// the template could only ever be exercised down one branch -- and
			// the branch it took was the one that had already stopped being
			// reachable. Rendering the real adminPaymentRow, one per state,
			// fails loudly if a predicate or a badge is renamed out from under
			// the template.
			name:  "admin payments page (approve / reject)",
			files: []string{"../../frontend/templates/dashboard-layout.html", "../../frontend/templates/admin/payments.html"},
			tmpl:  "dashboard-layout",
			data: map[string]interface{}{
				"Title": "Payments", "Role": "admin", "UserName": "Admin", "PendingCount": 1,
				"Payments": []adminPaymentRow{
					// Paystack confirmed it; the school has not looked at it yet.
					{
						ID: 2, StudentName: "Test Student", StudentRegNumber: "RC-009",
						StudentClass: "JSS 1", AmountPaid: 25000, PaymentMethod: "Paystack",
						DatePaid: "2026-09-01", PaymentSucceed: true,
						PaymentStatus:  models.PaymentStatusSuccess,
						ApprovalStatus: models.PaymentApprovalPending,
					},
					// Confirmed and accepted: this one counts toward the balance.
					{
						ID: 3, StudentName: "Ada Okoro", StudentRegNumber: "RC-010",
						StudentClass: "JSS 1", AmountPaid: 18000, PaymentMethod: "Paystack",
						DatePaid: "2026-09-02", PaymentSucceed: true,
						PaymentStatus:  models.PaymentStatusSuccess,
						ApprovalStatus: models.PaymentApprovalApproved,
						ApprovedBy:     "admin",
					},
					// Confirmed by Paystack, refused by the school. The gateway
					// column still reads Verified; the fee stays outstanding.
					{
						ID: 4, StudentName: "Bola Ade", StudentRegNumber: "RC-011",
						StudentClass: "JSS 2", AmountPaid: 9000, PaymentMethod: "Paystack",
						DatePaid: "2026-09-03", PaymentSucceed: true,
						PaymentStatus:  models.PaymentStatusSuccess,
						ApprovalStatus: models.PaymentApprovalRejected,
					},
					// A row that never reached Paystack at all.
					{
						ID: 5, StudentName: "Chidi Eze", StudentRegNumber: "RC-012",
						StudentClass: "JSS 2", AmountPaid: 0, PaymentMethod: "Transfer",
						DatePaid:       "2026-09-04",
						PaymentStatus:  models.PaymentStatusPending,
						ApprovalStatus: models.PaymentApprovalPending,
					},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmpl, err := template.ParseFiles(tc.files...)
			if err != nil {
				t.Fatalf("failed to parse templates %v: %v", tc.files, err)
			}
			var out bytes.Buffer
			if err := tmpl.ExecuteTemplate(&out, tc.tmpl, tc.data); err != nil {
				t.Fatalf("ExecuteTemplate failed: %v", err)
			}
			if out.Len() == 0 {
				t.Fatalf("template rendered empty output")
			}
		})
	}
}
