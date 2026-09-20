package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"school-backend/models"

	"github.com/gorilla/mux"
)

// ClassManagementHandler exposes the school's centralized class list and
// per-class student rosters, reused across student management, result
// entry, and promotion so a class name is never duplicated or freely typed
// in more than one place.
type ClassManagementHandler struct {
	DB *sql.DB
}

func NewClassManagementHandler(db *sql.DB) *ClassManagementHandler {
	return &ClassManagementHandler{DB: db}
}

// classSummary is a class plus how many active students currently belong to it.
type classSummary struct {
	models.Class
	StudentCount int `json:"student_count"`
}

// ListClasses returns every official class with its live active-student count.
func (h *ClassManagementHandler) ListClasses(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(`
		SELECT c.id, c.name, COUNT(s.id) FILTER (WHERE s.status = 'active')
		FROM classes c
		LEFT JOIN students s ON s.class = c.name
		GROUP BY c.id, c.name
		ORDER BY c.id
	`)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch classes")
		return
	}
	defer rows.Close()

	classes := make([]classSummary, 0)
	for rows.Next() {
		var c classSummary
		if err := rows.Scan(&c.ID, &c.Name, &c.StudentCount); err != nil {
			writeRowsError(w, "class list", err)
			return
		}
		classes = append(classes, c)
	}
	if err := rows.Err(); err != nil {
		writeRowsError(w, "class list", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(classes)
}

// classStudent is a row in a class roster -- exactly the columns useful for
// an admin reviewing who is currently in a class.
type classStudent struct {
	ID           int    `json:"id"`
	FullName     string `json:"full_name"`
	RegNumber    string `json:"reg_number"`
	Gender       string `json:"gender"`
	Class        string `json:"class"`
	Status       string `json:"status"`
	HasPublished bool   `json:"has_published_results"`
}

// GetClassStudents returns the active students currently in one class --
// never students from any other class.
func (h *ClassManagementHandler) GetClassStudents(w http.ResponseWriter, r *http.Request) {
	classID := mux.Vars(r)["id"]
	if classID == "" {
		writeJSONError(w, http.StatusBadRequest, "Class ID is required")
		return
	}

	var className string
	if err := h.DB.QueryRow("SELECT name FROM classes WHERE id = $1", classID).Scan(&className); err != nil {
		writeJSONError(w, http.StatusNotFound, "Class not found")
		return
	}

	rows, err := h.DB.Query(`
		SELECT s.id, s.full_name, s.reg_number, COALESCE(s.gender, ''), s.class, s.status,
		       EXISTS(SELECT 1 FROM results r WHERE r.student_id = s.id AND r.is_published = TRUE) AS has_published
		FROM students s
		WHERE s.class = $1 AND s.status = 'active'
		ORDER BY s.full_name
	`, className)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch students")
		return
	}
	defer rows.Close()

	students := make([]classStudent, 0)
	for rows.Next() {
		var s classStudent
		if err := rows.Scan(&s.ID, &s.FullName, &s.RegNumber, &s.Gender, &s.Class, &s.Status, &s.HasPublished); err != nil {
			writeRowsError(w, "class roster", err)
			return
		}
		students = append(students, s)
	}
	if err := rows.Err(); err != nil {
		writeRowsError(w, "class roster", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"class":    map[string]interface{}{"id": classID, "name": className},
		"students": students,
	})
}
