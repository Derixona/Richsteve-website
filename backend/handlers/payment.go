package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"school-backend/config"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"school-backend/services"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/mux"
)

// paystackClient is the slice of the Paystack API this package uses.
//
// It is an interface rather than *services.PaystackService so the payment
// reconciliation path -- the part that decides whether the school actually got
// paid -- can be driven by a test without a live Paystack account or the
// network. The concrete service satisfies it as-is, so main.go is unchanged.
type paystackClient interface {
	InitializeTransaction(email string, amountKobo int64, reference string, callbackURL string, metadata map[string]interface{}) (authorizationURL string, accessCode string, err error)
	InitializeSplitTransaction(email string, amountKobo int64, reference string, callbackURL string, subaccount string, transactionChargeKobo int64, bearer string, metadata map[string]interface{}) (authorizationURL string, accessCode string, err error)
	VerifyTransaction(reference string) (status string, amountKobo int64, currency string, rawResponse string, err error)
}

type PaymentHandler struct {
	DB *sql.DB
	// PaystackService talks to the Paystack Transactions API for
	// InitializePayment/VerifyPayment/PaystackWebhook. It may be nil if
	// Paystack has not been wired up (e.g. in older deployments/tests), in
	// which case those endpoints fail cleanly with a clear "not configured"
	// error instead of panicking.
	PaystackService paystackClient
	// Optional per-handler lock set (falls back to package-level paymentInitLocks
	// when nil). Distinct handlers with isolated scopeLockSets allow tests to
	// simulate independent backend instances sharing one PostgreSQL database.
	initLocks *scopeLockSet
}

func (h *PaymentHandler) lockSet() *scopeLockSet {
	if h.initLocks != nil {
		return h.initLocks
	}
	return paymentInitLocks
}

// paymentRefSeq distinguishes two payment references minted in the same clock
// tick. The last segment of a reference used to be time.Now().UnixNano() alone,
// which is not unique: the wall clock can return the same nanosecond value for
// two calls that follow each other closely (Windows in particular advances it
// in coarser steps than a nanosecond), so two Pay Now attempts could be written
// under one reference -- and Paystack refuses a reference it has already been
// given. The counter is monotonic within the process, and pairing it with the
// clock keeps references distinct across restarts too. Nothing parses the
// reference; a webhook decides ownership by looking the string up in the
// payments table (see payment_webhook.go), so the shape is free to carry it.
var paymentRefSeq atomic.Uint64

func newPaymentReference(studentDBID int) string {
	return fmt.Sprintf("RCCU-%d-%d-%d", studentDBID, time.Now().UnixNano(), paymentRefSeq.Add(1))
}

// marshalPaymentSnapshot is the serialization seam for payment calculation snapshots.
var marshalPaymentSnapshot = func(r *services.PaymentCalculationResult) (string, error) {
	return r.MarshalSnapshot()
}

type scopeLockSet struct {
	mu     sync.Mutex
	active map[string]struct{}
}

func newScopeLockSet() *scopeLockSet {
	return &scopeLockSet{active: make(map[string]struct{})}
}

// tryAcquire takes an exclusive in-flight guard for a single (student, session, term, fee_type)
// initialization scope without blocking unrelated students or fee types.
func (s *scopeLockSet) tryAcquire(key string) (release func(), ok bool) {
	s.mu.Lock()
	if _, exists := s.active[key]; exists {
		s.mu.Unlock()
		return nil, false
	}
	s.active[key] = struct{}{}
	s.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.active, key)
			s.mu.Unlock()
		})
	}, true
}

var paymentInitLocks = newScopeLockSet()

// ---------------------------------------------------------------------------
// SCHOOL PAYMENT CHARGE
// ---------------------------------------------------------------------------

// SCHOOL PAYMENT CHARGE
// Increase this value here when the school wants to increase
// the customer-facing payment charge.
// This is separate from Paystack's own processing fee.
//
// WHAT THIS IS. The percentage the school adds on top of an outstanding fee
// when a family pays online. It is the school's own charge, and the school
// keeps it. It is NOT Paystack's processing fee: Paystack deducts its own fee
// from what it settles to the school under the school's agreement with
// Paystack, and nothing in this file models, adds or predicts that.
//
// CURRENT VALUE: 0 -- the school does not charge one today. Zero is therefore
// the behaviour this application already had before this constant existed: a
// family is asked for exactly the outstanding fee. It is written as a named,
// documented constant rather than left implicit so that introducing a charge,
// or changing one, is an edit to this one line and nothing else.
//
// HOW IT IS APPLIED. Once this is non-zero the charge is computed on the
// SERVER, added exactly once, stored on the payment row as the amount the
// family is paying, and included in the single amount sent to Paystack. The
// browser is never asked for it, never computes it, and never sends it -- see
// InitializePayment, which ignores any amount in the request body.
//
// RAISING IT. Set it to the percentage the school wants, e.g. 2.5 for two and
// a half percent. It applies to payments initialized after the change; rows
// already written keep the amount they were created with.
const PaymentChargePercent = 0.0

// chargeOn returns the school's charge on a base amount, for a given percentage.
//
// The percentage is a parameter rather than read straight from the constant so
// that the arithmetic can be tested against values other than the one currently
// configured -- otherwise "raising the charge changes the amount correctly"
// could only ever be checked by editing the constant and rebuilding.
func chargeOn(base, percent float64) float64 {
	if percent <= 0 || base <= 0 {
		return 0
	}
	return services.RoundToTwoDecimals(base * percent / 100)
}

// payableTotal is what the family is actually asked to pay: the outstanding fee
// plus the school's charge. This is the ONE place the two are combined, and it
// is computed from the database's own figure for what is owed -- never from
// anything the browser supplied.
func payableTotal(base, percent float64) float64 {
	return services.RoundToTwoDecimals(base + chargeOn(base, percent))
}

func (h *PaymentHandler) GetAllPayment(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || strings.TrimSpace(userID) == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	role, _ := middleware.RoleFromContext(r)
	// payment_status and approval_status are selected because without them this
	// endpoint cannot answer the only question a payment list is asked: does this
	// payment count? The caller is left with payment_succeed -- what Paystack
	// reported -- and no way to tell a payment the school has accepted from one
	// still waiting for the office, so the student payment history page read a
	// settled-but-unapproved payment as "Successful" and added it to Total Paid.
	//
	// See migration 022: payment_status is the gateway's answer, approval_status
	// is the school's, and only success + approved is money received.
	query := "SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, payment_status, approval_status, approved_by, approved_at FROM payments"
	var args []interface{}
	switch role {
	case "admin", "staff":
		// Admins and staff can see every payment.
	case "parent":
		query += " WHERE student_id IN (SELECT student_id FROM parent_children WHERE parent_id = $1 AND verification_status = 'verified')"
		args = append(args, userID)
	default:
		// Students (and any other role) may only see their own payments.
		query += " WHERE student_id = $1"
		args = append(args, userID)
	}
	rows, err := h.DB.Query(query, args...)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Payment details not found")
		return
	}
	defer rows.Close()
	payments := make([]models.Payment, 0)
	for rows.Next() {
		var payment models.Payment
		if err := rows.Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.PaymentStatus, &payment.ApprovalStatus, &payment.ApprovedBy, &payment.ApprovedAt); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Unable to scan payment")
			return
		}
		payments = append(payments, payment)
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Unable to read payment")
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(payments)
}

func (h *PaymentHandler) GetPayment(w http.ResponseWriter, r *http.Request) {
	studentID := mux.Vars(r)["id"]
	if studentID == "" {
		studentID = r.URL.Query().Get("id")
	}
	if studentID == "" {
		http.Error(w, "Payment ID is required", http.StatusBadRequest)
		return
	}
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || strings.TrimSpace(userID) == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	// Selected for the same reason as GetAllPayment above: a single payment
	// returned without payment_status and approval_status marshals both as "",
	// which reads as "this payment has no state" rather than "this endpoint did
	// not fetch it".
	var payment models.Payment
	if err := h.DB.QueryRow("SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, payment_status, approval_status, COALESCE(approved_by, ''), approved_at FROM payments WHERE id = $1", studentID).Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.PaymentStatus, &payment.ApprovalStatus, &payment.ApprovedBy, &payment.ApprovedAt); err != nil {
		http.Error(w, "Payment details not found", http.StatusNotFound)
		return
	}

	if !canAccessStudent(h.DB, r, strconv.Itoa(payment.StudentID)) {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}

	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(&payment)
}

