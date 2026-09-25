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

type PaymentHandler struct {
	DB *sql.DB
	// PaystackService talks to the Paystack Transactions API for
	// InitializePayment/VerifyPayment/PaystackWebhook. It may be nil if
	// Paystack has not been wired up (e.g. in older deployments/tests), in
	// which case those endpoints fail cleanly with a clear "not configured"
	// error instead of panicking.
	PaystackService paystackClient
}

func (h *PaymentHandler) GetAllPayment(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || strings.TrimSpace(userID) == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	role, _ := middleware.RoleFromContext(r)
	query := "SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, approved_by, approved_at FROM payments"
	var args []interface{}
	switch role {
	case "admin", "staff":
		// Admins and staff can see every payment.
	case "parent":
		query += " WHERE student_id IN (SELECT student_id FROM parent_children WHERE parent_id = $1)"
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
		if err := rows.Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.ApprovedBy, &payment.ApprovedAt); err != nil {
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

	var payment models.Payment
	if err := h.DB.QueryRow("SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, COALESCE(approved_by, ''), approved_at FROM payments WHERE id = $1", studentID).Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.ApprovedBy, &payment.ApprovedAt); err != nil {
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
		if err := h.DB.QueryRow(
			"SELECT COALESCE(SUM(amount_paid), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'success'",
			studentDBID, sessionID, termID, fee.FeeType,
		).Scan(&paid); err != nil {
			log.Printf("Error summing payments for fee %q: %v", fee.FeeType, err)
		}
		fee.AmountPaid = paid
		fee.Outstanding = fee.AmountDue - paid
		if fee.Outstanding < 0 {
			fee.Outstanding = 0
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
	totalDue, totalPaid := 0.0, 0.0
	for _, fee := range fees {
		totalDue += fee.AmountDue
		totalPaid += fee.AmountPaid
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
		"status":      string(feeStatus),
		"status_text": services.FeeStatusLabel(feeStatus),
		"total_due":   services.RoundToTwoDecimals(totalDue),
		"total_paid":  services.RoundToTwoDecimals(totalPaid),
		"outstanding": outstanding,
	})
}

// InitializePayment starts a Paystack transaction for a specific fee owed
// by the logged-in student. The amount is NEVER taken from the request --
// it is always computed server-side from fee_structures minus whatever has
// already been paid successfully, so the browser cannot manipulate it.
func (h *PaymentHandler) InitializePayment(w http.ResponseWriter, r *http.Request) {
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
		FeeType string `json:"fee_type"`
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
		"SELECT COALESCE(SUM(amount_paid), 0) FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'success'",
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

	// Guard against a student opening two payment attempts for the same fee
	// at once: reuse a still-pending reference if one already exists and is
	// recent, instead of creating an unbounded number of pending rows.
	var existingReference string
	_ = h.DB.QueryRow(
		"SELECT payment_reference FROM payments WHERE student_id = $1 AND academic_session_id = $2 AND term_id = $3 AND fee_type = $4 AND payment_status = 'pending' AND date_paid > NOW() - INTERVAL '30 minutes' ORDER BY id DESC LIMIT 1",
		studentDBID, sessionID, termID, req.FeeType,
	).Scan(&existingReference)

	reference := existingReference
	if reference == "" {
		reference = fmt.Sprintf("RCCU-%d-%d", studentDBID, time.Now().UnixNano())
		if _, err := h.DB.Exec(
			"INSERT INTO payments (student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, payment_reference, payment_status, fee_type, academic_session_id, term_id, gateway) VALUES ($1, $2, $3, $4, $5, $6, NOW(), FALSE, 'paystack', $7, 'pending', $8, $9, $10, 'paystack')",
			studentDBID, studentRegNumber, studentClass, studentName, studentName, outstanding, reference, req.FeeType, sessionID, termID,
		); err != nil {
			log.Printf("failed to create pending payment for student %d: %v", studentDBID, err)
			writeJSONError(w, http.StatusInternalServerError, "Failed to start payment")
			return
		}
	}

	// Where Paystack sends the student after they pay. In any real deployment
	// APP_BASE_URL must be set: Paystack has to reach this URL from the public
	// internet, so the localhost fallback below only ever works in development.
	// When it is used, it at least points at the port this server actually
	// listens on (helpers.ServerPort), rather than a hard-coded port that
	// happened to differ from it.
	baseURL := strings.TrimSpace(os.Getenv("APP_BASE_URL"))
	if baseURL == "" {
		baseURL = helpers.LocalBaseURL()
		log.Printf("Warning: APP_BASE_URL is not set; using %s for the Paystack callback. "+
			"Set APP_BASE_URL to the public origin before taking live payments.", baseURL)
	}
	callbackURL := strings.TrimRight(baseURL, "/") + "/student/payment"

	// Round rather than truncate when converting to kobo, and use the shared
	// conversion so this amount and the one VerifyPayment checks against are
	// computed identically. See helpers.NairaToKobo for why that matters.
	amountKobo := helpers.NairaToKobo(outstanding)
	if amountKobo <= 0 {
		writeJSONError(w, http.StatusBadRequest, "There is nothing outstanding for this fee")
		return
	}

	authorizationURL, _, err := h.PaystackService.InitializeTransaction(studentEmail, amountKobo, reference, callbackURL, map[string]interface{}{
		"student_id": studentDBID,
		"reg_number": studentRegNumber,
		"fee_type":   req.FeeType,
		"session_id": sessionID,
		"term_id":    termID,
	})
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
		"authorization_url": authorizationURL,
		"reference":         reference,
		"amount":            outstanding,
		"public_key":        strings.TrimSpace(os.Getenv("PAYSTACK_PUBLIC_KEY")),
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
	res, err := h.DB.Exec(
		"UPDATE payments SET payment_status = $1, payment_succeed = $2, verified_at = NOW(), gateway_response = $3, approved_by = $4, approved_at = $5 WHERE id = $6 AND payment_status NOT IN ('success', 'failed')",
		newStatus, succeeded, rawResponse, sqlNullableApprovedBy(succeeded), sqlNullableApprovedAt(succeeded), payment.ID,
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
		// Their result is the one that was recorded and they have already sent
		// the receipt, so this call must not send a second one -- it reports
		// the status that actually won.
		var settled string
		if err := h.DB.QueryRow("SELECT payment_status FROM payments WHERE id = $1", payment.ID).Scan(&settled); err != nil {
			return "", fmt.Errorf("re-read settled payment: %w", err)
		}
		return settled, nil
	}

	if succeeded {
		h.notifyPaymentSuccess(payment)
	}

	return newStatus, nil
}

// notifyPaymentSuccess sends the receipt. It is called only by the one caller
// that actually moved the payment into 'success', so a payment produces exactly
// one notification no matter how many webhooks or callback requests arrive.
//
// A failure here is logged and swallowed on purpose: the money is recorded in
// PostgreSQL by the time this runs, and turning a mail outage into a failed
// payment would be a far worse outcome than a receipt that never arrived.
func (h *PaymentHandler) notifyPaymentSuccess(payment models.Payment) {
	var student models.Student
	if err := h.DB.QueryRow("SELECT id, full_name, email, reg_number FROM students WHERE id = $1", payment.StudentID).Scan(&student.ID, &student.FullName, &student.Email, &student.RegNumber); err != nil {
		log.Printf("Warning: could not load student %d to send a payment receipt for reference %s: %v", payment.StudentID, payment.PaymentReference, err)
		return
	}
	body := fmt.Sprintf("Dear %s,\n\nYour payment of %.2f (%s) was successful.\nReference: %s\n\nThank you.\n\nRegards,\nRichsteve Academy", student.FullName, payment.AmountPaid, payment.FeeType, payment.PaymentReference)
	// Sent through the package's mail seam (see handlers/registration.go) rather
	// than straight to helpers.NotifyStudentAndParent, so a test can count the
	// receipts. Counting them is the only way to prove the property that matters
	// most here: one payment produces exactly one receipt, however many webhooks
	// or callback requests arrive for it.
	if err := notifyStudentAndParent(h.DB, student, "Payment Successful", body); err != nil {
		log.Printf("Warning: payment receipt notification failed: %v", err)
	}
}

func sqlNullableApprovedBy(success bool) interface{} {
	if success {
		return "paystack"
	}
	return ""
}

func sqlNullableApprovedAt(success bool) interface{} {
	if success {
		return time.Now()
	}
	return nil
}

func (h *PaymentHandler) UpdatePaymentStatus(w http.ResponseWriter, r *http.Request) {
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
		PaymentSucceed bool `json:"payment_succeed"`
	}
	paymentID := mux.Vars(r)["id"]
	if paymentID == "" {
		paymentID = r.URL.Query().Get("id")
	}
	if paymentID == "" {
		http.Error(w, "Payment ID is required", http.StatusBadRequest)
		return
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// payment_status moves in lockstep with payment_succeed.
	//
	// This is not decoration. Migration 010 declares payment_status the
	// authoritative, server-set state of a transaction, and every balance
	// calculation filters on it -- GetOutstandingFees and InitializePayment both
	// sum only rows WHERE payment_status = 'success'. Setting payment_succeed
	// alone left the row at 'pending', so approving a payment here showed
	// "Approved" in the office's payment list while the student's outstanding
	// balance did not move at all: they still appeared to owe the full amount
	// and could pay the same fee a second time.
	query := "UPDATE payments SET payment_succeed = $1, payment_status = 'failed', approved_by = '', approved_at = NULL WHERE id = $2"
	args := []interface{}{req.PaymentSucceed, paymentID}
	if req.PaymentSucceed {
		query = "UPDATE payments SET payment_succeed = $1, payment_status = 'success', approved_by = 'admin', approved_at = NOW() WHERE id = $2"
	}
	result, err := h.DB.Exec(query, args...)
	if err != nil {
		http.Error(w, "Payments details Not Found", http.StatusNotFound)
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		http.Error(w, "Payment details not found", http.StatusNotFound)
		return
	}
	if req.PaymentSucceed {
		var payment models.Payment
		if err := h.DB.QueryRow("SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, COALESCE(approved_by, ''), approved_at FROM payments WHERE id = $1", paymentID).Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.ApprovedBy, &payment.ApprovedAt); err != nil {
			http.Error(w, "Payment details not found", http.StatusNotFound)
			return
		}
		var student models.Student
		if err := h.DB.QueryRow("SELECT id, full_name, email, reg_number FROM students WHERE id = $1", payment.StudentID).Scan(&student.ID, &student.FullName, &student.Email, &student.RegNumber); err != nil {
			http.Error(w, "Student details not found", http.StatusNotFound)
			return
		}
		status := "failed"
		if payment.PaymentSucceed {
			status = "successful"
		}
		body := fmt.Sprintf("Dear %s,\n\nYour payment of %.2f is %s.\nPayment method: %s\n\nRegards,\nRichsteve Academy", student.FullName, payment.AmountPaid, status, payment.PaymentMethod)
		if err := helpers.NotifyStudentAndParent(h.DB, student, "Payment Update", body); err != nil {
			log.Printf("Warning: payment notification failed: %v", err)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Payment status updated successfully"})
}
