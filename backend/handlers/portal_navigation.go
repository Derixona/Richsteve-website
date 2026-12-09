package handlers

import (
	"fmt"
	"net/url"
	"strings"
)

// Business-order primary destinations. Features live in their role's workspace;
// no new routes or authorization bypasses are introduced by these links.
type navigationGroup struct {
	Label, Target string
	Tools         [][2]string
}

var portalNavigation = map[string][]navigationGroup{
	"admin": {
		{"Overview", "dashboard", nil},
		{"People", "dashboard?view=people", [][2]string{{"Students", "students"}, {"Parents", "parents"}, {"Teachers", "teachers"}, {"Teacher onboarding", "onboard"}, {"Archived students", "graduated-students"}}},
		{"Academics", "dashboard?view=academics", [][2]string{{"Classes", "classes"}, {"Timetable & calendar", "dashboard?view=schedule"}, {"Academic sessions", "academic-sessions"}, {"Results", "results"}, {"Attendance history", "attendance-history"}, {"Promotion", "promotion"}}},
		{"Finance", "dashboard?view=finance", [][2]string{{"Payments & receipts", "payments"}, {"Fee structures", "fees"}}},
		{"School office", "dashboard?view=office", [][2]string{{"Noticeboard", "noticeboard"}, {"Emails", "emails"}, {"Visitor feedback", "feedback"}, {"Notification queue", "notification-queue"}, {"School gallery", "gallery"}, {"Royalty showcase", "royalty"}, {"Account & settings", "settings"}}},
	},
	"staff": {
		{"Overview", "dashboard", nil},
		{"People", "dashboard?view=people", [][2]string{{"Students", "students"}, {"Parents & family links", "parents"}, {"Archived students", "graduated-students"}}},
		{"Academics", "dashboard?view=academics", [][2]string{{"Classes", "classes"}, {"Timetable & calendar", "dashboard?view=schedule"}, {"Result review", "result-entry"}, {"Attendance history", "attendance-history"}, {"Promotion", "promotion"}}},
		{"School office", "dashboard?view=office", [][2]string{{"Noticeboard", "noticeboard"}, {"School gallery", "gallery"}, {"Royalty showcase", "royalty"}}},
		{"Account", "settings", nil},
	},
	"teacher": {
		{"Overview", "dashboard", nil},
		{"Classroom", "dashboard?view=classroom", [][2]string{{"My class", "dashboard?view=my-class"}, {"Class attendance", "dashboard?view=attendance"}, {"My attendance", "dashboard?view=own-attendance"}, {"Assigned subjects", "dashboard?view=subjects"}}},
		{"Results", "score-entry", nil},
		{"Updates", "noticeboard", nil}, {"Account", "settings", nil},
	},
	"student": {
		{"Overview", "dashboard", nil},
		{"Learning", "dashboard?view=learning", [][2]string{{"Results", "result"}, {"Class attendance", "dashboard?view=attendance"}, {"My attendance", "dashboard?view=own-attendance"}, {"Assigned subjects", "dashboard?view=subjects"}, {"Timetable", "timetable"}}},
		{"Payments", "dashboard?view=payments", [][2]string{{"Make payment", "payment"}, {"History & receipts", "payment-history"}}},
		{"Updates", "noticeboard", nil}, {"Account", "settings", nil},
	},
	"parent": {
		{"Overview", "dashboard", nil},
		{"Children & learning", "dashboard?view=learning", [][2]string{{"Attendance & learning", "dashboard?view=learning"}, {"Term results", "result"}, {"Timetable & calendar", "dashboard?view=schedule"}}},
		{"Fees & payments", "dashboard?view=payments", nil},
		{"Updates", "noticeboard", nil}, {"Account", "settings", nil},
	},
}

func navigationHub(role, view string) bool {
	if role == "parent" {
		return false
	}
	for _, group := range portalNavigation[role] {
		if group.Target == "dashboard?view="+view && len(group.Tools) > 0 {
			return true
		}
	}
	return false
}
func navigationMatches(target, prefix, path, view string) bool {
	u, err := url.Parse("/" + prefix + "/" + target)
	return err == nil && u.Path == path && u.Query().Get("view") == view
}
func navigationLocation(role, path, view string) (string, string) {
	if (strings.HasSuffix(path, "/dashboard") || strings.HasSuffix(path, "/settings")) && view == "noticeboard" {
		prefix := role
		if role == "staff" {
			prefix = "admin-staff"
		}
		return "/" + prefix + "/noticeboard", ""
	}
	// Retain active grouping for legacy/bookmarked routes without changing guards.
	switch path {
	case "/admin/pending-students":
		path = "/admin/students"
	case "/admin-staff/pending-students":
		path = "/admin-staff/students"
	case "/admin/registration":
		path = "/admin/onboard"
	case "/admin/attendance":
		path = "/admin/teachers"
	case "/parent/children":
		path = "/parent/dashboard"
		view = "learning"
	case "/parent/news":
		path = "/parent/noticeboard"
	case "/admin-staff/add-parent":
		path = "/admin-staff/parents"
	}
	if view == "schedule" && strings.HasSuffix(path, "/dashboard") && role == "teacher" {
		return path, "classroom"
	}
	if role == "teacher" {
		switch path {
		case "/teacher/my-class", "/teacher/attendance", "/teacher/ca-review", "/teacher/publish-results":
			view = strings.TrimPrefix(path, "/teacher/")
			path = "/teacher/dashboard"
		case "/teacher/ca", "/teacher/result-prep":
			path = "/teacher/score-entry"
			view = ""
		}
		if path == "/teacher/dashboard" && (view == "ca" || view == "result-prep") {
			path = "/teacher/score-entry"
			view = ""
		}
	}
	if role == "student" && path == "/student/attendance" {
		path = "/student/dashboard"
		view = "attendance"
	}
	return path, view
}

