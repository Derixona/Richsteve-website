package handlers

import (
	"net/http"
	"strings"

	"school-backend/middleware"
)

// lightweightPortalWorkspace skips HOME metrics only when the resolved page is
// a workspace/hub. Directory/payment pages also avoid unused legacy table hydration. It does not cache school data or skip authentication, profile
// setup, teacher responsibility checks, API authorization or result fee gates.
func lightweightPortalWorkspace(path, view, role string) bool {
	if role != "admin" && role != "staff" && role != "teacher" && role != "parent" {
		return false
	}
	path = cleanRoutePath(path)
	if portalRoutes[path] != role {
		return false
	}
	if role == "parent" {
		return path == "/parent/dashboard" && view == "schedule"
	}
	if role == "teacher" && strings.HasSuffix(path, "/dashboard") {
		switch view {
		case "classroom", "subjects", "own-attendance", "assessments":
			return true
		}
	}
	file, _ := portalPageFor(path, view, role)
	return file != "dashboard-"+role
}
func (h *PageHandler) renderLightweightWorkspace(w http.ResponseWriter, r *http.Request, role string) bool {
	actual, ok := middleware.RoleFromContext(r)
	if !ok || actual != role {
		return false
	}
	id, ok := middleware.UserIDFromContext(r)
	if !ok || id == "" {
		return false
	}
	view := r.URL.Query().Get("view")
	if view == "" {
		view = r.URL.Query().Get("tab")
	}
	if !lightweightPortalWorkspace(r.URL.Path, view, role) {
		return false
	}
	_, module := portalPageFor(cleanRoutePath(r.URL.Path), view, role)
	title := "Workspace"
	switch module {
	case "teacher-my-class":
		title = "My class"
	case "teacher-attendance":
		title = "Class attendance"
	case "noticeboard":
		title = "Updates"
	case "directory-student":
		title = "Students"
	case "directory-parent":
		title = "Parents & family links"
	case "directory-teacher":
		title = "Teachers"
	case "payment-history":
		title = "Payments & receipts"
	}
	h.render(w, r, nil, "", map[string]interface{}{"Role": role, "Title": title, "UserName": role})
	return true
}

// Only a constant, current-page module path is preloaded. This starts its fetch
// during HTML parsing instead of after portal.js and its import map finish.
// No other role's pages, private API payloads or speculative GETs are prefetched.
func portalModuleAsset(module string) string {
	switch module {
	case "dashboard":
		return "dashboard.js"
	case "timetable":
		return "timetable.js"
	case "class-result-workflow":
		return "class-results.js"
	case "teacher-workspace":
		return "teacher-workspace.js"
	case "settings":
		return "settings.js"
	case "noticeboard":
		return "noticeboard.js"
	case "teacher-my-class", "teacher-attendance", "teacher-ca", "teacher-ca-review", "teacher-result-prep", "teacher-publish-results":
		return "academic.js"
	case "student-attendance":
		return "student-attendance.js"
	case "make-payment", "payment-history":
		return "payments.js"
	case "directory-student", "directory-parent", "directory-teacher", "account-registration":
		return "people.js"
	case "classes", "fees", "academic-sessions", "pending-registrations":
		return "office.js"
	case "promotion", "archive":
		return "lifecycle.js"
	case "results":
		return "results.js"
	case "result-review", "attendance-history":
		return "review.js"
	case "emails", "visitor-feedback":
		return "messages.js"
	case "royalty-manager", "gallery-manager", "notification-queue":
		return "content-managers.js"
	}
	return ""
}
