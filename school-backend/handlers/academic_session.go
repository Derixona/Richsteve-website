package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"school-backend/models"
	"strconv"
	"strings"

	"github.com/gorilla/mux"
)

// AcademicSessionHandler manages academic sessions and terms centrally, so
// the school never has to re-type "2026/2027" into every registration or
// result-entry form. Only one session (and, within it, only one term) is
// ever "active" at a time -- that is what registration, result entry, and
// payments automatically use.
type AcademicSessionHandler struct {
	DB *sql.DB
}

func NewAcademicSessionHandler(db *sql.DB) *AcademicSessionHandler {
	return &AcademicSessionHandler{DB: db}
}

// sessionWithTerms is the shape returned by ListSessions -- each session
// nested with its terms so the admin UI can render the whole structure in
// one request.
type sessionWithTerms struct {
	models.AcademicSession
	Terms []models.Term `json:"terms"`
}

// ListSessions returns every academic session with its terms, most recent first.
func (h *AcademicSessionHandler) ListSessions(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query("SELECT id, name, status, created_at FROM academic_sessions ORDER BY id DESC")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch sessions")
		return
	}
	defer rows.Close()

	sessions := make([]sessionWithTerms, 0)
	for rows.Next() {
		var s sessionWithTerms
		if err := rows.Scan(&s.ID, &s.Name, &s.Status, &s.CreatedAt); err != nil {
			log.Printf("Error scanning session: %v", err)
			continue
		}
		s.Terms = make([]models.Term, 0)
		sessions = append(sessions, s)
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to read sessions")
		return
	}

	// Fill in terms for each session.
	for i := range sessions {
		termRows, err := h.DB.Query("SELECT id, name, session_id, status, created_at FROM terms WHERE session_id = $1 ORDER BY id", sessions[i].ID)
		if err != nil {
			continue
		}
		for termRows.Next() {
			var t models.Term
			if err := termRows.Scan(&t.ID, &t.Name, &t.SessionID, &t.Status, &t.CreatedAt); err == nil {
				sessions[i].Terms = append(sessions[i].Terms, t)
			}
		}
		termRows.Close()
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(sessions)
}

// CurrentAcademic returns the school's current active session and term (if
// any have been configured yet). Used by dashboards and forms that need to
// display, but never type in, the active session/term.
func (h *AcademicSessionHandler) CurrentAcademic(w http.ResponseWriter, r *http.Request) {
	var session models.AcademicSession
	var term models.Term
	hasSession := h.DB.QueryRow("SELECT id, name, status, created_at FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1").
		Scan(&session.ID, &session.Name, &session.Status, &session.CreatedAt) == nil
	hasTerm := false
	if hasSession {
		hasTerm = h.DB.QueryRow("SELECT id, name, session_id, status, created_at FROM terms WHERE session_id = $1 AND status = 'active' ORDER BY id DESC LIMIT 1", session.ID).
			Scan(&term.ID, &term.Name, &term.SessionID, &term.Status, &term.CreatedAt) == nil
	}

	resp := map[string]interface{}{"session": nil, "term": nil}
	if hasSession {
		resp["session"] = session
	}
	if hasTerm {
		resp["term"] = term
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(resp)
}

// CreateSession creates a new academic session (e.g. "2027/2028"). New
// sessions start inactive; the admin must explicitly activate one.
func (h *AcademicSessionHandler) CreateSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeJSONError(w, http.StatusBadRequest, "Session name is required")
		return
	}

	var id int
	if err := h.DB.QueryRow("INSERT INTO academic_sessions (name, status) VALUES ($1, 'inactive') RETURNING id", req.Name).Scan(&id); err != nil {
		if isUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "A session with this name already exists")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to create session")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{"id": id, "name": req.Name, "status": "inactive"})
}

// ActivateSession makes the given session the school's one active session,
// deactivating every other session.
func (h *AcademicSessionHandler) ActivateSession(w http.ResponseWriter, r *http.Request) {
	sessionID := mux.Vars(r)["id"]
	if sessionID == "" {
		writeJSONError(w, http.StatusBadRequest, "Session ID is required")
		return
	}

	tx, err := h.DB.Begin()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Database error")
		return
	}
	defer tx.Rollback()

	if _, err := tx.Exec("UPDATE academic_sessions SET status = 'inactive' WHERE status = 'active'"); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to deactivate current session")
		return
	}
	result, err := tx.Exec("UPDATE academic_sessions SET status = 'active' WHERE id = $1", sessionID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to activate session")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		writeJSONError(w, http.StatusNotFound, "Session not found")
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to activate session")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": "Session activated successfully"})
}

// CloseSession archives a session so it can no longer be selected for new
// registrations or result entry, without deleting its historical data.
func (h *AcademicSessionHandler) CloseSession(w http.ResponseWriter, r *http.Request) {
	sessionID := mux.Vars(r)["id"]
	if sessionID == "" {
		writeJSONError(w, http.StatusBadRequest, "Session ID is required")
		return
	}
	result, err := h.DB.Exec("UPDATE academic_sessions SET status = 'inactive' WHERE id = $1", sessionID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to close session")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		writeJSONError(w, http.StatusNotFound, "Session not found")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": "Session closed successfully"})
}

// CreateTerm creates a new term (e.g. "First Term") under a session.
func (h *AcademicSessionHandler) CreateTerm(w http.ResponseWriter, r *http.Request) {
	sessionID := mux.Vars(r)["id"]
	if sessionID == "" {
		writeJSONError(w, http.StatusBadRequest, "Session ID is required")
		return
	}
	sessionIDInt, err := strconv.Atoi(sessionID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid session ID")
		return
	}

	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeJSONError(w, http.StatusBadRequest, "Term name is required")
		return
	}

	var id int
	if err := h.DB.QueryRow("INSERT INTO terms (name, session_id, status) VALUES ($1, $2, 'draft') RETURNING id", req.Name, sessionIDInt).Scan(&id); err != nil {
		if isUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "This term already exists for the session")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to create term")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{"id": id, "name": req.Name, "session_id": sessionIDInt, "status": "draft"})
}

// ActivateTerm makes the given term the active one for its session,
// deactivating (closing) every other term within the same session.
func (h *AcademicSessionHandler) ActivateTerm(w http.ResponseWriter, r *http.Request) {
	termID := mux.Vars(r)["id"]
	if termID == "" {
		writeJSONError(w, http.StatusBadRequest, "Term ID is required")
		return
	}

	var sessionID int
	if err := h.DB.QueryRow("SELECT session_id FROM terms WHERE id = $1", termID).Scan(&sessionID); err != nil {
		writeJSONError(w, http.StatusNotFound, "Term not found")
		return
	}

	tx, err := h.DB.Begin()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Database error")
		return
	}
	defer tx.Rollback()

	if _, err := tx.Exec("UPDATE terms SET status = 'closed' WHERE session_id = $1 AND status = 'active'", sessionID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to close current term")
		return
	}
	if _, err := tx.Exec("UPDATE terms SET status = 'active' WHERE id = $1", termID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to activate term")
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to activate term")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": "Term activated successfully"})
}

// ensure the middleware import is used even if a future edit removes the
// only call site above (keeps this file self-contained if handlers move).
