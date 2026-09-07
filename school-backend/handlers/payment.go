package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

type PaymentHandler struct {
	DB *sql.DB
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
	if err := h.DB.QueryRow("SELECT full_name, class, reg_number FROM students WHERE id = ?", studentPaymentIDToInt).Scan(&studentName, &studentClass, &studentRegNumber); err != nil {
		writeJSONError(w, http.StatusNotFound, "Student not found")
		return
	}
	payment.StudentID = studentPaymentIDToInt
	payment.StudentName = studentName
	payment.StudentClass = studentClass
	payment.StudentRegNumber = studentRegNumber
	payment.DatePaid = time.Now()
	payment.PaymentSucceed = false

	if _, err := h.DB.Exec("INSERT INTO payments (student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, approved_by, approved_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", payment.StudentID, payment.StudentRegNumber, payment.StudentClass, payment.StudentName, payment.PaidBy, payment.AmountPaid, payment.DatePaid, payment.PaymentSucceed, payment.PaymentMethod, "", nil); err != nil {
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
	query := "SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, approved_by, approved_at FROM payments"
	var args []interface{}
	if userID != "admin" {
		var role string
		if err := h.DB.QueryRow("SELECT role FROM students WHERE id = ?", userID).Scan(&role); err != nil || strings.ToLower(strings.TrimSpace(role)) != "admin" {
			query += " WHERE student_id = ?"
			args = append(args, userID)
		}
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
	var payment models.Payment
	if err := h.DB.QueryRow("SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, approved_by, approved_at FROM payments WHERE id = ?", studentID).Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.ApprovedBy, &payment.ApprovedAt); err != nil {
		http.Error(w, "Payment details not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(&payment)
}

func (h *PaymentHandler) UpdatePaymentStatus(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || strings.TrimSpace(userID) == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if userID != "admin" {
		var role string
		if err := h.DB.QueryRow("SELECT role FROM students WHERE id = ?", userID).Scan(&role); err != nil || strings.ToLower(strings.TrimSpace(role)) != "admin" {
			writeJSONError(w, http.StatusForbidden, "Forbidden")
			return
		}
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

	query := "UPDATE payments SET payment_succeed = ?, approved_by = '', approved_at = NULL WHERE id = ?"
	args := []interface{}{req.PaymentSucceed, paymentID}
	if req.PaymentSucceed {
		query = "UPDATE payments SET payment_succeed = ?, approved_by = 'admin', approved_at = NOW() WHERE id = ?"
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
		if err := h.DB.QueryRow("SELECT id, student_id, student_reg_number, student_class, student_name, paid_by, amount_paid, date_paid, payment_succeed, payment_method, approved_by, approved_at FROM payments WHERE id = ?", paymentID).Scan(&payment.ID, &payment.StudentID, &payment.StudentRegNumber, &payment.StudentClass, &payment.StudentName, &payment.PaidBy, &payment.AmountPaid, &payment.DatePaid, &payment.PaymentSucceed, &payment.PaymentMethod, &payment.ApprovedBy, &payment.ApprovedAt); err != nil {
			http.Error(w, "Payment details not found", http.StatusNotFound)
			return
		}
		var student models.Student
		if err := h.DB.QueryRow("SELECT id, full_name, email, reg_number FROM students WHERE id = ?", payment.StudentID).Scan(&student.ID, &student.FullName, &student.Email, &student.RegNumber); err != nil {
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