var migration038Active atomic.Bool

// InitMigration038Check verifies on startup that Migration 038 is recorded in
// the exact ledger version and that every schema object this release depends on
// is present. It is read-only and never runs migrations or DDL.
func InitMigration038Check(db *sql.DB) error {
	SetMigration038Active(false)
	if db == nil {
		return errors.New("migration 038 compatibility check failed: database handle is nil")
	}
	if err := verifyMigration038Schema(db); err != nil {
		return fmt.Errorf("migration 038 compatibility check failed: %w", err)
	}
	SetMigration038Active(true)
	return nil
}

// SetMigration038Active allows tests to explicitly enable or disable migration 038 behavior.
func SetMigration038Active(active bool) {
	migration038Active.Store(active)
}

func isMigration038Applied(db *sql.DB) bool {
	return migration038Active.Load()
}

var migration039Active atomic.Bool

// InitMigration039Check verifies on startup that Migration 039 is recorded in
// the exact ledger version and that every schema object this release depends on
// is present. It is read-only and never runs migrations or DDL.
func InitMigration039Check(db *sql.DB) error {
	SetMigration039Active(false)
	if db == nil {
		return errors.New("migration 039 compatibility check failed: database handle is nil")
	}
	if err := verifyMigration039Schema(db); err != nil {
		return fmt.Errorf("migration 039 compatibility check failed: %w", err)
	}
	SetMigration039Active(true)
	return nil
}

// SetMigration039Active allows tests to explicitly enable or disable migration 039 behavior.
func SetMigration039Active(active bool) {
	migration039Active.Store(active)
}

func isMigration039Applied(db *sql.DB) bool {
	return migration039Active.Load()
}

const (
	paymentInitLeaseDuration       = 45 * time.Second
	paymentVerifyClaimDuration     = 35 * time.Second
	maxPaymentIdempotencyKeyLength = 128
)

// outstandingFee describes one fee the student may need to pay -- what is
// due, what has already been paid successfully, and what remains.
type outstandingFee struct {
	FeeType          string                          `json:"fee_type"`
	AmountDue        float64                         `json:"amount_due"`
	AmountPaid       float64                         `json:"amount_paid"`
	Outstanding      float64                         `json:"outstanding"`
	SessionID        int                             `json:"academic_session_id"`
	TermID           int                             `json:"term_id"`
	PendingApproval  float64                         `json:"pending_approval"`
	TotalCharges     float64                         `json:"total_charges,omitempty"`
	GrossPayable     float64                         `json:"gross_payable,omitempty"`
	ChargesBreakdown []services.CalculatedChargeItem `json:"charges_breakdown,omitempty"`
	CanProceedOnline bool                            `json:"can_proceed_online"`
	RejectionReason  string                          `json:"rejection_reason,omitempty"`
}

// GetOutstandingFees returns the fee(s) due for the logged-in student's
// current class, for the school's current active academic session/term,
// along with how much of each has already been paid successfully. Fees
// come ONLY from the school-defined fee_structures table -- a student can
// never invent their own amount to pay.
func (h *PaymentHandler) GetOutstandingFees(w http.ResponseWriter, r *http.Request) {
	studentID, ok := middleware.UserIDFromContext(r)
	if !ok || strings.TrimSpace(studentID) == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var studentDBID int
	var studentClass string
	if err := h.DB.QueryRow("SELECT id, class FROM students WHERE id = $1 AND status = 'active'", studentID).Scan(&studentDBID, &studentClass); err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}

	sessionID, sessionName, err := helpers.ActiveAcademicSession(h.DB)
	if err != nil {
		writeAcademicLookupError(w, err, "initialize payment: active session lookup")
		return
	}
	termID, termName, err := helpers.ActiveTerm(h.DB, sessionID)
	if err != nil {
		writeAcademicLookupError(w, err, "initialize payment: active term lookup")
		return
	}

	migration040Active := isMigration040Applied(h.DB)
	fsQuery := `
		SELECT fs.fee_type, fs.amount
		FROM fee_structures fs
		JOIN classes c ON c.id = fs.class_id
		WHERE c.name = $1 AND fs.session_id = $2 AND fs.term_id = $3`
	if migration040Active {
		fsQuery += ` AND fs.is_active = TRUE`
	}
	fsQuery += `
		ORDER BY fs.fee_type
	`
	rows, err := h.DB.Query(fsQuery, studentClass, sessionID, termID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch fee structure")
		return
	}
	defer rows.Close()

	fees := make([]outstandingFee, 0)
	for rows.Next() {
		var fee outstandingFee
		if err := rows.Scan(&fee.FeeType, &fee.AmountDue); err != nil {
			writeRowsError(w, "outstanding fees", err)
			return
		}
		fee.SessionID = sessionID
		fee.TermID = termID

		var paid float64
		if migration040Active {
			if err := h.DB.QueryRow(
				"SELECT COALESCE(SUM(allocated_principal_kobo), 0)::NUMERIC / 100.0 FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND LOWER(BTRIM(fee_type)) = LOWER(BTRIM($4)) AND payment_status = 'success' AND approval_status = 'approved'",
				studentDBID, sessionID, termID, fee.FeeType,
			).Scan(&paid); err != nil {
				log.Printf("Error summing allocated principal for fee %q: %v", fee.FeeType, err)
				writeJSONError(w, http.StatusInternalServerError, "Unable to calculate your fee balance. Please try again.")
				return
			}
		} else {
			// BOTH conditions, and the second one is the whole point of
			// approval_status. payment_status = 'success' means Paystack confirmed
			// the money moved; approval_status = 'approved' means the school
			// accepted the payment. A transaction that Paystack verified and no one
			// at the school has reviewed yet is 'success' + 'pending', and it must
			// NOT reduce what this student owes -- otherwise the balance moves on
			// the gateway's word alone, which is exactly the bug this fixes. A
			// rejected payment is 'success' + 'rejected' and likewise does not
			// count, so the fee stays payable.
			if err := h.DB.QueryRow(
				"SELECT COALESCE(SUM(amount_paid), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'success' AND approval_status = 'approved'",
				studentDBID, sessionID, termID, fee.FeeType,
			).Scan(&paid); err != nil {
				log.Printf("Error summing payments for fee %q: %v", fee.FeeType, err)
				writeJSONError(w, http.StatusInternalServerError, "Unable to calculate your fee balance. Please try again.")
				return
			}
		}
		fee.AmountPaid = paid
		fee.Outstanding = services.RoundToTwoDecimals(fee.AmountDue - paid)
		if fee.Outstanding < 0 {
			fee.Outstanding = 0
		}

		// What is sitting with the office. Reported separately, never added to
		// AmountPaid -- see the field's own note.
		var pending float64
		if migration040Active {
			if err := h.DB.QueryRow(
				"SELECT COALESCE(SUM(principal_kobo), 0)::NUMERIC / 100.0 FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND LOWER(BTRIM(fee_type)) = LOWER(BTRIM($4)) AND payment_status = 'success' AND approval_status = 'pending'",
				studentDBID, sessionID, termID, fee.FeeType,
			).Scan(&pending); err != nil {
				log.Printf("Error summing payments awaiting approval for fee %q: %v", fee.FeeType, err)
				writeJSONError(w, http.StatusInternalServerError, "Unable to calculate your fee balance. Please try again.")
				return
			}
		} else {
			if err := h.DB.QueryRow(
				"SELECT COALESCE(SUM(amount_paid), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'success' AND approval_status = 'pending'",
				studentDBID, sessionID, termID, fee.FeeType,
			).Scan(&pending); err != nil {
				log.Printf("Error summing payments awaiting approval for fee %q: %v", fee.FeeType, err)
				writeJSONError(w, http.StatusInternalServerError, "Unable to calculate your fee balance. Please try again.")
				return
			}
		}
		fee.PendingApproval = services.RoundToTwoDecimals(pending)

		fee.CanProceedOnline = false
		fee.GrossPayable = fee.Outstanding
		if fee.Outstanding <= 0 {
			fee.CanProceedOnline = true
		} else {
			principalKobo := helpers.NairaToKobo(fee.Outstanding)
			if principalKobo <= 0 {
				fee.RejectionReason = "There is nothing outstanding for this fee."
			} else {
				calcRes, err := services.CalculatePaymentCharges(config.ActivePaymentConfig, fee.FeeType, principalKobo)
				if err != nil || calcRes == nil {
					log.Printf("failed to calculate payment charges for student %d fee %q: %v", studentDBID, fee.FeeType, err)
					fee.RejectionReason = "Online payment is temporarily unavailable for this fee. Please contact the school office."
				} else {
					fee.TotalCharges = calcRes.TotalChargesNaira
					fee.GrossPayable = calcRes.GrossPayableNaira
					fee.ChargesBreakdown = calcRes.ChargesBreakdown
					fee.CanProceedOnline = calcRes.CanProceedOnline
					fee.RejectionReason = calcRes.RejectionReason
				}
			}
		}

		fees = append(fees, fee)
	}
	// Checked rather than assumed away: this list is what a family is told they
	// owe. A set that ends early would understate the balance, and the sum of it
	// is what the Paystack charge is computed from.
	if err := rows.Err(); err != nil {
		writeRowsError(w, "outstanding fees", err)
		return
	}

	// The status is derived from the totals by the shared fee service, not by
	// this handler and not by the browser. Before this, the student dashboard
	// decided "Paid" from the mere absence of a pending payment -- so a student
	// who had paid nothing at all showed as Paid. The rule now lives in one
	// place and this endpoint and the dashboard both read it.
	totalDue, totalPaid, totalPending := 0.0, 0.0, 0.0
	for _, fee := range fees {
		totalDue += fee.AmountDue
		totalPaid += fee.AmountPaid
		totalPending += fee.PendingApproval
	}
	feeStatus, outstanding := services.StatusForTotals(totalDue, totalPaid)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"session": map[string]interface{}{"id": sessionID, "name": sessionName},
		"term":    map[string]interface{}{"id": termID, "name": termName},
		"class":   studentClass,
		"fees":    fees,
		// The authoritative figures. The per-fee list above is a breakdown; these
		// are the answer to "does this student still owe money", computed by the
		// same rule the dashboard and the payment status badge use, so the three
		// cannot disagree about one student.
		//
		// total_pending_approval is reported beside them and is NOT part of
		// total_paid. It is money Paystack has confirmed and the school has not
		// yet accepted: it explains why a fee still shows as outstanding to a
		// student who has just paid, without pretending the payment settled.
		"status":                 string(feeStatus),
		"status_text":            services.FeeStatusLabel(feeStatus),
		"total_due":              services.RoundToTwoDecimals(totalDue),
		"total_paid":             services.RoundToTwoDecimals(totalPaid),
		"total_pending_approval": services.RoundToTwoDecimals(totalPending),
		"outstanding":            outstanding,
	})
}

