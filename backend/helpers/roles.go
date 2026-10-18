package helpers

import "strings"

// The roles this application recognises, as the ONE vocabulary the token, the
// route guards and the post-login redirect all speak.
//
// They are canonical strings rather than an enum because they are carried in
// the JWT claims and compared against what main.go's RequireRole calls; the
// point of naming them here is that a value is spelled once, in one file, so a
// guard and a redirect cannot disagree about what "staff" is.
const (
	RoleStudent = "student"
	RoleTeacher = "teacher"
	RoleParent  = "parent"
	RoleStaff   = "staff"
	RoleAdmin   = "admin"
)

// dashboardForRole is the ONE place a role is turned into a landing page.
//
// It is a map with no default entry on purpose: an account whose role is not a
// key here has no landing page, and the login handler refuses to issue it a
// session rather than sending it somewhere. The failure mode this avoids is the
// interesting one -- a fallback such as "admin" would turn every unrecognised
// or malformed role into an administrator, which is precisely the account
// nothing else in the system is allowed to guess at.
//
// The paths are the existing pages registered in main.go, spelled exactly as
// they are registered there; nothing here invents a route.
var dashboardForRole = map[string]string{
	RoleStudent: "/student/dashboard",
	RoleTeacher: "/teacher/dashboard",
	RoleParent:  "/parent/dashboard",
	RoleStaff:   "/admin-staff/dashboard",
	RoleAdmin:   "/admin/dashboard",
}

// NormalizeRole reduces the several spellings of one role to its canonical
// value, or returns "" for a role this application does not recognise.
//
// The aliases are the ones that genuinely exist in the data:
//
//   - "admin staff" (with a space) is the teachers.employee_role value that
//     marks an employee as admin staff rather than a subject teacher;
//   - "admin_staff" (with an underscore) is the older spelling of that same
//     distinction, kept because tokens and queries in the wild carry it;
//   - "staff" is the role a token is actually issued for those accounts.
//
// Everything else -- "wizard", "Admin ", an empty string, a value from a column
// someone edited by hand -- is unknown and answers "".
func NormalizeRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case RoleStudent:
		return RoleStudent
	case RoleTeacher:
		return RoleTeacher
	case RoleParent:
		return RoleParent
	case RoleAdmin:
		return RoleAdmin
	case RoleStaff, "admin_staff", "admin staff":
		return RoleStaff
	default:
		return ""
	}
}

// DashboardPathForRole reports the page a signed-in account of this role lands
// on, and whether that role is one the application recognises.
//
// A false second return is not "use the default" -- there is no default. It
// means the account must not be signed in at all.
func DashboardPathForRole(role string) (string, bool) {
	path, known := dashboardForRole[NormalizeRole(role)]
	return path, known
}
