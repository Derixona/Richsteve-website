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

type PaymentHandler struct {
	DB *sql.DB
	// PaystackService talks to the Paystack Transactions API for
	// InitializePayment/VerifyPayment. It may be nil if Paystack has not
	// been wired up (e.g. in older deployments/tests), in which case those
	// two endpoints fail cleanly with a clear "not configured" error
	// instead of panicking.
	PaystackService *services.PaystackService
}

func (h *PaymentHandler) RecordPayment(w http.ResponseWriter, r *http.Request) {
	studentID, ok := middleware.UserIDFromContext(r)
	if !ok || strings.TrimSpace(studentID) == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	var payment models.Payment
	if err := json.NewDecoder(r.Body).Decode(&payment); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if payment.AmountPaid <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Amount must be greater than 0")
		return
	}
	if strings.TrimSpace(payment.PaidBy) == "" || strings.TrimSpace(payment.PaymentMethod) == "" {
		writeJSONError(w, http.StatusBadRequest, "Paid by and payment method are required")
		return
	}
	studentPaymentIDToInt, err := strconv.Atoi(studentID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid Student ID")
		return
	}
	var studentName, studentClass, studentRegNumber string
	if err := h.DB.QueryRow("SELECT full_name, class, reg_number FROM students WHERE id = $1", studentPaymentIDToInt).Scan(&studentName, &studentClass, &studentRegNumber); err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}
	payment.StudentID = studentPaymentIDToInt
	payment.StudentName = studentName
	payment.StudentClass = studentClass
	payment.StudentRegNumber = studentRegNumber
	payment.DatePaid = time.Now()
	payment.PaymentSucceed = false

	if _, err := h.DB.Exec("INSERT INTO payments (student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, approved_by, approved_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)", payment.StudentID, payment.StudentRegNumber, payment.StudentClass, payment.StudentName, payment.PaidBy, payment.AmountPaid, payment.DatePaid, payment.PaymentSucceed, payment.PaymentMethod, "", nil); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to update payment record")
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Payment record created successfully"})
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
	if err := h.DB.QueryRow("SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, approved_by, approved_at FROM payments WHERE id = $1", studentID).Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.ApprovedBy, &payment.ApprovedAt); err != nil {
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
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	termID, termName, err := helpers.ActiveTerm(h.DB, sessionID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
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
			log.Printf("Error scanning fee structure: %v", err)
			continue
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

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"session": map[string]interface{}{"id": sessionID, "name": sessionName},
		"term":    map[string]interface{}{"id": termID, "name": termName},
		"class":   studentClass,
		"fees":    fees,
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
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	termID, _, err := helpers.ActiveTerm(h.DB, sessionID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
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

	callbackURL := strings.TrimSpace(os.Getenv("APP_BASE_URL"))
	if callbackURL == "" {
		callbackURL = "http://localhost:9000"
	}
	callbackURL += "/student/payment"

	amountKobo := int64(outstanding * 100)
	authorizationURL, _, err := h.PaystackService.InitializeTransaction(studentEmail, amountKobo, reference, callbackURL, map[string]interface{}{
		"student_id": studentDBID,
		"reg_number": studentRegNumber,
		"fee_type":   req.FeeType,
		"session_id": sessionID,
		"term_id":    termID,
	})
	if err != nil {
		log.Printf("Paystack initialize failed for reference %s: %v", reference, err)
		writeJSONError(w, http.StatusBadGateway, "Failed to start payment with Paystack: "+err.Error())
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

	var payment models.Payment
	if err := h.DB.QueryRow(
		"SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, payment_reference, payment_status, fee_type FROM payments WHERE payment_reference = $1",
		reference,
	).Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.PaymentReference, &payment.PaymentStatus, &payment.FeeType); err != nil {
		writeJSONError(w, http.StatusNotFound, "Payment not found")
		return
	}

	if !canAccessStudent(h.DB, r, strconv.Itoa(payment.StudentID)) {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}

	// Already resolved -- return the existing authoritative state without
	// re-verifying or re-notifying anyone.
	if payment.PaymentStatus == models.PaymentStatusSuccess || payment.PaymentStatus == models.PaymentStatusFailed {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{"payment_status": payment.PaymentStatus, "amount_paid": payment.AmountPaid, "reference": payment.PaymentReference})
		return
	}

	status, amountKobo, _, rawResponse, err := h.PaystackService.VerifyTransaction(reference)
	if err != nil {
		log.Printf("Paystack verify failed for reference %s: %v", reference, err)
		writeJSONError(w, http.StatusBadGateway, "Failed to verify payment with Paystack: "+err.Error())
		return
	}

	amountNaira := float64(amountKobo) / 100
	newStatus := models.PaymentStatusFailed
	if status == "success" {
		// The amount Paystack confirms must match what we expected to charge
		// -- guards against any tampering between initialize and verify.
		if amountNaira != payment.AmountPaid {
			log.Printf("Payment amount mismatch for reference %s: expected %.2f, Paystack reports %.2f", reference, payment.AmountPaid, amountNaira)
			newStatus = models.PaymentStatusFailed
		} else {
			newStatus = models.PaymentStatusSuccess
		}
	} else if status == "abandoned" {
		newStatus = models.PaymentStatusAbandoned
	}

	succeeded := newStatus == models.PaymentStatusSuccess
	if _, err := h.DB.Exec(
		"UPDATE payments SET payment_status = $1, payment_succeed = $2, verified_at = NOW(), gateway_response = $3, approved_by = $4, approved_at = $5 WHERE id = $6",
		newStatus, succeeded, rawResponse, sqlNullableApprovedBy(succeeded), sqlNullableApprovedAt(succeeded), payment.ID,
	); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to record payment verification")
		return
	}

	if succeeded {
		var student models.Student
		if err := h.DB.QueryRow("SELECT id, full_name, email, reg_number FROM students WHERE id = $1", payment.StudentID).Scan(&student.ID, &student.FullName, &student.Email, &student.RegNumber); err == nil {
			payment.PaymentSucceed = true
			body := fmt.Sprintf("Dear %s,\n\nYour payment of %.2f (%s) was successful.\nReference: %s\n\nThank you.\n\nRegards,\nRichsteve Academy", student.FullName, payment.AmountPaid, payment.FeeType, reference)
			if err := helpers.NotifyStudentAndParent(h.DB, student, "Payment Successful", body); err != nil {
				log.Printf("Warning: payment receipt notification failed: %v", err)
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{"payment_status": newStatus, "amount_paid": payment.AmountPaid, "reference": reference})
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

	query := "UPDATE payments SET payment_succeed = $1, approved_by = '', approved_at = NULL WHERE id = $2"
	args := []interface{}{req.PaymentSucceed, paymentID}
	if req.PaymentSucceed {
		query = "UPDATE payments SET payment_succeed = $1, approved_by = 'admin', approved_at = NOW() WHERE id = $2"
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
		if err := h.DB.QueryRow("SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, approved_by, approved_at FROM payments WHERE id = $1", paymentID).Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.ApprovedBy, &payment.ApprovedAt); err != nil {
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
