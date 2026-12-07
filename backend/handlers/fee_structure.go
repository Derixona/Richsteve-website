package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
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
	IsActive    bool    `json:"is_active"`
}

// ListFeeStructures returns every configured fee, optionally filtered by
// session/term/class, with human-readable names joined in for display.
func (h *FeeStructureHandler) ListFeeStructures(w http.ResponseWriter, r *http.Request) {
	m040 := isMigration040Applied(h.DB)
	isActiveCol := "TRUE"
	if m040 {
		isActiveCol = "fs.is_active"
	}
	query := fmt.Sprintf(`
		SELECT fs.id, fs.class_id, c.name, fs.session_id, a.name, fs.term_id, t.name, fs.fee_type, fs.amount, %s
		FROM fee_structures fs
		JOIN classes c ON c.id = fs.class_id
		JOIN academic_sessions a ON a.id = fs.session_id
		JOIN terms t ON t.id = fs.term_id
		WHERE 1=1
	`, isActiveCol)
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
	if m040 && strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("active_only")), "true") {
		query += " AND fs.is_active = TRUE"
	}
	query += " ORDER BY a.id DESC, t.id, c.id, fs.id"

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch fee structures")
		return
	}
	defer rows.Close()

	fees := make([]feeStructureRow, 0)
	for rows.Next() {
		var f feeStructureRow
		if err := rows.Scan(&f.ID, &f.ClassID, &f.ClassName, &f.SessionID, &f.SessionName, &f.TermID, &f.TermName, &f.FeeType, &f.Amount, &f.IsActive); err != nil {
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
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can create a fee structure")
		return
	}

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
	if strings.TrimSpace(req.FeeType) == "" {
		req.FeeType = "School Fees"
	} else {
		normalizedFeeType, err := helpers.NormalizeFeeType(req.FeeType)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		req.FeeType = normalizedFeeType
	}
	if math.IsNaN(req.Amount) || math.IsInf(req.Amount, 0) || req.Amount <= 0 || helpers.NairaToKobo(req.Amount) <= 0 {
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

	if isMigration040Applied(h.DB) {
		var dupExists bool
		if err := h.DB.QueryRow(`
			SELECT EXISTS (
				SELECT 1
				FROM fee_structures
				WHERE class_id = $1
				  AND session_id = $2
				  AND term_id = $3
				  AND LOWER(BTRIM(fee_type)) = $4
				  AND is_active = TRUE
			)
		`, req.ClassID, req.SessionID, req.TermID, helpers.FeeTypeScopeKey(req.FeeType)).Scan(&dupExists); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to validate fee structure uniqueness")
			return
		}
		if dupExists {
			writeJSONError(w, http.StatusConflict, "An active fee with this normalized fee type has already been configured for this class/session/term")
			return
		}
	}

	var id int
	if err := h.DB.QueryRow(
		"INSERT INTO fee_structures (class_id, session_id, term_id, fee_type, amount) VALUES ($1, $2, $3, $4, $5) RETURNING id",
		req.ClassID, req.SessionID, req.TermID, req.FeeType, req.Amount,
	).Scan(&id); err != nil {
		if isUniqueViolation(err) || isPgUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "This fee has already been configured for this class/session/term")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to create fee structure")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":        id,
		"fee_type":  req.FeeType,
		"amount":    req.Amount,
		"is_active": true,
		"message":   "Fee structure created successfully",
	})
}

