package helpers

import "testing"

// These cover the single mapping between a role and the page it lands on.
//
// The point of the map existing at all is that it FAILS SAFELY: a role it does
// not recognise has no destination, and the login handler refuses to sign such
// an account in rather than sending it somewhere. So the assertions here are as
// much about what is NOT mapped as about what is.

// TestDashboardPathForRoleIsExplicit pins each role this school issues to its
// existing page. These four paths are the pages registered in main.go; if one
// is ever renamed, this test is where the mapping must be renamed with it.
func TestDashboardPathForRoleIsExplicit(t *testing.T) {
	cases := map[string]string{
		RoleStudent: "/student/dashboard",
		RoleTeacher: "/teacher/dashboard",
		RoleParent:  "/parent/dashboard",
		RoleStaff:   "/admin-staff/dashboard",
		RoleAdmin:   "/admin/dashboard",
	}
	for role, want := range cases {
		got, known := DashboardPathForRole(role)
		if !known {
			t.Errorf("DashboardPathForRole(%q) reports the role is unknown", role)
		}
		if got != want {
			t.Errorf("DashboardPathForRole(%q) = %q, want %q", role, got, want)
		}
	}

	// No two roles may share a destination: two roles pointing at one page would
	// mean one of them is being sent to a dashboard it was not granted.
	seen := map[string]string{}
	for role := range cases {
		path, _ := DashboardPathForRole(role)
		if other, clash := seen[path]; clash {
			t.Errorf("roles %q and %q both land on %q", other, role, path)
		}
		seen[path] = role
	}
}

// TestDashboardPathForRoleNormalizesTheKnownSpellings covers the aliases that
// come from the data rather than from the route table: the teachers table stores
// "Admin Staff" (with a space) in employee_role, older code and tokens use
// "admin_staff", and the token role is "staff". All three are the same account
// type and must reach the same page.
func TestDashboardPathForRoleNormalizesTheKnownSpellings(t *testing.T) {
	for _, spelling := range []string{
		"staff", "Staff", " STAFF ", "admin_staff", "ADMIN_STAFF", "admin staff", "Admin Staff", " admin staff ",
	} {
		path, known := DashboardPathForRole(spelling)
		if !known || path != "/admin-staff/dashboard" {
			t.Errorf("DashboardPathForRole(%q) = (%q, %v), want (\"/admin-staff/dashboard\", true)", spelling, path, known)
		}
	}

	// Case and surrounding space are normalised for every role, because a role
	// read from a column is not guaranteed to be spelled as typed here.
	for spelling, want := range map[string]string{
		"STUDENT":   "student",
		" Teacher ": "teacher",
		"Parent":    "parent",
		"ADMIN":     "admin",
	} {
		if got := NormalizeRole(spelling); got != want {
			t.Errorf("NormalizeRole(%q) = %q, want %q", spelling, got, want)
		}
	}
}

// TestUnknownRolesHaveNoDashboard is the fail-safe property: nothing that is not
// one of this school's roles may resolve to a page, and in particular none of
// these may resolve to the administrator's.
func TestUnknownRolesHaveNoDashboard(t *testing.T) {
	for _, role := range []string{
		"",
		" ",
		"wizard",
		"superuser",
		"root",
		"administrator", // the display name, not the role
		"adm",           // a truncation must not match
		"adminn",
		"student_admin",
		"staff_admin",
		"admin_staff_admin",
	} {
		path, known := DashboardPathForRole(role)
		if known {
			t.Errorf("DashboardPathForRole(%q) = (%q, true); an unrecognised role must have no destination", role, path)
		}
		if got := NormalizeRole(role); got != "" {
			t.Errorf("NormalizeRole(%q) = %q, want \"\"", role, got)
		}
	}
}
