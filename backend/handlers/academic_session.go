package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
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

	// ClassesAvailable reports whether the school has any class to enrol an
	// applicant into. It is the second half of "this school can accept an
	// application right now": registration_open says the intake window is
	// switched on, and this says there is somewhere for the applicant to go.
	//
	// Both are needed, because they can and did disagree. The public form is
	// built from the classes list (see helpers.OfficialClasses and
	// registrationPanelData), so an empty classes table makes every
	// application impossible however the window is set -- and the admin panel
	// said "Open" throughout, which is what turned a broken class list into a
	// silent failure that had to be diagnosed from server logs. It has now
	// happened twice (restored once by migration 021, again by 024), so the
	// admin screen states the precondition instead of assuming it.
	//
	// This is a school-wide fact, not a per-session one, and it is therefore
	// repeated on every row rather than hoisted out of the array: /admin/fees
	// already parses this response as an array of sessions (fees.html:101
	// guards with Array.isArray), so the response stays a bare array and both
	// existing consumers keep working untouched.
	ClassesAvailable bool `json:"classes_available"`
}

// ListSessions returns every academic session with its terms, most recent first.
func (h *AcademicSessionHandler) ListSessions(w http.ResponseWriter, r *http.Request) {
	// Asked once for the whole response: it cannot differ between sessions,
	// and reading it per session would be the same answer at N times the cost.
	//
	// A failure here leaves the field false, which is the direction that makes
	// the admin screen cautious rather than reassuring: the admin is told to
	// check the class list before trusting an "Open" badge. The public page
	// reaches its own verdict from its own read of the same table and is the
	// actual gate; this only stops the panel from asserting something it has
	// not verified.
	var classesAvailable bool
	if err := h.DB.QueryRow("SELECT EXISTS (SELECT 1 FROM classes)").Scan(&classesAvailable); err != nil {
		log.Printf("could not check whether any classes exist, reporting admission as unavailable: %v", err)
	}

	rows, err := h.DB.Query("SELECT id, name, status, registration_open, created_at FROM academic_sessions ORDER BY id DESC")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch sessions")
		return
	}
	defer rows.Close()

	sessions := make([]sessionWithTerms, 0)
	for rows.Next() {
		var s sessionWithTerms
		if err := rows.Scan(&s.ID, &s.Name, &s.Status, &s.RegistrationOpen, &s.CreatedAt); err != nil {
			log.Printf("Error scanning session: %v", err)
			continue
		}
		s.Terms = make([]models.Term, 0)
		s.ClassesAvailable = classesAvailable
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
	hasSession := h.DB.QueryRow("SELECT id, name, status, registration_open, created_at FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1").
		Scan(&session.ID, &session.Name, &session.Status, &session.RegistrationOpen, &session.CreatedAt) == nil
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

// SetRegistration opens or closes PUBLIC STUDENT REGISTRATION for a session.
//
// This is deliberately separate from ActivateSession. "The school is in this
// academic session" and "the school is accepting new student applications"
// are different facts: a session stays active all year, while the intake
// window opens and closes within it. Keeping them in one control made the
// ordinary state -- session active, intake finished -- impossible to express.
//
// Only admins reach this: main.go registers it behind RequireRole("admin"),
// matching every other academic-session mutation. Admin staff can READ the
// session list but cannot change any of it, which is the existing model.
func (h *AcademicSessionHandler) SetRegistration(w http.ResponseWriter, r *http.Request) {
	rawID := strings.TrimSpace(mux.Vars(r)["id"])
	id, err := strconv.Atoi(rawID)
	if rawID == "" || err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid session ID")
		return
	}

	// A pointer, so a body of `{}` or a misspelled key is rejected rather than
	// silently read as `false` and closing registration by accident. The
	// dangerous direction here is an unintended CLOSE.
	var req struct {
		Open *bool `json:"open"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Open == nil {
		writeJSONError(w, http.StatusBadRequest, `"open" must be true or false`)
		return
	}

	// One statement, so there is no gap between confirming a session is active
	// and opening its registration.
	//
	// Closing is permitted whatever the session's status: closed is the safe
	// state, and an admin who cannot close a window would be stuck with it.
	// Opening is permitted ONLY for the active session, because that is the
	// session an applicant is actually enrolled into (see
	// helpers.RegistrationWindow and handlers/registration.go). Opening any
	// other would advertise an intake the registration handler would not
	// honour -- it always enrols into the active session.
	//
	// Opening also requires that the school has at least one class, for the
	// same reason: the public form is built from the classes list, so with an
	// empty classes table "registration open" stores a flag that refuses every
	// applicant. That is the bug this precondition exists to stop -- the admin
	// switched admission on, the panel confirmed "Open", and the public page
	// told parents registration was unavailable. Folding it into the same
	// UPDATE keeps the property that the check and the write cannot disagree.
	var updatedID int
	err = h.DB.QueryRow(`
		UPDATE academic_sessions
		SET registration_open = $1
		WHERE id = $2
		  AND ($1 = FALSE OR (status = 'active' AND EXISTS (SELECT 1 FROM classes)))
		RETURNING id
	`, *req.Open, id).Scan(&updatedID)

	if errors.Is(err, sql.ErrNoRows) {
		// No row updated: no such session, an attempt to open one that is not
		// active, or an attempt to open admission at a school with no classes.
		// Those need different words, so the lookup runs only on this path and
		// the happy case stays a single round trip. It reads both facts in one
		// query because either can be the reason.
		var status string
		var classesExist bool
		if lookupErr := h.DB.QueryRow(
			"SELECT status, EXISTS (SELECT 1 FROM classes) FROM academic_sessions WHERE id = $1", id,
		).Scan(&status, &classesExist); lookupErr != nil {
			writeJSONError(w, http.StatusNotFound, "Session not found")
			return
		}
		if status == "active" && !classesExist {
			writeJSONError(w, http.StatusConflict,
				"The school has no classes set up, so the public application form would refuse every "+
					"applicant. Add the school's classes on the Class Management page, then open admission.")
			return
		}
		writeJSONError(w, http.StatusConflict,
			"Registration can only be opened for the active session, because that is the "+
				"session applicants are enrolled into. Make this session the current one first.")
		return
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to update registration availability")
		return
	}

	message := "Student registration closed."
	if *req.Open {
		message = "Student registration opened."
	}
	log.Printf("admin %s student registration for session %d", map[bool]string{true: "opened", false: "closed"}[*req.Open], id)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":           message,
		"registration_open": *req.Open,
	})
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