// UpdateFeeStructure safely updates a fee structure's amount, normalized fee_type,
// or active flag while enforcing Tier 3 -> Tier 4 lock ordering, active initialization
// protection, Category C protection, and per-student cumulative allocated principal bounds.
func (h *FeeStructureHandler) UpdateFeeStructure(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can update a fee structure")
		return
	}

	idStr := strings.TrimSpace(mux.Vars(r)["id"])
	feeID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || feeID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Valid fee structure ID is required")
		return
	}

	var req struct {
		FeeType  *string  `json:"fee_type"`
		Amount   *float64 `json:"amount"`
		IsActive *bool    `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.FeeType == nil && req.Amount == nil && req.IsActive == nil {
		writeJSONError(w, http.StatusBadRequest, "At least one of fee_type, amount, or is_active is required")
		return
	}

	var normalizedFeeType string
	if req.FeeType != nil {
		normalizedFeeType, err = helpers.NormalizeFeeType(*req.FeeType)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if req.Amount != nil {
		if math.IsNaN(*req.Amount) || math.IsInf(*req.Amount, 0) || *req.Amount <= 0 || helpers.NairaToKobo(*req.Amount) <= 0 {
			writeJSONError(w, http.StatusBadRequest, "Amount must be greater than 0")
			return
		}
	}

	if !isMigration040Applied(h.DB) {
		writeJSONError(w, http.StatusConflict, "Fee structure updates require Migration 040")
		return
	}

	ctx := r.Context()
	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to update fee structure")
		return
	}
	defer tx.Rollback()

	// Tier 3: Lock target fee_structures row FOR UPDATE OF fs.
	var (
		classID       int64
		className     string
		sessionID     int64
		termID        int64
		curFeeType    string
		curAmount     float64
		curAmountKobo int64
		curIsActive   bool
	)
	if err := tx.QueryRowContext(ctx, `
		SELECT fs.class_id, c.name, fs.session_id, fs.term_id, fs.fee_type,
		       fs.amount, ROUND(fs.amount * 100)::BIGINT, fs.is_active
		FROM fee_structures fs
		JOIN classes c ON c.id = fs.class_id
		WHERE fs.id = $1
		FOR UPDATE OF fs
	`, feeID).Scan(&classID, &className, &sessionID, &termID, &curFeeType, &curAmount, &curAmountKobo, &curIsActive); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Fee structure not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to load fee structure")
		return
	}

	newFeeType := curFeeType
	if req.FeeType != nil {
		newFeeType = normalizedFeeType
	} else {
		trimmed, normErr := helpers.NormalizeFeeType(curFeeType)
		if normErr != nil {
			writeJSONError(w, http.StatusConflict, "Existing fee structure fee_type fails ASCII normalization")
			return
		}
		newFeeType = trimmed
	}
	newAmount := curAmount
	newAmountKobo := curAmountKobo
	if req.Amount != nil {
		newAmount = *req.Amount
		newAmountKobo = helpers.NairaToKobo(*req.Amount)
	}
	newIsActive := curIsActive
	if req.IsActive != nil {
		newIsActive = *req.IsActive
	}

	curScopeKey := helpers.FeeTypeScopeKey(curFeeType)
	newScopeKey := helpers.FeeTypeScopeKey(newFeeType)

	// Check normalized active uniqueness if reactivating or changing fee_type scope key.
	if newIsActive && (!curIsActive || newScopeKey != curScopeKey) {
		var conflictExists bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM fee_structures
				WHERE id <> $1
				  AND class_id = $2
				  AND session_id = $3
				  AND term_id = $4
				  AND LOWER(BTRIM(fee_type)) = $5
				  AND is_active = TRUE
			)
		`, feeID, classID, sessionID, termID, newScopeKey).Scan(&conflictExists); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to check fee structure uniqueness")
			return
		}
		if conflictExists {
			writeJSONError(w, http.StatusConflict, "Another active fee structure already exists for this class, session, term, and fee type")
			return
		}
	}

	// Tier 4: Lock matching payments p in deterministic ascending ID order (no outer join).
	rows, err := tx.QueryContext(ctx, `
		SELECT p.id, p.student_id, p.payment_status, COALESCE(p.approval_status, ''),
		       COALESCE(p.init_state, ''),
		       (p.init_lease_expires_at IS NOT NULL AND p.init_lease_expires_at > NOW()) AS lease_active,
		       COALESCE(p.allocated_principal_kobo, 0),
		       COALESCE(p.principal_allocation_status, 'unallocated')
		FROM payments p
		JOIN students s ON s.id = p.student_id
		WHERE p.academic_session_id = $1
		  AND p.term_id = $2
		  AND LOWER(BTRIM(p.fee_type)) = $3
		  AND (s.class = $4 OR p.student_class = $4)
		ORDER BY p.id ASC
		FOR UPDATE OF p
	`, sessionID, termID, curScopeKey, className)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to lock related payments")
		return
	}

	totalPayments := 0
	studentTotals := make(map[int64]int64)
	var maxStudentTotal int64
	for rows.Next() {
		var (
			pid         int64
			sid         int64
			payStatus   string
			appStatus   string
			initState   string
			leaseActive bool
			allocKobo   int64
			allocStatus string
		)
		if scanErr := rows.Scan(&pid, &sid, &payStatus, &appStatus, &initState, &leaseActive, &allocKobo, &allocStatus); scanErr != nil {
			rows.Close()
			writeJSONError(w, http.StatusInternalServerError, "Failed to read related payments")
			return
		}
		totalPayments++

		if initState == models.PaymentInitInitializing && leaseActive {
			rows.Close()
			writeJSONError(w, http.StatusConflict, "Cannot update fee structure while a payment initialization is in progress")
			return
		}

		if newAmountKobo < curAmountKobo {
			if payStatus == models.PaymentStatusSuccess && appStatus == models.PaymentApprovalApproved {
				if allocStatus == models.PrincipalAllocManualReconciliationReq {
					rows.Close()
					writeJSONError(w, http.StatusConflict, "Cannot reduce fee structure while approved historical payments require manual principal reconciliation")
					return
				}
				nextTotal, addErr := helpers.SafeAddInt64(studentTotals[sid], allocKobo)
				if addErr != nil {
					rows.Close()
					writeJSONError(w, http.StatusConflict, "Student allocated principal sum overflow")
					return
				}
				studentTotals[sid] = nextTotal
				if nextTotal > maxStudentTotal {
					maxStudentTotal = nextTotal
				}
			}
		}
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		rows.Close()
		writeJSONError(w, http.StatusInternalServerError, "Failed to inspect related payments")
		return
	}
	rows.Close()

	if newScopeKey != curScopeKey && totalPayments > 0 {
		writeJSONError(w, http.StatusConflict, "Cannot change fee_type while payments reference this fee structure; archive it and create a new fee structure instead")
		return
	}

	if newAmountKobo < curAmountKobo && newAmountKobo < maxStudentTotal {
		writeJSONError(w, http.StatusConflict, fmt.Sprintf(
			"Cannot reduce fee amount (%d kobo) below the maximum cumulative principal already allocated to a student (%d kobo)",
			newAmountKobo, maxStudentTotal,
		))
		return
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE fee_structures
		SET fee_type = $2,
		    amount = $3,
		    is_active = $4
		WHERE id = $1
	`, feeID, newFeeType, newAmount, newIsActive); err != nil {
		if isUniqueViolation(err) || isPgUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "An active fee structure with this normalized fee type already exists")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to update fee structure")
		return
	}

	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to commit fee structure update")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":                feeID,
		"fee_type":          newFeeType,
		"amount":            newAmount,
		"is_active":         newIsActive,
		"max_student_kobo":  maxStudentTotal,
		"message":           "Fee structure updated successfully",
	})
}

// ArchiveFeeStructure soft-archives a fee structure (is_active = FALSE) so
// historical payment references remain valid while preventing new payments.
func (h *FeeStructureHandler) ArchiveFeeStructure(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can archive a fee structure")
		return
	}
	if !isMigration040Applied(h.DB) {
		writeJSONError(w, http.StatusConflict, "Fee structure archival requires Migration 040")
		return
	}

	idStr := strings.TrimSpace(mux.Vars(r)["id"])
	feeID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || feeID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Valid fee structure ID is required")
		return
	}

	ctx := r.Context()
	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to archive fee structure")
		return
	}
	defer tx.Rollback()

	var curActive bool
	if err := tx.QueryRowContext(ctx, `SELECT is_active FROM fee_structures WHERE id = $1 FOR UPDATE`, feeID).Scan(&curActive); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "Fee structure not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to archive fee structure")
		return
	}

	if curActive {
		if _, err := tx.ExecContext(ctx, `UPDATE fee_structures SET is_active = FALSE WHERE id = $1`, feeID); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to archive fee structure")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to commit fee structure archival")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":        feeID,
		"is_active": false,
		"message":   "Fee structure archived successfully",
	})
}

// DeleteFeeStructure removes a fee definition when zero payments reference it.
// Under Migration 040, any referencing payment in any state blocks deletion (409)
// so historical references remain intact; use ArchiveFeeStructure instead.
func (h *FeeStructureHandler) DeleteFeeStructure(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only the main admin can delete a fee structure")
		return
	}
	id := strings.TrimSpace(mux.Vars(r)["id"])
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "Fee structure ID is required")
		return
	}

	if isMigration040Applied(h.DB) {
		feeID, err := strconv.ParseInt(id, 10, 64)
		if err != nil || feeID <= 0 {
			writeJSONError(w, http.StatusBadRequest, "Valid fee structure ID is required")
			return
		}
		ctx := r.Context()
		tx, err := h.DB.BeginTx(ctx, nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to delete fee structure")
			return
		}
		defer tx.Rollback()

		// Tier 3: Lock fee_structure FOR UPDATE OF fs.
		var (
			className string
			sessionID int64
			termID    int64
			feeType   string
		)
		if err := tx.QueryRowContext(ctx, `
			SELECT c.name, fs.session_id, fs.term_id, fs.fee_type
			FROM fee_structures fs
			JOIN classes c ON c.id = fs.class_id
			WHERE fs.id = $1
			FOR UPDATE OF fs
		`, feeID).Scan(&className, &sessionID, &termID, &feeType); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeJSONError(w, http.StatusNotFound, "Fee structure not found")
				return
			}
			writeJSONError(w, http.StatusInternalServerError, "Failed to load fee structure")
			return
		}

		// Tier 4: Lock any matching payments p regardless of payment_status/approval_status/init_state.
		rows, err := tx.QueryContext(ctx, `
			SELECT p.id
			FROM payments p
			LEFT JOIN students s ON s.id = p.student_id
			WHERE p.academic_session_id = $1
			  AND p.term_id = $2
			  AND LOWER(BTRIM(p.fee_type)) = $3
			  AND (COALESCE(s.class, '') = $4 OR COALESCE(p.student_class, '') = $4)
			ORDER BY p.id ASC
			FOR UPDATE OF p
		`, sessionID, termID, helpers.FeeTypeScopeKey(feeType), className)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to check referencing payments")
			return
		}
		hasAnyPayment := rows.Next()
		rowsErr := rows.Err()
		rows.Close()
		if rowsErr != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to inspect referencing payments")
			return
		}
		if hasAnyPayment {
			writeJSONError(w, http.StatusConflict, "Cannot delete a fee structure referenced by existing payments; archive it instead.")
			return
		}

		res, err := tx.ExecContext(ctx, `DELETE FROM fee_structures WHERE id = $1`, feeID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to delete fee structure")
			return
		}
		if affected, affErr := res.RowsAffected(); affErr != nil || affected == 0 {
			writeJSONError(w, http.StatusNotFound, "Fee structure not found")
			return
		}
		if err := tx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to commit fee structure deletion")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"message": "Fee structure deleted successfully"})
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
