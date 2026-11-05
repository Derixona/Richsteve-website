package handlers

import (
	"database/sql"
	"net/http"
	"school-backend/middleware"
)

// canAccessStudent reports whether the currently authenticated caller is
// allowed to view or modify the given student record. Admins and staff can
// access any student, a student can access their own record, and a parent
// can access only students they are linked to via parent_children.
func canAccessStudent(db *sql.DB, r *http.Request, studentID string) bool {
	role, ok := middleware.RoleFromContext(r)
	if !ok {
		return false
	}
	switch role {
	case "admin", "staff":
		return true
	case "student":
		userID, ok := middleware.UserIDFromContext(r)
		return ok && userID == studentID
	case "parent":
		userID, ok := middleware.UserIDFromContext(r)
		if !ok || db == nil {
			return false
		}
		var count int
		if err := db.QueryRow(
			"SELECT COUNT(*) FROM parent_children WHERE parent_id = $1 AND student_id = $2 AND verification_status = 'verified'",
			userID, studentID,
		).Scan(&count); err != nil {
			return false
		}
		return count > 0
	default:
		return false
	}
}

// canAccessTeacher reports whether the caller may view the given teacher's
// record: admins/staff can access any teacher, and a teacher can access
// their own record.
func canAccessTeacher(r *http.Request, teacherID string) bool {
	role, ok := middleware.RoleFromContext(r)
	if !ok {
		return false
	}
	switch role {
	case "admin", "staff":
		return true
	case "teacher":
		userID, ok := middleware.UserIDFromContext(r)
		return ok && userID == teacherID
	default:
		return false
	}
}

// canAccessParent reports whether the caller may view the given parent's
// record: admins/staff can access any parent, and a parent can access their
// own record.
func canAccessParent(r *http.Request, parentID string) bool {
	role, ok := middleware.RoleFromContext(r)
	if !ok {
		return false
	}
	switch role {
	case "admin", "staff":
		return true
	case "parent":
		userID, ok := middleware.UserIDFromContext(r)
		return ok && userID == parentID
	default:
		return false
	}
}