// InitializePayment starts a Paystack transaction for a specific fee owed
// by the logged-in student. The amount is NEVER taken from the request --
// it is always computed server-side from fee_structures minus whatever has
// already been paid successfully, so the browser cannot manipulate it.
func (h *PaymentHandler) InitializePayment(w http.ResponseWriter, r *http.Request) {
	// Where Paystack sends the student after they pay. This has to be the origin they
	// signed in on, because the session cookie is host-only: any other host lands
	// them logged out straight after paying (audit RSA-010). It is checked first, so
	// a misconfigured server touches no payment row, and a deployed one never falls
	// back to a localhost URL.
	baseURL := helpers.PublicBaseURL()
	if baseURL == "" {
		log.Printf("payment: APP_BASE_URL is not set; refusing to start a payment")
		writeJSONError(w, http.StatusServiceUnavailable, "Online payment is temporarily unavailable. Please contact the school office.")
		return
	}
	callbackURL := baseURL + "/student/payment"

	if h.PaystackService == nil {
		writeJSONError(w, http.StatusInternalServerError, "Payment gateway is not configured")
		return
	}

	studentID, ok := middleware.UserIDFromContext(r)
	if !ok || strings.TrimSpace(studentID) == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req struct {
		FeeType        string `json:"fee_type"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if strings.TrimSpace(req.FeeType) == "" {
		writeJSONError(w, http.StatusBadRequest, "Fee type is required")
		return
	}
	normalizedFeeType, err := helpers.NormalizeFeeType(req.FeeType)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.FeeType = normalizedFeeType
	headerIdem := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	bodyIdem := strings.TrimSpace(req.IdempotencyKey)
	if headerIdem != "" && bodyIdem != "" && headerIdem != bodyIdem {
		writeJSONError(w, http.StatusBadRequest, "Conflicting Idempotency-Key values")
		return
	}
	idempotencyKey := headerIdem
	if idempotencyKey == "" {
		idempotencyKey = bodyIdem
	}
	if len(idempotencyKey) > maxPaymentIdempotencyKeyLength {
		writeJSONError(w, http.StatusBadRequest, "Idempotency-Key must be 128 characters or fewer")
		return
	}

	var studentDBID int
	var studentName, studentEmail, studentClass, studentRegNumber string
	if err := h.DB.QueryRow("SELECT id, full_name, email, class, reg_number FROM students WHERE id = $1 AND status = 'active'", studentID).
		Scan(&studentDBID, &studentName, &studentEmail, &studentClass, &studentRegNumber); err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}
	if strings.TrimSpace(studentEmail) == "" {
		writeJSONError(w, http.StatusBadRequest, "Your account has no email on file; contact the school office")
		return
	}

	sessionID, _, err := helpers.ActiveAcademicSession(h.DB)
	if err != nil {
		writeAcademicLookupError(w, err, "initialize payment: active session lookup")
		return
	}
	termID, _, err := helpers.ActiveTerm(h.DB, sessionID)
	if err != nil {
		writeAcademicLookupError(w, err, "initialize payment: active term lookup")
		return
	}

	// Serialize concurrent payment initializations only for this exact
	// (student, session, term, fee_type) scope so simultaneous double-clicks
	// cannot create duplicate Paystack checkout sessions while unrelated
	// students and fee types remain completely unblocked.
	scopeKey := fmt.Sprintf("pay_init:%d:%d:%d:%s", studentDBID, sessionID, termID, helpers.FeeTypeScopeKey(req.FeeType))
	releaseScopeLock, acquired := h.lockSet().tryAcquire(scopeKey)
	if !acquired {
		writeJSONError(w, http.StatusConflict, "A payment initialization for this fee is already in progress. Please wait a moment and try again.")
		return
	}
	defer releaseScopeLock()

	migration040Active := isMigration040Applied(h.DB)
	migration039Active := isMigration039Applied(h.DB) || migration040Active
	migration038Active := isMigration038Applied(h.DB) || migration039Active
	if migration040Active {
		h.initializePaymentWithLifecycle(w, r, paymentInitParams{
			studentDBID:        studentDBID,
			studentName:        studentName,
			studentEmail:       studentEmail,
			studentClass:       studentClass,
			studentRegNumber:   studentRegNumber,
			sessionID:          sessionID,
			termID:             termID,
			feeType:            req.FeeType,
			scopeKey:           scopeKey,
			callbackURL:        callbackURL,
			idempotencyKey:     idempotencyKey,
			migration038Active: migration038Active,
			migration040Active: true,
		})
		return
	}

	var amountDue float64
	if err := h.DB.QueryRow(`
		SELECT fs.amount FROM fee_structures fs
		JOIN classes c ON c.id = fs.class_id
		WHERE c.name = $1 AND fs.session_id = $2 AND fs.term_id = $3 AND LOWER(fs.fee_type) = LOWER($4)
	`, studentClass, sessionID, termID, req.FeeType).Scan(&amountDue); err != nil {
		writeJSONError(w, http.StatusBadRequest, "No fee has been configured for your class this term")
		return
	}

	var alreadyPaid float64
	if err := h.DB.QueryRow(
		"SELECT COALESCE(SUM(amount_paid), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'success' AND approval_status = 'approved'",
		studentDBID, sessionID, termID, req.FeeType,
	).Scan(&alreadyPaid); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check existing payments")
		return
	}

	outstanding := amountDue - alreadyPaid
	if outstanding <= 0 {
		writeJSONError(w, http.StatusBadRequest, "There is nothing outstanding for this fee")
		return
	}

	// A payment for this fee that Paystack has confirmed and the school has not
	// decided about yet. Refuse to start a second transaction while one is
	// waiting.
	//
	// This guard is a direct consequence of the approval rule, not a separate
	// feature. Because a verified-but-unapproved payment deliberately does NOT
	// reduce the outstanding balance (see the sum above), the fee still reads as
	// fully owed -- so without this check the payment page would invite the
	// student to pay the whole thing again, and a student following the page's
	// own instructions would be charged twice for one fee. The money is already
	// with Paystack; the correct next step is for the office to approve it, not
	// for the family to pay again.
	//
	// A REJECTED payment does not block anything: it is not 'pending', so this
	// query does not see it and the student is free to pay again. That is the
	// behaviour the brief requires, and it falls out of the status rather than
	// being special-cased.
	var awaitingApproval float64
	if err := h.DB.QueryRow(
		"SELECT COALESCE(SUM(amount_paid), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'success' AND approval_status = 'pending'",
		studentDBID, sessionID, termID, req.FeeType,
	).Scan(&awaitingApproval); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check existing payments")
		return
	}
	if awaitingApproval > 0 {
		writeJSONError(w, http.StatusConflict,
			"A payment for this fee has been received and is waiting for the school to approve it. "+
				"Your balance will update once it is approved. Please contact the school office if you have any questions.")
		return
	}

	// What the family is actually asked to pay: the outstanding fee plus developer charges.
	// Computed from the authoritative fee structure and developer payment configuration.
	principalKobo := helpers.NairaToKobo(outstanding)
	if principalKobo <= 0 {
		writeJSONError(w, http.StatusBadRequest, "There is nothing outstanding for this fee")
		return
	}

	calcRes, err := services.CalculatePaymentCharges(config.ActivePaymentConfig, req.FeeType, principalKobo)
	if err != nil {
		log.Printf("failed to calculate payment charges: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to calculate payment charges")
		return
	}

	if !calcRes.CanProceedOnline {
		writeJSONError(w, http.StatusBadRequest, calcRes.RejectionReason)
		return
	}

	total := calcRes.GrossPayableNaira

	// EVERY ATTEMPT GETS A REFERENCE OF ITS OWN.
	//
	// This used to reuse a still-pending reference from the previous thirty
	// minutes, on the reasoning that a student who clicked Pay Now twice should
	// not leave two pending rows behind. Reusing it meant handing Paystack a
	// reference it had already been given, and Paystack refuses that. Its own
	// documented answer to a repeated reference is "Duplicate charge request for
	// reference -- you're attempting to use a transaction reference that has
	// previously been used", and the remedy it gives is to create the transaction
	// with a NEW reference.
	//
	// That refusal is what the student saw as "Pay Now does nothing". The
	// initialize call failed, this handler answered 502, and the page showed the
	// failure instead of navigating -- so the click produced no checkout. It
	// followed the fix that removed Paystack's inline checkout from the page,
	// because that fix removed the browser's half of the duplicate and left this,
	// the server's half, in place. Any student who abandoned the checkout and
	// came back inside the half hour, or who clicked twice, took this path.
	//
	// So the reference is always new. What the old guard was protecting -- an
	// unbounded pile of pending rows, and no way to tell which attempt is the
	// live one -- is kept by retiring the superseded attempts instead of reusing
	// them. 'abandoned' is the status migration 010 already defines for this, and
	// it is deliberately NOT terminal: reconcilePayment accepts it and will still
	// move the row to 'success' if Paystack later confirms the money moved (see
	// the note there). Retiring a row therefore cannot lose a payment a student
	// actually made. It only stops that row counting as the live attempt.
	// Round rather than truncate when converting to kobo, and use the shared
	// conversion so this amount and the one VerifyPayment checks against are
	// computed identically. Ensure the amount is positive before starting any
	// database transaction.
	amountKobo := calcRes.GrossPayableKobo
	if amountKobo <= 0 {
		writeJSONError(w, http.StatusBadRequest, "There is nothing outstanding for this fee")
		return
	}

	var snapshotJSON string
	if migration038Active {
		var err error
		snapshotJSON, err = marshalPaymentSnapshot(calcRes)
		if err != nil {
			log.Printf("failed to marshal payment calculation snapshot for student %d: %v", studentDBID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
			return
		}
	}

	if migration039Active {
		h.initializePaymentWithLifecycle(w, r, paymentInitParams{
			studentDBID:        studentDBID,
			studentName:        studentName,
			studentEmail:       studentEmail,
			studentClass:       studentClass,
			studentRegNumber:   studentRegNumber,
			sessionID:          sessionID,
			termID:             termID,
			feeType:            req.FeeType,
			amountDue:          amountDue,
			scopeKey:           scopeKey,
			callbackURL:        callbackURL,
			idempotencyKey:     idempotencyKey,
			total:              total,
			amountKobo:         amountKobo,
			calcRes:            calcRes,
			migration038Active: migration038Active,
			snapshotJSON:       snapshotJSON,
		})
		return
	}

	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		log.Printf("failed to begin payment transaction for student %d: %v", studentDBID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return
	}
	defer tx.Rollback()

	// Database-level per-scope serialization across processes without locking unrelated students/fees.
	if _, err := tx.ExecContext(r.Context(), "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", scopeKey); err != nil {
		log.Printf("failed to acquire payment transaction lock for student %d: %v", studentDBID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return
	}

	if _, err := tx.Exec(
		"UPDATE payments SET payment_status = 'abandoned' WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'pending'",
		studentDBID, sessionID, termID, req.FeeType,
	); err != nil {
		log.Printf("failed to retire the superseded pending payments for student %d: %v", studentDBID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return
	}

	if migration038Active {
		// Keep historical settlement rows intact while ensuring abandoned attempts
		// are no longer represented as active ('pending') settlements.
		if _, err := tx.Exec(`
			UPDATE payment_settlements ps
			SET settlement_status = 'failed',
			    updated_at = NOW()
			FROM payments p
			WHERE ps.payment_id = p.id
			  AND p.student_id = $1
			  AND p.academic_session_id = $2
			  AND p.term_id = $3
			  AND p.fee_type = $4
			  AND p.payment_status = 'abandoned'
			  AND ps.settlement_status = 'pending'
		`, studentDBID, sessionID, termID, req.FeeType); err != nil {
			log.Printf("failed to retire superseded pending payment settlements for student %d: %v", studentDBID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
			return
		}
	}

	reference := newPaymentReference(studentDBID)
	// amount_paid is written here as the amount this attempt is FOR -- the
	// outstanding fee plus the school's charge -- and it is the figure
	// reconcilePayment later compares Paystack's answer against. Storing the
	// total, not the base fee, is what keeps the comparison honest once
	// PaymentChargePercent is non-zero.
	//
	// approval_status starts at 'pending' and is named here explicitly rather
	// than left to the column's DEFAULT. The default is 'approved' for the sake
	// of every row that existed before migration 022, and a NEW payment must
	// never inherit it: this attempt has not been paid, let alone approved.
	// Starting it at 'pending' means the only way a row can ever become
	// 'approved' is the Main Admin putting it there.

	if migration038Active {
		settlementMode := "standard"
		if calcRes.SplitEnabled {
			settlementMode = "split"
		}
		var paymentID int64
		if err := tx.QueryRow(
			"INSERT INTO payments (student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, payment_reference, payment_status, approval_status, fee_type, academic_session_id, term_id, gateway, principal_kobo, total_charges_kobo, gross_amount_kobo, currency, config_version, calculation_snapshot, settlement_mode) VALUES ($1, $2, $3, $4, $5, $6, NOW(), FALSE, 'paystack', $7, 'pending', 'pending', $8, $9, $10, 'paystack', $11, $12, $13, 'NGN', $14, $15::jsonb, $16) RETURNING id",
			studentDBID, studentRegNumber, studentClass, studentName, studentName, total, reference, req.FeeType, sessionID, termID,
			calcRes.PrincipalKobo, calcRes.TotalChargesKobo, calcRes.GrossPayableKobo, calcRes.ConfigVersion, snapshotJSON, settlementMode,
		).Scan(&paymentID); err != nil {
			log.Printf("failed to create pending payment with settlement metadata for student %d: %v", studentDBID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
			return
		}

		if _, err := tx.Exec(`
			INSERT INTO payment_settlements (
				payment_id, payment_reference, provider, split_enabled,
				main_account_share_kobo, subaccount_share_kobo, subaccount_code, fee_bearer,
				estimated_gateway_fee_kobo, settlement_status
			) VALUES ($1, $2, 'paystack', $3, $4, $5, $6, $7, $8, 'pending')
		`, paymentID, reference, calcRes.SplitEnabled,
			calcRes.TransactionChargeKobo, calcRes.TotalChargesKobo, calcRes.ChargesSubaccount,
			string(calcRes.FeeBearer), calcRes.EstimatedPaystackFeeKobo,
		); err != nil {
			log.Printf("failed to create payment settlement record for student %d (%s): %v", studentDBID, reference, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
			return
		}
	} else {
		if _, err := tx.Exec(
			"INSERT INTO payments (student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, payment_reference, payment_status, approval_status, fee_type, academic_session_id, term_id, gateway) VALUES ($1, $2, $3, $4, $5, $6, NOW(), FALSE, 'paystack', $7, 'pending', 'pending', $8, $9, $10, 'paystack')",
			studentDBID, studentRegNumber, studentClass, studentName, studentName, total, reference, req.FeeType, sessionID, termID,
		); err != nil {
			log.Printf("failed to create pending payment for student %d: %v", studentDBID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		log.Printf("failed to commit payment initialization transaction for student %d (%s): %v", studentDBID, reference, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return
	}

	metadata := map[string]interface{}{
		"student_id":     studentDBID,
		"reg_number":     studentRegNumber,
		"fee_type":       req.FeeType,
		"session_id":     sessionID,
		"term_id":        termID,
		"principal_kobo": calcRes.PrincipalKobo,
		"charges_kobo":   calcRes.TotalChargesKobo,
	}

	var authorizationURL, accessCode string
	if calcRes.SplitEnabled {
		authorizationURL, accessCode, err = h.PaystackService.InitializeSplitTransaction(
			studentEmail, amountKobo, reference, callbackURL,
			calcRes.ChargesSubaccount, calcRes.TransactionChargeKobo, string(calcRes.FeeBearer), metadata,
		)
	} else {
		authorizationURL, accessCode, err = h.PaystackService.InitializeTransaction(
			studentEmail, amountKobo, reference, callbackURL, metadata,
		)
	}
	if err != nil {
		log.Printf("Paystack initialize failed for reference %s: %v", reference, err)
		if migration038Active {
			cleanupRes, cleanupErr := h.DB.Exec(`
				WITH retired AS (
					UPDATE payments
					SET payment_status = 'abandoned'
					WHERE payment_reference = $1 AND payment_status = 'pending'
					RETURNING id
				)
				UPDATE payment_settlements ps
				SET settlement_status = 'failed',
				    updated_at = NOW()
				FROM retired r
				WHERE ps.payment_id = r.id
				  AND ps.settlement_status = 'pending'
			`, reference)
			if cleanupErr != nil {
				log.Printf("failed to retire orphaned settlement record for failed Paystack initialization %s: %v", reference, cleanupErr)
			} else if rows, rowsErr := cleanupRes.RowsAffected(); rowsErr != nil {
				log.Printf("failed to verify cleanup row count for failed Paystack initialization %s: %v", reference, rowsErr)
			} else if rows == 0 {
				log.Printf("unexpected zero affected settlement rows when retiring failed Paystack initialization %s", reference)
			}
		}
		writeJSONError(w, http.StatusBadGateway,
			"Could not start the payment with Paystack. Please try again in a moment.")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"authorization_url":  authorizationURL,
		"access_code":        accessCode,
		"reference":          reference,
		"amount":             total,
		"amount_kobo":        amountKobo,
		"principal_amount":   calcRes.PrincipalNaira,
		"principal_kobo":     calcRes.PrincipalKobo,
		"total_charges":      calcRes.TotalChargesNaira,
		"total_charges_kobo": calcRes.TotalChargesKobo,
		"charges_breakdown":  calcRes.ChargesBreakdown,
		"split_enabled":      calcRes.SplitEnabled,
		"email":              studentEmail,
		"public_key":         strings.TrimSpace(os.Getenv("PAYSTACK_PUBLIC_KEY")),
	})
}

// VerifyPayment independently re-checks a transaction's status and amount
// with Paystack -- the browser's own report of success is NEVER trusted.
// It is safe to call multiple times: once a payment is already recorded as
// successful, calling this again simply returns that same state without
// re-processing anything (e.g. no duplicate receipt emails).
//
// This is the fast, user-facing confirmation path: the student's browser
// returns from Paystack and asks "did that work?" so the page can say so
// immediately. It is NOT the mechanism the school relies on to record the
// money -- the student can close the browser before this runs, which is what
// PaystackWebhook exists for. Both callers go through reconcilePayment, so
// they cannot drift apart on what counts as a valid payment.
func (h *PaymentHandler) VerifyPayment(w http.ResponseWriter, r *http.Request) {
	if h.PaystackService == nil {
		writeJSONError(w, http.StatusInternalServerError, "Payment gateway is not configured")
		return
	}

	userID, ok := middleware.UserIDFromContext(r)
	if !ok || strings.TrimSpace(userID) == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	reference := strings.TrimSpace(r.URL.Query().Get("reference"))
	if reference == "" {
		writeJSONError(w, http.StatusBadRequest, "Payment reference is required")
		return
	}

	payment, err := h.paymentByReference(reference)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Payment not found")
		return
	}

	if !canAccessStudent(h.DB, r, strconv.Itoa(payment.StudentID)) {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}

	newStatus, err := h.reconcilePayment(r.Context(), payment)
	if err != nil {
		// The detail is logged, never returned. Paystack's error text can quote
		// the request it rejected -- the reference, the customer's email, the
		// amount -- and the service's own errors name the configuration, e.g.
		// "PAYSTACK_SECRET_KEY is not configured". None of that is the caller's
		// business; what the caller needs to know is that no status changed.
		log.Printf("Paystack verify failed for reference %s: %v", reference, err)
		writeJSONError(w, http.StatusBadGateway,
			"Could not confirm the payment with Paystack. Please try again in a moment.")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{"payment_status": newStatus, "amount_paid": payment.AmountPaid, "reference": payment.PaymentReference})
}

// paymentByReference loads the payment row a Paystack reference belongs to.
//
// A reference that matches nothing is a real possibility, not a bug: this
// application inserts the pending row BEFORE asking Paystack to initialize, so
// every reference it ever created has a row. One that is absent was therefore
// created by something else or for another environment, and callers must not
// treat it as "a payment of ours" -- see PaystackWebhook.
func (h *PaymentHandler) paymentByReference(reference string) (models.Payment, error) {
	var payment models.Payment
	err := h.DB.QueryRow(
		"SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, payment_reference, payment_status, fee_type FROM payments WHERE payment_reference = $1",
		reference,
	).Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.PaymentReference, &payment.PaymentStatus, &payment.FeeType)
	if err != nil {
		return payment, err
	}
	return payment, nil
}

type paystackVerifyResult struct {
	status      string
	amountKobo  int64
	currency    string
	rawResponse string
}

func (h *PaymentHandler) reconcilePaymentWithVerificationResult(
	ctx context.Context,
	payment models.Payment,
	status string,
	amountKobo int64,
	currency string,
	rawResponse string,
) (string, error) {
	return h.reconcilePayment(ctx, payment, &paystackVerifyResult{
		status:      status,
		amountKobo:  amountKobo,
		currency:    currency,
		rawResponse: rawResponse,
	})
}

// reconcilePayment asks Paystack what actually happened to one payment and
// records the answer. It is the single implementation of that decision, shared
// by the browser callback (VerifyPayment) and the server-to-server webhook
// (PaystackWebhook), so the two paths can never disagree about what counts as
// a paid fee.
//
// It returns the payment's resulting status. Calling it on a payment that has
// already reached a terminal state is a no-op that returns the stored status:
// no second call to Paystack, no second UPDATE, and -- the reason this matters
// -- no second receipt email to the student and their parent.
func (h *PaymentHandler) reconcilePayment(ctx context.Context, payment models.Payment, prefetched ...*paystackVerifyResult) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	// Already resolved. This is the first half of idempotency: a duplicate
	// webhook, a webhook arriving after the student's browser already verified,
	// and a student reloading the callback page all stop here.
	if payment.PaymentStatus == models.PaymentStatusSuccess || payment.PaymentStatus == models.PaymentStatusFailed {
		return payment.PaymentStatus, nil
	}

	// Paystack is the authority on what happened. The amount this application
	// expected to charge is the one stored at initialize time
	// (payment.AmountPaid, computed server-side from fee_structures) -- never
	// anything the browser or a webhook payload claims.
	var (
		status, currency, rawResponse string
		amountKobo                    int64
		err                           error
	)
	if len(prefetched) > 0 && prefetched[0] != nil {
		status = prefetched[0].status
		amountKobo = prefetched[0].amountKobo
		currency = prefetched[0].currency
		rawResponse = prefetched[0].rawResponse
	} else {
		status, amountKobo, currency, rawResponse, err = h.PaystackService.VerifyTransaction(payment.PaymentReference)
		if err != nil {
			return "", err
		}
	}

	// Compare in integer kobo, not as floats.
	//
	// Paystack reports whole kobo; amount_paid is NUMERIC(12,2) scanned into a
	// float64. Comparing the two as floats asks whether naira/100 happens to
	// land exactly on the stored value, which is a question about floating
	// point representation rather than about whether the school was paid. Both
	// sides go through the same conversion, and the comparison is between
	// integers.
	expectedKobo := helpers.NairaToKobo(payment.AmountPaid)

	// The currency Paystack actually charged in. Without this check a
	// transaction settled in a different currency whose numeric amount happens
	// to equal the expected one would be accepted as payment.
	const expectedCurrency = "NGN"

	newStatus := models.PaymentStatusFailed
	if status == "success" {
		// The amount and currency Paystack confirms must match what we expected
		// to charge -- this is the guard against any tampering between
		// initialize and verify, and it is why the client's own report of what
		// it paid is never consulted.
		switch {
		case !strings.EqualFold(strings.TrimSpace(currency), expectedCurrency):
			log.Printf("Payment currency mismatch for reference %s: expected %s, Paystack reports %q", payment.PaymentReference, expectedCurrency, currency)
			newStatus = models.PaymentStatusFailed
		case amountKobo != expectedKobo:
			log.Printf("Payment amount mismatch for reference %s: expected %d kobo, Paystack reports %d kobo", payment.PaymentReference, expectedKobo, amountKobo)
			newStatus = models.PaymentStatusFailed
		default:
			newStatus = models.PaymentStatusSuccess
		}
	} else if status == "abandoned" {
		newStatus = models.PaymentStatusAbandoned
	} else if status == "pending" || status == "ongoing" || status == "processing" || status == "queued" {
		// A checkout still in progress must remain eligible for a later webhook.
		newStatus = models.PaymentStatusPending
	} else if status != "failed" && status != "reversed" {
		return "", fmt.Errorf("unrecognized payment verification status")
	}

	succeeded := newStatus == models.PaymentStatusSuccess

	// The WHERE clause is the second half of idempotency, and it is what makes
	// this safe when the webhook and the browser callback land at the same
	// moment.
	//
	// Reading the row and then updating it is a race: both callers could read
	// 'pending', both could verify successfully, and both would then send the
	// student a receipt for one payment. Moving the "is it still unresolved?"
	// test into the UPDATE makes the database decide the winner -- exactly one
	// caller sees a row affected, and only that caller notifies anyone.
	//
	// 'abandoned' is deliberately not terminal here: a transaction Paystack
	// reported as abandoned can still settle later, and this must be able to
	// record that.
	//
	// WHAT THIS STATEMENT NO LONGER DOES, AND WHY IT MATTERS MORE THAN WHAT IT
	// WRITES. It used to set approved_by = 'paystack' and approved_at = NOW()
	// alongside payment_status = 'success', which recorded the payment gateway's
	// confirmation AS the school's approval of it. It no longer touches either
	// column. Approving a payment is a decision only the Main Admin can make,
	// and Paystack -- which is a payment processor, not a member of this school's
	// staff -- is not an approving authority. Removing those two arguments is the
	// fix; the approval columns are now written in exactly one place, in
	// UpdatePaymentStatus.
	//
	// The approval_status expression states the rule directly rather than
	// relying on the terminal-state check above to enforce it:
	//
	//   - an already-'approved' row stays approved. Paystack redelivers
	//     charge.success for days, and a duplicate delivery must never move a
	//     payment the school has accepted back into the queue. This holds even
	//     if the short-circuit above is ever changed.
	//   - a payment this call has just verified becomes 'pending' -- verified by
	//     Paystack, awaiting the school's decision. That is the state the admin
	//     payment queue is made of.
	//   - anything else (a failed charge, an abandoned one) says nothing about
	//     approval and leaves the column exactly as it found it.
	//
	// THE ::varchar CAST IS LOAD-BEARING, and it is not decoration. Without it
	// this statement does not run at all: PostgreSQL refuses to prepare it with
	//
	//     ERROR: inconsistent types deduced for parameter $1 (SQLSTATE 42P08)
	//     DETAIL: text versus character varying
	//
	// because $1 appears in two contexts that deduce different types. In
	// "SET payment_status = $1" the parameter is deduced from the assignment
	// target, and payments.payment_status is VARCHAR(20), so $1 becomes
	// character varying. In "WHEN $1 = 'success'" both sides start out unknown,
	// so PostgreSQL resolves the = through the text operator and $1 becomes
	// text. A parameter can only have one type, and the two answers disagree,
	// so the statement is rejected before it touches a row. That failure lands
	// on the student: the verify callback answers 500 and the payment page
	// reports that the payment could not be confirmed, for a charge that
	// succeeded.
	//
	// The cast pins the second occurrence to the column's own type, which is
	// what the Go argument already is: newStatus is one of the
	// models.PaymentStatus* strings and payment_status is VARCHAR(20). Casting
	// the OTHER occurrence instead would not help -- it is already unambiguous
	// -- and casting parameters that are not ambiguous would be noise.
	//
	// This is the only cast in the statement on purpose. $2 is BOOLEAN from
	// payment_succeed, $3 is TEXT from gateway_response and $4 is INTEGER from
	// id, and each of those appears exactly once, so each has a single
	// deduction and nothing to disagree with.
	migration038Active := isMigration038Applied(h.DB)
	migration039Active := isMigration039Applied(h.DB)

	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin payment reconciliation transaction: %w", err)
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx,
		`UPDATE payments
		    SET payment_status = $1,
		        payment_succeed = $2,
		        verified_at = NOW(),
		        gateway_response = $3,
		        approval_status = CASE
		            WHEN approval_status = 'approved' THEN 'approved'
		            WHEN $1::varchar = 'success' THEN 'pending'
		            ELSE approval_status
		        END
		  WHERE id = $4 AND payment_status NOT IN ('success', 'failed')`,
		newStatus, succeeded, rawResponse, payment.ID,
	)
	if err != nil {
		return "", fmt.Errorf("record payment verification: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return "", fmt.Errorf("record payment verification: %w", err)
	}
	if affected == 0 {
		// Someone else settled this payment between our read and our write.
		// Their result is the one that was recorded, so this call must not
		// notify anyone -- it reports the status that actually won.
		var settled string
		if err := tx.QueryRowContext(ctx, "SELECT payment_status FROM payments WHERE id = $1", payment.ID).Scan(&settled); err != nil {
			return "", fmt.Errorf("re-read settled payment: %w", err)
		}
		return settled, nil
	}

	if migration038Active {
		var actualFee int64
		if succeeded {
			actualFee, err = services.ParseVerifyFees(rawResponse)
			if err != nil {
				return "", fmt.Errorf("parse gateway verification fees for %s: %w", payment.PaymentReference, err)
			}
		}

		var mainShare, subShare int64
		var feeBearer string
		var splitEnabled bool
		err := tx.QueryRowContext(ctx, `
			SELECT split_enabled, main_account_share_kobo, subaccount_share_kobo, fee_bearer
			FROM payment_settlements WHERE payment_id = $1
		`, payment.ID).Scan(&splitEnabled, &mainShare, &subShare, &feeBearer)
		if errors.Is(err, sql.ErrNoRows) {
			var configVersion sql.NullString
			if cfgErr := tx.QueryRowContext(ctx, `SELECT config_version FROM payments WHERE id = $1`, payment.ID).Scan(&configVersion); cfgErr != nil {
				return "", fmt.Errorf("load payment config_version for %s: %w", payment.PaymentReference, cfgErr)
			}
			if !configVersion.Valid || configVersion.String != "legacy" {
				return "", fmt.Errorf("load payment settlement for %s: %w", payment.PaymentReference, err)
			}
		} else if err != nil {
			return "", fmt.Errorf("load payment settlement for %s: %w", payment.PaymentReference, err)
		} else if succeeded {
			var actualMainSettled, actualSubSettled int64
			if splitEnabled {
				if feeBearer == string(config.BearerSchoolAccount) {
					// Under Paystack split settlement with bearer="account", Paystack
					// deducts the gateway fee from the main account and settles subShare cleanly.
					actualMainSettled = mainShare - actualFee
					actualSubSettled = subShare
				} else {
					// Default single-subaccount split with bearer="subaccount": Paystack deducts
					// the processing fee from the subaccount share, protecting mainShare.
					actualMainSettled = mainShare
					actualSubSettled = subShare - actualFee
					if actualSubSettled < 0 {
						// Paystack docs require subaccount share > fee and do not document a separate
						// post-checkout overflow formula; preserve clamping and warn rather than guessing.
						log.Printf("warning: gateway fee (%d kobo) exceeded subaccount share (%d kobo) for payment %s; clamping actual_sub_settled_kobo to 0", actualFee, subShare, payment.PaymentReference)
						actualSubSettled = 0
					}
				}
			} else {
				if feeBearer == string(config.BearerSchoolAccount) {
					actualMainSettled = mainShare - actualFee
				} else {
					actualMainSettled = mainShare
				}
				actualSubSettled = 0
			}

			settlementRes, err := tx.ExecContext(ctx, `
				UPDATE payment_settlements
				SET actual_gateway_fee_kobo = $1,
				    actual_main_settled_kobo = $2,
				    actual_sub_settled_kobo = $3,
				    settlement_status = 'settled',
				    settled_at = NOW(),
				    updated_at = NOW()
				WHERE payment_id = $4
			`, actualFee, actualMainSettled, actualSubSettled, payment.ID)
			if err != nil {
				return "", fmt.Errorf("update payment settlement for %s: %w", payment.PaymentReference, err)
			}
			settlementRows, err := settlementRes.RowsAffected()
			if err != nil {
				return "", fmt.Errorf("check payment settlement update for %s: %w", payment.PaymentReference, err)
			}
			if settlementRows == 0 {
				return "", fmt.Errorf("no payment settlement row updated for %s", payment.PaymentReference)
			}
		} else if newStatus == models.PaymentStatusFailed || newStatus == models.PaymentStatusAbandoned {
			settlementRes, err := tx.ExecContext(ctx, `
				UPDATE payment_settlements
				SET settlement_status = 'failed',
				    updated_at = NOW()
				WHERE payment_id = $1
				  AND settlement_status = 'pending'
			`, payment.ID)
			if err != nil {
				return "", fmt.Errorf("retire payment settlement for %s: %w", payment.PaymentReference, err)
			}
			if _, err := settlementRes.RowsAffected(); err != nil {
				return "", fmt.Errorf("check retired payment settlement for %s: %w", payment.PaymentReference, err)
			}
		}
	}

	if migration039Active || isMigration040Applied(h.DB) {
		if err := h.finalizeReconciledInitLifecycle(ctx, tx, payment.ID, newStatus); err != nil {
			return "", fmt.Errorf("finalize reconciled initialization state for %s: %w", payment.PaymentReference, err)
		}
	}
	if isMigration040Applied(h.DB) && newStatus == models.PaymentStatusSuccess {
		if err := h.finalizeReconciledAllocation040(ctx, tx, payment.ID); err != nil {
			return "", fmt.Errorf("finalize reconciled allocation status for %s: %w", payment.PaymentReference, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit payment verification: %w", err)
	}

	// NO RECEIPT IS SENT HERE, and its absence is the point of this whole change.
	//
	// This is the moment Paystack confirms the money moved. It is not the moment
	// the school accepted the payment, and the receipt is the school telling the
	// family that the fee is settled. Sending it from here is what told a student
	// their balance was clear before any member of staff had seen the payment.
	//
	// The receipt now goes out from UpdatePaymentStatus, on the one transition
	// that actually means "the school approved this" -- see notifyPaymentApproved.

	return newStatus, nil
}

// notifyPaymentReceipt is the mail seam for the payment receipt path.
//
// It is a variable rather than a direct call for the same reason
// notifyStudentAndParent is one (see handlers/registration.go): the property
// that matters most about a payment receipt is how MANY of them one payment
// produces, and counting them is the only way to assert it. It also keeps the
// suite off SMTP -- a test of the approval path must not reach a mail server.
//
// Production always routes through the notification service, which decides who
// is told and leaves the message itself to the email package. Nothing outside a
// test assigns this.
var notifyPaymentReceipt = func(db *sql.DB, student models.Student, payment models.Payment) error {
	return services.NewNotificationService(db).NotifyPayment(student, payment)
}

// notifyPaymentApproved sends the receipt, and it is sent from exactly one
// place: the Main Admin's approval, in UpdatePaymentStatus.
//
// WHY IT MOVED. This used to run the instant reconcilePayment wrote 'success',
// which is Paystack's confirmation and not the school's. The student and their
// parent were told the payment had gone through before anyone at the school had
// looked at it, and the message said the payment was successful at a point when
// the only thing that had happened was that a card had been charged.
//
// It is called from inside the branch that has just moved a payment INTO
// 'approved' -- the UPDATE there is guarded so that re-approving an
// already-approved payment affects no rows, which is what keeps a repeated
// approval, or a duplicate webhook, from producing a second receipt.
//
// WHO SAYS WHAT. Nothing here composes a message. This handler's job is to
// identify the event and the family it concerns -- the student the payment was
// made for, and the payment itself -- and hand both to the notification
// service, which routes the student to email.SendPaymentReceipt and each linked
// parent to email.SendPaymentReceiptToParent. Those two functions are the only
// definitions of what a receipt says, which is why the payment row read for
// this call carries the fields they print rather than only the ones this
// function used to interpolate itself.
//
// A failure here is logged and swallowed on purpose: the decision is already
// recorded in PostgreSQL by the time this runs, and turning a mail outage into a
// failed approval would be a far worse outcome than a receipt that never arrived.
func (h *PaymentHandler) notifyPaymentApproved(payment models.Payment) {
	var student models.Student
	if err := h.DB.QueryRow("SELECT id, full_name, email, reg_number FROM students WHERE id = $1", payment.StudentID).Scan(&student.ID, &student.FullName, &student.Email, &student.RegNumber); err != nil {
		log.Printf("Warning: could not load student %d to send a payment receipt for reference %s: %v", payment.StudentID, payment.PaymentReference, err)
		return
	}

	// Sent through the package's mail seam rather than straight to the mailer,
	// so a test can count the receipts. Counting them is the only way to prove
	// the property that matters most here: one payment produces exactly one
	// receipt, however many webhooks or callback requests arrive for it.
	if err := notifyPaymentReceipt(h.DB, student, payment); err != nil {
		log.Printf("Warning: payment receipt notification failed: %v", err)
	}
}

// UpdatePaymentStatus records the Main Admin's decision about a payment.
//
// THIS IS THE ONLY PLACE approval_status IS EVER WRITTEN, and it is the only
// place approved_by and approved_at are ever written. That is deliberate: the
// Paystack path used to write them too, which is what made a gateway
// confirmation indistinguishable from the school accepting a payment. Approving
// a payment is a decision a person at the school makes, so it is recorded in one
// handler that only that person can reach.
//
// AUTHORIZATION. Only the main admin. The route is registered with
// RequireAnyRole("admin") and this handler re-checks the role, so the
// restriction holds even for a caller who never loads the admin page. Admin
// staff, teachers, students and parents are all refused with 403 here -- not
// merely hidden from the button that would call it. Hiding a control is a
// user-interface decision; this is an authorization decision, and it is made
// server-side.
//
// WHAT A DECISION DOES, AND WHAT IT DELIBERATELY DOES NOT.
//
//	approved -> approval_status = 'approved', approved_by = the authenticated
//	            admin, approved_at = NOW(). The amount starts counting toward
//	            the student's paid balance, and the receipt is sent -- once.
//	rejected -> approval_status = 'rejected'. Nothing else. In particular
//	            payment_status stays 'success' and payment_succeed stays true,
//	            because Paystack genuinely did settle the transaction and the
//	            school refusing the payment is not the same event as the gateway
//	            failing to charge it. Writing 'failed' here -- which this handler
//	            used to do -- would record a settled transaction as a denied one,
//	            would take the payment out of the office's queue forever (both
//	            'success' and 'failed' are terminal in reconcilePayment), and
//	            would leave a genuine payment with no record that it happened.
//	            A rejected payment simply does not count toward the balance, so
//	            the fee stays outstanding and can be paid again.
//
// RE-APPROVAL IS SUPPORTED. rejected -> approved is allowed and is the reason
// the receipt is tied to the transition rather than to the request: the UPDATE
// below matches only rows that are not already at the requested status, so a
// payment moves into 'approved' at most once and produces at most one receipt,
// while still being able to get there from 'rejected'.
func (h *PaymentHandler) UpdatePaymentStatus(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || strings.TrimSpace(userID) == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	// The main admin, and only the main admin. Checked here as well as on the
	// route so the answer does not depend on how this handler was wired up.
	if role, _ := middleware.RoleFromContext(r); role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}

	paymentID := mux.Vars(r)["id"]
	if paymentID == "" {
		paymentID = r.URL.Query().Get("id")
	}
	if paymentID == "" {
		http.Error(w, "Payment ID is required", http.StatusBadRequest)
		return
	}

	var req struct {
		ApprovalStatus string `json:"approval_status"`
		Reason         string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// An explicit decision, and only one of the two this endpoint can record.
	// 'pending' is not accepted: it is the state a payment starts in, and a
	// request that could set it would be a way to push an approved payment back
	// into the queue -- the one transition the brief rules out, and the one a
	// duplicate Paystack delivery must never cause either.
	decision := strings.ToLower(strings.TrimSpace(req.ApprovalStatus))
	if decision != models.PaymentApprovalApproved && decision != models.PaymentApprovalRejected {
		writeJSONError(w, http.StatusBadRequest,
			`approval_status must be "approved" or "rejected"`)
		return
	}

	// The WHERE clause carries three rules at once.
	//
	//   payment_status = 'success' -- only a transaction Paystack actually
	//     confirmed can be approved or rejected. Without it, a pending or
	//     abandoned attempt could be marked approved, and it would then count
	//     toward the student's balance without a naira having moved.
	//
	//   approval_status IS DISTINCT FROM $1 -- the row is not already in the
	//     state being requested. This is what makes a repeated approval produce
	//     no rows and therefore no second receipt, while still allowing
	//     rejected -> approved. It is the same shape of guard as the conditional
	//     UPDATE in reconcilePayment: the database decides who moved the row,
	//     and only the caller that moved it notifies anyone.
	//
	//   approved_by is set from the authenticated caller's identity, never from
	//     the request body. There is no field in the payload a client could use
	//     to claim it approved something.
	//
	// One statement, so the decision and its history row cannot come apart. The
	// history is append-only (migration 033), and a decision that overturns an
	// earlier one must say why: approval_status = 'pending' OR a non-empty reason
	// (audit RSA-032).
	reason := strings.TrimSpace(req.Reason)
	if len(reason) > 500 {
		writeJSONError(w, http.StatusBadRequest, "The reason must be 500 characters or fewer.")
		return
	}
	if isMigration040Applied(h.DB) {
		h.updatePaymentStatus040(w, r, paymentID, userID, decision, reason)
		return
	}
	result, err := h.DB.Exec(`
		WITH prior AS (
			SELECT id, approval_status FROM payments
			WHERE id = $3 AND payment_status = 'success' AND approval_status IS DISTINCT FROM $1::varchar
			  AND (approval_status = 'pending' OR $4 <> '')
			FOR UPDATE
		), history AS (
			INSERT INTO payment_approval_events (payment_id, previous_status, new_status, decided_by, reason)
			SELECT id, approval_status, $1::varchar, $2::varchar, $4 FROM prior
		)
		UPDATE payments p SET approval_status = $1::varchar, approved_by = $2::varchar, approved_at = NOW()
		FROM prior WHERE p.id = prior.id`,
		decision, userID, paymentID, reason,
	)
	if err != nil {
		log.Printf("failed to record the approval decision for payment %s: %v", paymentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
		return
	}

	if affected == 0 {
		// No row moved, and there are exactly three reasons that can happen.
		// They are told apart by reading the row rather than assumed, because
		// "already decided" is a success and "never paid" is not.
		var status, approval string
		if err := h.DB.QueryRow(
			"SELECT payment_status, approval_status FROM payments WHERE id = $1", paymentID,
		).Scan(&status, &approval); err != nil {
			writeJSONError(w, http.StatusNotFound, "Payment not found")
			return
		}
		switch {
		case status != models.PaymentStatusSuccess:
			// Refused, and named as such. This is the case that stops an
			// unpaid attempt being approved into the student's balance.
			writeJSONError(w, http.StatusConflict,
				"This payment has not been confirmed by Paystack, so it cannot be approved or rejected.")
			return
		case approval != decision:
			// Only reachable when an earlier decision exists and no reason was given.
			writeJSONError(w, http.StatusConflict,
				"This payment has already been decided. Give a reason to change that decision; it is kept on record.")
			return
		case approval == decision:
			// Already in this state. Reported as success rather than as an
			// error: the office asked for a state the payment is already in,
			// which is the outcome they wanted. Nothing was written and, in
			// particular, no second receipt was sent.
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"message":         "Payment already " + decision + "; nothing changed",
				"approval_status": approval,
			})
			return
		default:
			writeJSONError(w, http.StatusInternalServerError, "Failed to update the payment")
			return
		}
	}

	// The row moved. Only an approval produces a receipt -- a rejection is the
	// school declining a payment, and a "your payment was approved" email is
	// the last thing a family should get for one.
	if decision == models.PaymentApprovalApproved {
		// The columns read here are the ones the RECEIPTS print, because this
		// row is what gets handed to the mailer: email.SendPaymentReceipt and
		// email.SendPaymentReceiptToParent report the payer, the method, the
		// date and the outcome alongside the amount. Reading only the amount and
		// the reference -- which is all the message this handler used to compose
		// needed -- would leave those blank in the receipt a family receives.
		//
		// payment_succeed comes back true here by construction: the UPDATE above
		// only moves rows with payment_status = 'success', and reconcilePayment
		// writes that together with payment_succeed. It is read rather than
		// assumed so the receipt reports the stored outcome.
		var payment models.Payment
		if err := h.DB.QueryRow(
			"SELECT id, student_id, paid_by, amount_paid, date_paid, payment_succeed, payment_method, fee_type, payment_reference FROM payments WHERE id = $1", paymentID,
		).Scan(&payment.ID, &payment.StudentID, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.FeeType, &payment.PaymentReference); err != nil {
			// The decision IS recorded; only the receipt could not be prepared.
			// Failing the request here would tell the office the approval did not
			// happen when it did.
			log.Printf("Warning: payment %s was approved but could not be read back to send a receipt: %v", paymentID, err)
		} else {
			h.notifyPaymentApproved(payment)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":         "Payment " + decision,
		"approval_status": decision,
	})
}