func activeNavigationGroup(role, prefix, path, view string) *navigationGroup {
	path, view = navigationLocation(role, path, view)
	for i := range portalNavigation[role] {
		g := &portalNavigation[role][i]
		if navigationMatches(g.Target, prefix, path, view) {
			return g
		}
		for _, tool := range g.Tools {
			if navigationMatches(tool[1], prefix, path, view) {
				return g
			}
		}
	}
	// Unknown dashboard query values retain the overview, matching page routing.
	if strings.HasSuffix(path, "/dashboard") && len(portalNavigation[role]) > 0 {
		return &portalNavigation[role][0]
	}
	return nil
}
func buildPortalMenu(role, prefix, path, view, userID string, badge interface{}) []portalMenuItem {
	active := activeNavigationGroup(role, prefix, path, view)
	items := make([]portalMenuItem, 0, 5)
	for _, group := range portalNavigation[role] {
		item := portalMenuItem{Label: group.Label, Href: "/" + prefix + "/" + group.Target, Current: active != nil && active.Label == group.Label, Icon: navigationIcon(group.Label)}
		if role == "admin" && group.Label == "School office" && badge != nil && fmt.Sprint(badge) != "0" {
			item.Badge = badge
		}
		items = append(items, item)
	}
	return items
}
func buildNavigationTools(role, prefix, path, view string) []portalMenuItem {
	group := activeNavigationGroup(role, prefix, path, view)
	if group == nil {
		return nil
	}
	path, view = navigationLocation(role, path, view)
	items := make([]portalMenuItem, 0, len(group.Tools))
	for _, tool := range group.Tools {
		items = append(items, portalMenuItem{Label: tool[0], Href: "/" + prefix + "/" + tool[1], Current: navigationMatches(tool[1], prefix, path, view)})
	}
	return items
}

// Subject-only teachers have no class/result tools, even before JavaScript loads.
func teacherWorkflowMenu(classTeacher bool, path, view string) []portalMenuItem {
	groups := [][2]string{{"Dashboard", "/teacher/dashboard"}, {"Teaching", "/teacher/dashboard?view=subjects"}, {"My attendance", "/teacher/dashboard?view=own-attendance"}, {"Updates", "/teacher/noticeboard"}, {"Account", "/teacher/settings"}}
	if classTeacher {
		groups = [][2]string{{"Dashboard", "/teacher/dashboard"}, {"Teaching", "/teacher/dashboard?view=classroom"}, {"Class results", "/teacher/score-entry"}, {"Updates", "/teacher/noticeboard"}, {"Account", "/teacher/settings"}}
	}
	out := []portalMenuItem{}
	for _, g := range groups {
		u, _ := url.Parse(g[1])
		current := u.Path == path && u.Query().Get("view") == view
		if g[0] == "Teaching" && (view == "schedule" || view == "classroom" || view == "my-class" || view == "attendance" || view == "subjects" || classTeacher && view == "own-attendance" || path == "/teacher/attendance" || path == "/teacher/my-class") {
			current = true
		}
		if classTeacher && g[0] == "Class results" && (strings.Contains(path, "result") || strings.Contains(path, "/ca") || view == "assessments" || view == "ca" || view == "ca-review" || view == "result-prep" || view == "publish-results") {
			current = true
		}
		out = append(out, portalMenuItem{Label: g[0], Href: g[1], Current: current, Icon: navigationIcon(g[0])})
	}
	return out
}
func teacherTeachingTools(classTeacher bool, path, view string) []portalMenuItem {
	if !(view == "schedule" || view == "classroom" || view == "my-class" || view == "attendance" || view == "subjects" || view == "own-attendance" || path == "/teacher/my-class" || path == "/teacher/attendance") {
		return nil
	}
	groups := [][2]string{}
	if classTeacher {
		groups = append(groups, [2]string{"My class", "dashboard?view=classroom"}, [2]string{"Class attendance", "attendance"})
	}
	groups = append(groups, [2]string{"My timetable & calendar", "dashboard?view=schedule"}, [2]string{"Assigned subjects", "dashboard?view=subjects"}, [2]string{"My attendance", "dashboard?view=own-attendance"})
	out := []portalMenuItem{}
	for _, g := range groups {
		current := navigationMatches(g[1], "teacher", path, view)
		if g[0] == "My class" && (view == "my-class" || path == "/teacher/my-class") {
			current = true
		}
		out = append(out, portalMenuItem{Label: g[0], Href: "/teacher/" + g[1], Current: current})
	}
	return out
}
func navigationIcon(label string) string {
	switch label {
	case "Overview", "Dashboard":
		return "M3 10l9-7 9 7v10H3z M9 20v-7h6v7"
	case "People":
		return "M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2 M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8 M20 8v6 M17 11h6"
	case "Teaching", "Classroom", "Academics", "Learning", "Children & learning":
		return "M3 4h7l2 2 2-2h7v15h-7l-2 2-2-2H3z M12 6v15"
	case "Finance", "Fees & payments", "Payments":
		return "M3 5h18v15H3z M3 9h18 M15 15h3"
	case "Results", "Class results":
		return "M5 3h14v18H5z M9 8h6 M9 12h6 M9 16h4"
	case "Updates", "School office":
		return "M4 5h16v14H7l-3 3z M8 9h8 M8 13h5"
	case "My attendance":
		return "M4 5h16v16H4z M8 3v4 M16 3v4 M4 10h16 M9 15l2 2 4-4"
	default:
		return "M20 21v-2a7 7 0 0 0-14 0v2 M13 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8"
	}
}
