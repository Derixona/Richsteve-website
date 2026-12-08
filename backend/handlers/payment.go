package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"school-backend/services"
	"strconv"
	"strings"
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
	VerifyTransaction(reference string) (status string, amountKobo int64, currency string, rawResponse string, err error)
}

// splitPaystackClient is the optional fee/charge split capability. It is
// asserted, not required, so existing test doubles that implement only
// paystackClient keep working: a client without it simply initializes unsplit
// transactions, exactly as before the split existed.
type splitPaystackClient interface {
	InitializeTransactionWithSplit(email string, amountKobo int64, reference string, callbackURL string, metadata map[string]interface{}, subaccount string, chargeKobo int64) (authorizationURL string, accessCode string, err error)
}

// chargeSubaccountCode is the Paystack subaccount (ACCT_...) the school
// payment CHARGE settles to, from PAYSTACK_CHARGE_SUBACCOUNT. Empty means no
// split is configured and every transaction settles whole to the main
// account, as it always has. The code itself is not a secret -- it identifies
// the account, it cannot move money out of it -- but it is still only ever
// read from the environment, never from a request.
func chargeSubaccountCode() string {
	return strings.TrimSpace(os.Getenv("PAYSTACK_CHARGE_SUBACCOUNT"))
}

type PaymentHandler struct {
	DB *sql.DB
	// PaystackService talks to the Paystack Transactions API for
	// InitializePayment/VerifyPayment/PaystackWebhook. It may be nil if
	// Paystack has not been wired up (e.g. in older deployments/tests), in
	// which case those endpoints fail cleanly with a clear "not configured"
	// error instead of panicking.
	PaystackService paystackClient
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
// CURRENT VALUE: PAYMENT_CHARGE_PERCENT, defaulting to 0 -- no charge --
// which is the behaviour this application had before the charge existed: a
// family is asked for exactly the outstanding fee.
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
// The percentage itself is configured by PAYMENT_CHARGE_PERCENT (see
// helpers.PaymentChargePercentValue, the one parser) so the school can change
// it by configuration instead of a rebuild. Unset means 0: no charge.
func paymentChargePercent() float64 {
	return helpers.PaymentChargePercentValue()
}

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
	query := "SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, fee_amount, charge_amount, date_paid, payment_succeed, payment_method, payment_status, approval_status, COALESCE(approved_by, ''), approved_at, COALESCE(payment_reference, ''), fee_type, academic_session_id, term_id, COALESCE((SELECT name FROM academic_sessions WHERE id=payments.academic_session_id), ''), COALESCE((SELECT name FROM terms WHERE id=payments.term_id), '') FROM payments"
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
	if role == "parent" && r.URL.Query().Get("child_id") != "" {
		if id, err := strconv.Atoi(r.URL.Query().Get("child_id")); err != nil || id < 1 || !canAccessStudent(h.DB, r, strconv.Itoa(id)) {
			writeJSONError(w, 403, "Choose a verified linked child")
			return
		}
		query += " AND student_id = $2"
		args = append(args, r.URL.Query().Get("child_id"))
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
		if err := rows.Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.FeeAmount, &payment.ChargeAmount, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.PaymentStatus, &payment.ApprovalStatus, &payment.ApprovedBy, &payment.ApprovedAt, &payment.PaymentReference, &payment.FeeType, &payment.AcademicSessionID, &payment.TermID, &payment.AcademicSession, &payment.Term); err != nil {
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
	if err := h.DB.QueryRow("SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, fee_amount, charge_amount, date_paid, payment_succeed, payment_method, payment_status, approval_status, COALESCE(approved_by, ''), approved_at, COALESCE(payment_reference, ''), fee_type, academic_session_id, term_id, COALESCE((SELECT name FROM academic_sessions WHERE id=payments.academic_session_id), ''), COALESCE((SELECT name FROM terms WHERE id=payments.term_id), '') FROM payments WHERE id = $1", studentID).Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.FeeAmount, &payment.ChargeAmount, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.PaymentStatus, &payment.ApprovalStatus, &payment.ApprovedBy, &payment.ApprovedAt, &payment.PaymentReference, &payment.FeeType, &payment.AcademicSessionID, &payment.TermID, &payment.AcademicSession, &payment.Term); err != nil {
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

// outstandingFee describes one fee the student may need to pay -- what is
// due, what has already been paid successfully, and what remains.
type outstandingFee struct {
	FeeType     string  `json:"fee_type"`
	AmountDue   float64 `json:"amount_due"`
	AmountPaid  float64 `json:"amount_paid"`
	Outstanding float64 `json:"outstanding"`
	SessionID   int     `json:"academic_session_id"`
	TermID      int     `json:"term_id"`
	// ChargeAmount is the school payment charge on this fee's outstanding
	// balance at the configured percentage, and PayableTotal is
	// Outstanding + ChargeAmount: what "Pay Now" will actually ask for. They
	// are computed here, server-side, so the page can show the family the
	// breakdown BEFORE checkout instead of surprising them with it on
	// Paystack's page. The browser never computes them.
	ChargeAmount float64 `json:"charge_amount"`
	PayableTotal float64 `json:"payable_total"`
	// PendingApproval is how much of this fee is covered by payments Paystack
	// has confirmed but the school has not yet approved. It is reported so the
	// page can say so, and it is deliberately NOT added to AmountPaid: money
	// the office has not accepted has not settled the fee, and folding it in
	// here would move the balance on the gateway's word alone.
	PendingApproval float64 `json:"pending_approval"`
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

	if role, _ := middleware.RoleFromContext(r); role == "parent" {
		studentID = strings.TrimSpace(r.URL.Query().Get("child_id"))
		if studentID == "" || !canAccessStudent(h.DB, r, studentID) {
			writeJSONError(w, 403, "Choose a verified linked child")
			return
		}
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

	rows, err := h.DB.Query(`
		SELECT fs.fee_type, fs.amount
		FROM fee_structures fs
		JOIN classes c ON c.id = fs.class_id
		WHERE c.name = $1 AND fs.session_id = $2 AND fs.term_id = $3
		ORDER BY fs.fee_type
	`, studentClass, sessionID, termID)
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
			"SELECT COALESCE(SUM(fee_amount), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'success' AND approval_status = 'approved'",
			studentDBID, sessionID, termID, fee.FeeType,
		).Scan(&paid); err != nil {
			log.Printf("Error summing payments for fee %q: %v", fee.FeeType, err)
			writeJSONError(w, http.StatusInternalServerError, "Unable to calculate your fee balance. Please try again.")
			return
		}
		fee.AmountPaid = services.RoundToTwoDecimals(paid)
		fee.Outstanding = services.RoundToTwoDecimals(fee.AmountDue - paid)
		if fee.Outstanding < 0 {
			fee.Outstanding = 0
		}
		// What Pay Now will ask for on this fee: the outstanding balance plus
		// the school's charge on it. Computed with the same helpers
		// InitializePayment uses, so the figure shown before checkout and the
		// figure sent to Paystack cannot disagree.
		fee.ChargeAmount = chargeOn(fee.Outstanding, paymentChargePercent())
		fee.PayableTotal = payableTotal(fee.Outstanding, paymentChargePercent())

		// What is sitting with the office. Reported separately, never added to
		// AmountPaid -- see the field's own note. A failure here is logged and
		// swallowed: this figure drives a line of explanatory text on the
		// payment page, and losing it must not cost the student the fee table
		// they came for.
		var pending float64
		if err := h.DB.QueryRow(
			"SELECT COALESCE(SUM(fee_amount), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'success' AND approval_status = 'pending'",
			studentDBID, sessionID, termID, fee.FeeType,
		).Scan(&pending); err != nil {
			log.Printf("Error summing payments awaiting approval for fee %q: %v", fee.FeeType, err)
			writeJSONError(w, http.StatusInternalServerError, "Unable to calculate your fee balance. Please try again.")
			return
		}
		fee.PendingApproval = services.RoundToTwoDecimals(pending)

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
	totalDue, totalPaid, totalPending, totalCharge := 0.0, 0.0, 0.0, 0.0
	for _, fee := range fees {
		totalDue += fee.AmountDue
		totalPaid += fee.AmountPaid
		totalPending += fee.PendingApproval
		totalCharge += fee.ChargeAmount
	}
	totalCharge = services.RoundToTwoDecimals(totalCharge)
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
		// The school payment charge breakdown, so the page can show the family
		// exactly what Pay Now adds and why, before checkout. total_payable is
		// outstanding + total_charge; per-fee charge_amount/payable_total in
		// the fees list above are the same figures per fee, and the total is
		// their sum, so the breakdown always adds up on screen.
		"payment_charge_percent": paymentChargePercent(),
		"total_charge":           totalCharge,
		"total_payable":          services.RoundToTwoDecimals(outstanding + totalCharge),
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
		FeeType      string `json:"fee_type"`
		ChildID      int    `json:"child_id"`
		BillingEmail string `json:"billing_email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	req.FeeType = strings.TrimSpace(req.FeeType)
	if req.FeeType == "" {
		writeJSONError(w, http.StatusBadRequest, "Fee type is required")
		return
	}

	payerName := ""
	payerEmail := ""
	isParent := false
	if role, _ := middleware.RoleFromContext(r); role == "parent" {
		isParent = true
		parentID := studentID
		if req.ChildID <= 0 || !canAccessStudent(h.DB, r, strconv.Itoa(req.ChildID)) {
			writeJSONError(w, 403, "Choose a verified linked child")
			return
		}
		if err := h.DB.QueryRow("SELECT full_name, email FROM parents WHERE id = $1 AND status = 'active' AND is_active = TRUE", parentID).Scan(&payerName, &payerEmail); err != nil {
			writeJSONError(w, 403, "Parent account is not active")
			return
		}
		studentID = strconv.Itoa(req.ChildID)
		callbackURL = baseURL + "/parent/dashboard?child_id=" + studentID
		if strings.TrimSpace(payerEmail) == "" {
			payerEmail = strings.TrimSpace(req.BillingEmail)
		}
		if payerEmail == "" || !validOptionalEmail(payerEmail) {
			writeJSONError(w, 400, "Paystack requires a valid receipt email for this payment. It does not need to be your login email. If no email is available, arrange an office payment.")
			return
		}
	}
	var studentDBID int
	var studentName, studentEmail, studentClass, studentRegNumber string
	if err := h.DB.QueryRow("SELECT id, full_name, email, class, reg_number FROM students WHERE id = $1 AND status = 'active'", studentID).
		Scan(&studentDBID, &studentName, &studentEmail, &studentClass, &studentRegNumber); err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}
	if isParent {
		studentEmail = payerEmail
	} else {
		payerName = studentName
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

	var amountDue float64
	if err := h.DB.QueryRow(`
		SELECT fs.amount FROM fee_structures fs
		JOIN classes c ON c.id = fs.class_id
		WHERE c.name = $1 AND fs.session_id = $2 AND fs.term_id = $3 AND fs.fee_type = $4
	`, studentClass, sessionID, termID, req.FeeType).Scan(&amountDue); err != nil {
		writeJSONError(w, http.StatusBadRequest, "No fee has been configured for your class this term")
		return
	}

	var alreadyPaid float64
	if err := h.DB.QueryRow(
		"SELECT COALESCE(SUM(fee_amount), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'success' AND approval_status = 'approved'",
		studentDBID, sessionID, termID, req.FeeType,
	).Scan(&alreadyPaid); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check existing payments")
		return
	}

	outstanding := services.RoundToTwoDecimals(amountDue - alreadyPaid)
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
		"SELECT COALESCE(SUM(fee_amount), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'success' AND approval_status = 'pending'",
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

	// What the family is actually asked to pay: the outstanding fee plus the
	// school's own charge (see paymentChargePercent). Computed once, here, from
	// the fee structure in the database -- the request body carries only a fee
	// type, and there is no amount in it to trust or to ignore. The two parts
	// are kept separate as well as summed: feeAmount settles the fee and
	// chargeAmount is the school's charge, so a later balance sum over
	// fee_amount can never count the charge as fee money (migration 038).
	percent := paymentChargePercent()
	chargeAmount := chargeOn(outstanding, percent)
	total := payableTotal(outstanding, percent)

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
	retirePendingAttempts := func() error {
		_, err := h.DB.Exec(
			"UPDATE payments SET payment_status = 'abandoned' WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'pending'",
			studentDBID, sessionID, termID, req.FeeType,
		)
		return err
	}
	if err := retirePendingAttempts(); err != nil {
		log.Printf("failed to retire the superseded pending payments for student %d: %v", studentDBID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
		return
	}

	reference := fmt.Sprintf("RCCU-%d-%d-%d", studentDBID, time.Now().UnixNano(), paymentRefSeq.Add(1))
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

	insertPendingAttempt := func() error {
		_, err := h.DB.Exec(
			"INSERT INTO payments (student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, fee_amount, charge_amount, date_paid, payment_succeed, payment_method, payment_reference, payment_status, approval_status, fee_type, academic_session_id, term_id, gateway) VALUES ($1, $2, $3, $4, $5, $6, $11, $12, NOW(), FALSE, 'paystack', $7, 'pending', 'pending', $8, $9, $10, 'paystack')",
			studentDBID, studentRegNumber, studentClass, studentName, payerName, total, reference, req.FeeType, sessionID, termID, outstanding, chargeAmount,
		)
		return err
	}
	if err := insertPendingAttempt(); err != nil {
		// SQLSTATE 23505 here is the one-pending-attempt index (migration
		// 039) refusing a SECOND live attempt for this fee: a double click or
		// a second tab won the race between the retire above and this
		// insert. Retire the winner and retry once -- reconcilePayment can
		// still revive an abandoned row if Paystack confirms that money
		// moved, so retiring it cannot lose a payment, it only hands the
		// single live-attempt slot to this request. Any other error, or a
		// second failure, is a plain 500 as before.
		if !strings.Contains(err.Error(), "23505") {
			log.Printf("failed to create pending payment for student %d: %v", studentDBID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
			return
		}
		log.Printf("pending attempt race for student %d fee %q: retiring the competing attempt and retrying once", studentDBID, req.FeeType)
		if rerr := retirePendingAttempts(); rerr != nil {
			log.Printf("failed to retire the competing pending payment for student %d: %v", studentDBID, rerr)
			writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
			return
		}
		if err := insertPendingAttempt(); err != nil {
			log.Printf("failed to create pending payment for student %d after race retry: %v", studentDBID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
			return
		}
	}

	// Round rather than truncate when converting to kobo, and use the shared
	// conversion so this amount and the one VerifyPayment checks against are
	// computed identically. See helpers.NairaToKobo for why that matters.
	//
	// This is the ONLY naira-to-kobo conversion on this path. The figure it is
	// given is already the final one (base + school charge, combined once by
	// payableTotal), so nothing downstream multiplies by 100 again: the value
	// returned to the page as amount_kobo is this same variable, not a
	// re-derivation of it.
	amountKobo := helpers.NairaToKobo(total)
	if amountKobo <= 0 {
		writeJSONError(w, http.StatusBadRequest, "There is nothing outstanding for this fee")
		return
	}

	// accessCode is what Popup V2 needs. It is not a secret -- Paystack issues
	// it for this one transaction and it is useless without the public key --
	// but it is what lets the page open the checkout for the transaction THIS
	// server created instead of creating one of its own.
	// FEE/CHARGE SPLIT (Option A): when a charge subaccount is configured and
	// this transaction carries a school charge, the charge portion settles to
	// that subaccount -- bearing Paystack's processing fee -- and the main fee
	// settles intact to the main account. Verification/reconciliation are
	// untouched: Paystack still reports the transaction total, which is what
	// amount_paid was recorded as, so webhook and callback agree as before.
	// With no subaccount configured (or a zero charge) this is the plain
	// single-account initialize it has always been.
	metadata := map[string]interface{}{
		"student_id": studentDBID,
		"reg_number": studentRegNumber,
		"fee_type":   req.FeeType,
		"session_id": sessionID,
		"term_id":    termID,
	}
	subaccount := chargeSubaccountCode()
	chargeKobo := helpers.NairaToKobo(chargeAmount)
	splitApplied := false
	var authorizationURL, accessCode string
	if subaccount != "" && chargeKobo > 0 {
		metadata["paystack_split"] = "charge_subaccount_bearer"
		if splitter, ok := h.PaystackService.(splitPaystackClient); ok {
			authorizationURL, accessCode, err = splitter.InitializeTransactionWithSplit(studentEmail, amountKobo, reference, callbackURL, metadata, subaccount, chargeKobo)
			splitApplied = err == nil
		} else {
			err = fmt.Errorf("payment service does not support split initialization")
		}
	} else {
		authorizationURL, accessCode, err = h.PaystackService.InitializeTransaction(studentEmail, amountKobo, reference, callbackURL, metadata)
	}
	if err != nil {
		log.Printf("Paystack initialize failed for reference %s: %v", reference, err)
		// Not reflected: the error can be "PAYSTACK_SECRET_KEY is not
		// configured", or Paystack's own response body. See the note on the
		// verify path below.
		writeJSONError(w, http.StatusBadGateway,
			"Could not start the payment with Paystack. Please try again in a moment.")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		// Still returned, and still the address Paystack itself considers the
		// checkout for this transaction. The page falls back to it only if the
		// popup cannot be opened at all.
		"authorization_url": authorizationURL,
		// What Popup V2 opens with. resumeTransaction RESUMES the transaction
		// this server just created; it does not create a second one, so there is
		// exactly one Paystack transaction per click and the amount below is the
		// amount Paystack already holds.
		"access_code": accessCode,
		"reference":   reference,
		// The authoritative amount -- naira and the smallest currency unit. The
		// page prints these; it does not compute them, and it never sends an
		// amount back.
		"amount":      total,
		"amount_kobo": amountKobo,
		// The breakdown behind "amount", so the page can show the family --
		// and the school's records can state -- what was fee and what was the
		// school's charge. amount is outstanding + payment_charge, always.
		"outstanding":            outstanding,
		"payment_charge_percent": percent,
		"payment_charge":         chargeAmount,
		// True when the charge portion settles to the charge subaccount
		// (bearing Paystack's fee) and the main fee settles intact.
		"paystack_split_applied": splitApplied,
		"email":                  studentEmail,
		"public_key":             strings.TrimSpace(os.Getenv("PAYSTACK_PUBLIC_KEY")),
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

	newStatus, err := h.reconcilePayment(payment)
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
func (h *PaymentHandler) reconcilePayment(payment models.Payment) (string, error) {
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
	status, amountKobo, currency, rawResponse, err := h.PaystackService.VerifyTransaction(payment.PaymentReference)
	if err != nil {
		return "", err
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
	res, err := h.DB.Exec(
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
		if err := h.DB.QueryRow("SELECT payment_status FROM payments WHERE id = $1", payment.ID).Scan(&settled); err != nil {
			return "", fmt.Errorf("re-read settled payment: %w", err)
		}
		return settled, nil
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

// ---------------------------------------------------------------------------
// CASH PAYMENTS RECORDED BY THE OFFICE
// ---------------------------------------------------------------------------
//
// A family that pays at the school office in cash has no Paystack transaction
// for the school to verify, so without this path their fee stays outstanding
// and their result stays locked no matter how much cash they handed over. The
// admin records the cash here instead: one auditable payments row, written
// already 'success' + 'approved' (the admin recording it IS the approval),
// with payment_method/gateway 'cash', charge_amount 0 -- there is no gateway
// and no school charge on cash -- and fee_amount = the cash amount, so every
// balance sum that already exists settles it with no special case. The row is
// indistinguishable in effect from an approved Paystack payment, and carries
// its own reference (CASH-...) so it can be traced to the paper receipt.
//
// The amount is never trusted from the browser beyond this validation: it must
// be positive and no more than the fee's outstanding balance computed here
// from fee_structures, so an over-recording cannot push a balance negative or
// credit money that was not owed. Partial cash payments are fine: record what
// was handed over, and the remainder stays outstanding.

// StudentOutstandingForAdmin returns one student's fee breakdown for the
// active session/term, looked up by registration number. It exists for the
// office cash-payment form: the admin types a reg number, sees what is owed,
// and records cash against a specific fee. Admin only, on the route and here.
func (h *PaymentHandler) StudentOutstandingForAdmin(w http.ResponseWriter, r *http.Request) {
	if role, _ := middleware.RoleFromContext(r); role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}
	regNumber := strings.TrimSpace(r.URL.Query().Get("reg_number"))
	if regNumber == "" {
		writeJSONError(w, http.StatusBadRequest, "reg_number is required")
		return
	}

	var studentID int
	var fullName, studentClass, email string
	if err := h.DB.QueryRow("SELECT id, full_name, class, email FROM students WHERE reg_number = $1 AND status = 'active'", regNumber).
		Scan(&studentID, &fullName, &studentClass, &email); err != nil {
		writeJSONError(w, http.StatusNotFound, "No active student found with that registration number")
		return
	}

	sessionID, sessionName, err := helpers.ActiveAcademicSession(h.DB)
	if err != nil {
		writeAcademicLookupError(w, err, "cash payment lookup: active session lookup")
		return
	}
	termID, termName, err := helpers.ActiveTerm(h.DB, sessionID)
	if err != nil {
		writeAcademicLookupError(w, err, "cash payment lookup: active term lookup")
		return
	}

	rows, err := h.DB.Query(`
		SELECT fs.fee_type, fs.amount
		FROM fee_structures fs
		JOIN classes c ON c.id = fs.class_id
		WHERE c.name = $1 AND fs.session_id = $2 AND fs.term_id = $3
		ORDER BY fs.fee_type
	`, studentClass, sessionID, termID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to fetch fee structure")
		return
	}
	defer rows.Close()

	fees := make([]outstandingFee, 0)
	for rows.Next() {
		var fee outstandingFee
		if err := rows.Scan(&fee.FeeType, &fee.AmountDue); err != nil {
			writeRowsError(w, "student outstanding fees", err)
			return
		}
		fee.SessionID = sessionID
		fee.TermID = termID
		var paid, pending float64
		if err := h.DB.QueryRow(
			"SELECT COALESCE(SUM(fee_amount), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'success' AND approval_status = 'approved'",
			studentID, sessionID, termID, fee.FeeType,
		).Scan(&paid); err != nil {
			log.Printf("cash lookup: summing payments for fee %q: %v", fee.FeeType, err)
			writeJSONError(w, http.StatusInternalServerError, "Unable to calculate the fee balance. Please try again.")
			return
		}
		if err := h.DB.QueryRow(
			"SELECT COALESCE(SUM(fee_amount), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'success' AND approval_status = 'pending'",
			studentID, sessionID, termID, fee.FeeType,
		).Scan(&pending); err != nil {
			log.Printf("cash lookup: summing pending payments for fee %q: %v", fee.FeeType, err)
			writeJSONError(w, http.StatusInternalServerError, "Unable to calculate the fee balance. Please try again.")
			return
		}
		fee.AmountPaid = services.RoundToTwoDecimals(paid)
		fee.Outstanding = services.RoundToTwoDecimals(fee.AmountDue - paid)
		if fee.Outstanding < 0 {
			fee.Outstanding = 0
		}
		fee.PendingApproval = services.RoundToTwoDecimals(pending)
		fees = append(fees, fee)
	}
	if err := rows.Err(); err != nil {
		writeRowsError(w, "student outstanding fees", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"student": map[string]interface{}{
			"id":         studentID,
			"full_name":  fullName,
			"reg_number": regNumber,
			"class":      studentClass,
			"email":      email,
		},
		"session_name": sessionName,
		"term_name":    termName,
		"fees":         fees,
	})
}

// RecordCashPayment records money a family paid in cash at the office against
// one fee, settling that fee (in full or in part) immediately. Admin only, on
// the route and here. See the section comment above for the model.
func (h *PaymentHandler) RecordCashPayment(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || strings.TrimSpace(userID) == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if role, _ := middleware.RoleFromContext(r); role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}

	var req struct {
		StudentID int     `json:"student_id"`
		FeeType   string  `json:"fee_type"`
		Amount    float64 `json:"amount"`
		PaidBy    string  `json:"paid_by"`
		Reference string  `json:"reference"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	req.FeeType = strings.TrimSpace(req.FeeType)
	req.PaidBy = strings.TrimSpace(req.PaidBy)
	req.Reference = strings.TrimSpace(req.Reference)
	if req.StudentID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Select a student first")
		return
	}
	if req.FeeType == "" {
		writeJSONError(w, http.StatusBadRequest, "Fee type is required")
		return
	}
	amount := services.RoundToTwoDecimals(req.Amount)
	if amount <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Enter the amount received in cash")
		return
	}

	var studentName, studentEmail, studentClass, studentRegNumber string
	if err := h.DB.QueryRow("SELECT full_name, email, class, reg_number FROM students WHERE id = $1 AND status = 'active'", req.StudentID).
		Scan(&studentName, &studentEmail, &studentClass, &studentRegNumber); err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}

	sessionID, _, err := helpers.ActiveAcademicSession(h.DB)
	if err != nil {
		writeAcademicLookupError(w, err, "record cash payment: active session lookup")
		return
	}
	termID, _, err := helpers.ActiveTerm(h.DB, sessionID)
	if err != nil {
		writeAcademicLookupError(w, err, "record cash payment: active term lookup")
		return
	}

	var amountDue float64
	if err := h.DB.QueryRow(`
		SELECT fs.amount FROM fee_structures fs
		JOIN classes c ON c.id = fs.class_id
		WHERE c.name = $1 AND fs.session_id = $2 AND fs.term_id = $3 AND fs.fee_type = $4
	`, studentClass, sessionID, termID, req.FeeType).Scan(&amountDue); err != nil {
		writeJSONError(w, http.StatusBadRequest, "That fee type is not billed for this student's class this term")
		return
	}
	var paid float64
	if err := h.DB.QueryRow(
		"SELECT COALESCE(SUM(fee_amount), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'success' AND approval_status = 'approved'",
		req.StudentID, sessionID, termID, req.FeeType,
	).Scan(&paid); err != nil {
		log.Printf("record cash payment: summing payments: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Unable to calculate the fee balance. Please try again.")
		return
	}
	outstanding := services.RoundToTwoDecimals(amountDue - paid)
	if outstanding <= 0 {
		writeJSONError(w, http.StatusBadRequest, "This fee is already settled for the student")
		return
	}
	if amount > outstanding {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("Cash received (%s) exceeds the outstanding balance (%s) for this fee", helpers.FormatNaira(amount), helpers.FormatNaira(outstanding)))
		return
	}

	reference := req.Reference
	if reference == "" {
		reference = fmt.Sprintf("CASH-%d-%d-%d", req.StudentID, time.Now().UnixNano(), paymentRefSeq.Add(1))
	}
	if len(reference) > 100 {
		reference = reference[:100]
	}
	paidBy := req.PaidBy
	if paidBy == "" {
		paidBy = studentName
	}

	var paymentID int
	if err := h.DB.QueryRow(`
		INSERT INTO payments (student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, fee_amount, charge_amount, date_paid, payment_succeed, payment_method, payment_reference, payment_status, approval_status, approved_by, approved_at, fee_type, academic_session_id, term_id, gateway)
		VALUES ($1, $2, $3, $4, $5, $6, $6, 0, NOW(), TRUE, 'cash', $7, 'success', 'approved', $8, NOW(), $9, $10, $11, 'cash')
		RETURNING id
	`, req.StudentID, studentRegNumber, studentClass, studentName, paidBy, amount, reference, userID, req.FeeType, sessionID, termID).Scan(&paymentID); err != nil {
		log.Printf("record cash payment for student %d: %v", req.StudentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to record the cash payment")
		return
	}

	// The family gets the same branded receipt summary as an online payment.
	// A mail failure is logged and swallowed: the cash is recorded, and a mail
	// outage must not turn a recorded payment into a reported failure.
	payment := models.Payment{
		ID: paymentID, StudentID: req.StudentID, StudentRegNumber: studentRegNumber,
		StudentClass: studentClass, StudentName: studentName, PaidBy: paidBy,
		AmountPaid: amount, FeeAmount: amount, ChargeAmount: 0,
		DatePaid: time.Now(), PaymentSucceed: true, PaymentMethod: "cash",
		PaymentReference: reference, PaymentStatus: models.PaymentStatusSuccess,
		ApprovalStatus: models.PaymentApprovalApproved, FeeType: req.FeeType,
		AcademicSessionID: &sessionID, TermID: &termID, Gateway: "cash",
	}
	student := models.Student{ID: req.StudentID, FullName: studentName, Email: studentEmail, RegNumber: studentRegNumber, Class: studentClass}
	if err := notifyPaymentReceipt(h.DB, student, payment); err != nil {
		log.Printf("cash payment %s recorded but receipt notification failed: %v", reference, err)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":                paymentID,
		"message":           "Cash payment recorded. The fee balance has been updated.",
		"reference":         reference,
		"amount":            amount,
		"fee_type":          req.FeeType,
		"outstanding_after": services.RoundToTwoDecimals(outstanding - amount),
	})
}
