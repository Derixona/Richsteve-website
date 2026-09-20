package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"school-backend/middleware"
	"strconv"
	"strings"

	"github.com/gorilla/mux"
)

// FeeStructureHandler lets admin/staff define what is actually due per
// class/session/term/fee type. Students can only ever pay amounts that
// exist here -- they can never type in an arbitrary amount.
type FeeStructureHandler struct {
	DB *sql.DB
}

func NewFeeStructureHandler(db *sql.DB) *FeeStructureHandler {
	return &FeeStructureHandler{DB: db}
}

type feeStructureRow struct {
	ID          int     `json:"id"`
	ClassID     int     `json:"class_id"`
	ClassName   string  `json:"class_name"`
	SessionID   int     `json:"session_id"`
	SessionName string  `json:"session_name"`
	TermID      int     `json:"term_id"`
	TermName    string  `json:"term_name"`
	FeeType     string  `json:"fee_type"`
	Amount      float64 `json:"amount"`
}

// ListFeeStructures returns every configured fee, optionally filtered by
// session/term/class, with human-readable names joined in for display.
func (h *FeeStructureHandler) ListFeeStructures(w http.ResponseWriter, r *http.Request) {
	query := `
		SELECT fs.id, fs.class_id, c.name, fs.session_id, a.name, fs.term_id, t.name, fs.fee_type, fs.amount
		FROM fee_structures fs
		JOIN classes c ON c.id = fs.class_id
		JOIN academic_sessions a ON a.id = fs.session_id
		JOIN terms t ON t.id = fs.term_id
		WHERE 1=1
	`
	var args []interface{}
	argN := 1
	if sessionID := r.URL.Query().Get("session_id"); sessionID != "" {
		query += " AND fs.session_id = $" + strconv.Itoa(argN)
		args = append(args, sessionID)
		argN++
	}
	if termID := r.URL.Query().Get("term_id"); termID != "" {
		query += " AND fs.term_id = $" + strconv.Itoa(argN)
		args = append(args, termID)
		argN++
	}
	if classID := r.URL.Query().Get("class_id"); classID != "" {
		query += " AND fs.class_id = $" + strconv.Itoa(argN)
		args = append(args, classID)
		argN++
	}
	query += " ORDER BY a.id DESC, t.id, c.id"

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch fee structures")
		return
	}
	defer rows.Close()

	fees := make([]feeStructureRow, 0)
	for rows.Next() {
		var f feeStructureRow
		if err := rows.Scan(&f.ID, &f.ClassID, &f.ClassName, &f.SessionID, &f.SessionName, &f.TermID, &f.TermName, &f.FeeType, &f.Amount); err != nil {
			writeRowsError(w, "fee structure", err)
			return
		}
		fees = append(fees, f)
	}
	if err := rows.Err(); err != nil {
		writeRowsError(w, "fee structure", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(fees)
}

// CreateFeeStructure defines a new amount due for a class/session/term/fee type.
func (h *FeeStructureHandler) CreateFeeStructure(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClassID   int     `json:"class_id"`
		SessionID int     `json:"session_id"`
		TermID    int     `json:"term_id"`
		FeeType   string  `json:"fee_type"`
		Amount    float64 `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.ClassID == 0 || req.SessionID == 0 || req.TermID == 0 {
		writeJSONError(w, http.StatusBadRequest, "Class, session, and term are required")
		return
	}
	// Trimmed before the empty check, and before the INSERT. Left untrimmed,
	// "School Fees " and "School Fees" are two different fee types as far as the
	// UNIQUE constraint and every lookup are concerned -- so a trailing space
	// created a second, invisible fee row that no student could ever pay, and
	// the student's own request (which IS trimmed in InitializePayment) would
	// never match the row that was meant for them.
	req.FeeType = strings.TrimSpace(req.FeeType)
	if req.FeeType == "" {
		req.FeeType = "School Fees"
	}
	if req.Amount <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Amount must be greater than 0")
		return
	}

	for _, check := range []struct {
		table string
		id    int
	}{{"classes", req.ClassID}, {"academic_sessions", req.SessionID}, {"terms", req.TermID}} {
		var exists bool
		if err := h.DB.QueryRow("SELECT EXISTS(SELECT 1 FROM "+check.table+" WHERE id = $1)", check.id).Scan(&exists); err != nil || !exists {
			writeJSONError(w, http.StatusBadRequest, "Invalid "+check.table+" reference")
			return
		}
	}

	// The term must belong to the session. The loop above only proves each id
	// exists somewhere, so it happily accepts a term that belongs to a
	// different year -- and the pair does not survive: the student's payment
	// page looks a fee up by (active session, active term of that session), so
	// a row stored as 2026/2027 + a 2025/2026 term can never match. The fee
	// simply never applies, and the school never asks for the money. This is
	// invisible from the admin's side, because the row is listed and looks
	// correct.
	var termBelongsToSession bool
	if err := h.DB.QueryRow(
		"SELECT EXISTS(SELECT 1 FROM terms WHERE id = $1 AND session_id = $2)",
		req.TermID, req.SessionID,
	).Scan(&termBelongsToSession); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to validate the term")
		return
	}
	if !termBelongsToSession {
		writeJSONError(w, http.StatusBadRequest, "The selected term does not belong to the selected session")
		return
	}

	var id int
	if err := h.DB.QueryRow(
		"INSERT INTO fee_structures (class_id, session_id, term_id, fee_type, amount) VALUES ($1, $2, $3, $4, $5) RETURNING id",
		req.ClassID, req.SessionID, req.TermID, req.FeeType, req.Amount,
	).Scan(&id); err != nil {
		if isUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "This fee has already been configured for this class/session/term")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to create fee structure")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{"id": id, "message": "Fee structure created successfully"})
}

// DeleteFeeStructure removes a fee definition (does not affect already-recorded payments).
func (h *FeeStructureHandler) DeleteFeeStructure(w http.ResponseWriter, r *http.Request) {
	// The route is already wrapped in RequireAnyRole("admin"), but we re-check
	// the role from the verified token here too. Defence in depth: a future
	// change to the route wiring can't silently open deletion up to staff or
	// other roles. A fee structure is not tied to any single student's record,
	// so its deletion stays a main-admin-only action.
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can delete a fee structure")
		return
	}
	id := mux.Vars(r)["id"]
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "Fee structure ID is required")
		return
	}
	result, err := h.DB.Exec("DELETE FROM fee_structures WHERE id = $1", id)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to delete fee structure")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		writeJSONError(w, http.StatusNotFound, "Fee structure not found")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": "Fee structure deleted successfully"})
}
