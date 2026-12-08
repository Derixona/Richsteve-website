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
		{"Academics", "dashboard?view=academics", [][2]string{{"Classes", "classes"}, {"Academic sessions", "academic-sessions"}, {"Results", "results"}, {"Attendance history", "attendance-history"}, {"Promotion", "promotion"}}},
		{"Finance", "dashboard?view=finance", [][2]string{{"Payments & receipts", "payments"}, {"Fee structures", "fees"}}},
		{"School office", "dashboard?view=office", [][2]string{{"Noticeboard", "noticeboard"}, {"Emails", "emails"}, {"Visitor feedback", "feedback"}, {"Notification queue", "notification-queue"}, {"School gallery", "gallery"}, {"Royalty showcase", "royalty"}, {"Account & settings", "settings"}}},
	},
	"staff": {
		{"Overview", "dashboard", nil},
		{"People", "dashboard?view=people", [][2]string{{"Students", "students"}, {"Parents & family links", "parents"}, {"Archived students", "graduated-students"}}},
		{"Academics", "dashboard?view=academics", [][2]string{{"Classes", "classes"}, {"Result review", "result-entry"}, {"Attendance history", "attendance-history"}, {"Promotion", "promotion"}}},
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
		{"Children & learning", "dashboard?view=learning", [][2]string{{"Attendance & learning", "dashboard?view=learning"}, {"Term results", "result"}}},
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
		item := portalMenuItem{Label: group.Label, Href: "/" + prefix + "/" + group.Target, Current: active != nil && active.Label == group.Label}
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
	groups := [][2]string{{"Overview", "/teacher/dashboard"}, {"Assigned subjects", "/teacher/dashboard?view=subjects"}, {"My attendance", "/teacher/dashboard?view=own-attendance"}, {"Updates", "/teacher/noticeboard"}, {"Account", "/teacher/settings"}}
	if classTeacher {
		groups = [][2]string{{"Overview", "/teacher/dashboard"}, {"Classroom", "/teacher/dashboard?view=classroom"}, {"Results", "/teacher/score-entry"}, {"Updates", "/teacher/noticeboard"}, {"Account", "/teacher/settings"}}
	}
	out := []portalMenuItem{}
	for _, g := range groups {
		u, _ := url.Parse(g[1])
		current := u.Path == path && u.Query().Get("view") == view
		if classTeacher && g[0] == "Classroom" && (view == "my-class" || view == "attendance" || view == "subjects" || view == "own-attendance" || path == "/teacher/attendance" || path == "/teacher/my-class") {
			current = true
		}
		if classTeacher && g[0] == "Results" && (strings.Contains(path, "result") || strings.Contains(path, "/ca") || view == "assessments" || view == "ca" || view == "ca-review" || view == "result-prep" || view == "publish-results") {
			current = true
		}
		out = append(out, portalMenuItem{Label: g[0], Href: g[1], Current: current})
	}
	return out
}
