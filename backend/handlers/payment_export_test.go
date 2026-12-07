package handlers

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPaymentExportRequiresAdminRole(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock database: %v", err)
	}
	defer db.Close()

	handler := &PaymentHandler{DB: db}

	for _, tc := range []struct {
		role       string
		wantStatus int
	}{
		{"student", http.StatusForbidden},
		{"parent", http.StatusForbidden},
		{"teacher", http.StatusForbidden},
		{"staff", http.StatusForbidden},
		{"", http.StatusForbidden},
	} {
		req := httptest.NewRequest("GET", "/admin/payments/export", nil)
		if tc.role != "" {
			req = middleware.WithAuthContext(req, "user-1", tc.role)
		}
		rec := httptest.NewRecorder()

		handler.ExportApprovedPayments(rec, req)

		if rec.Code != tc.wantStatus {
			t.Errorf("role %q got status %d, want %d", tc.role, rec.Code, tc.wantStatus)
		}
	}
}

func TestPaymentExportGeneratesValidCSV(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock database: %v", err)
	}
	defer db.Close()

	handler := &PaymentHandler{DB: db}

	loc, _ := time.LoadLocation("Africa/Lagos")
	if loc == nil {
		loc = time.FixedZone("WAT", 3600)
	}

	testDatePaid := time.Date(2026, 10, 28, 10, 45, 0, 0, time.UTC)
	testApprovedAt := time.Date(2026, 10, 28, 11, 30, 0, 0, time.UTC)

	// Columns matching SELECT in ExportApprovedPayments
	cols := []string{
		"id", "student_id", "student_reg_number", "student_class", "student_name",
		"paid_by", "amount_paid", "fee_amount", "charge_amount", "date_paid", "payment_method", "approved_by",
		"approved_at", "payment_reference", "payment_status", "approval_status",
		"fee_type", "avatar_path", "session_name", "term_name",
	}

	rows := sqlmock.NewRows(cols).
		AddRow(
			101, 12, "RCCU/2026/012", "Primary 4", "Daniel Okoh",
			"Chief Okoh", 45000.00, 43750.00, 1250.00, testDatePaid, "Paystack", "Admin",
			testApprovedAt, "REF-101-ABCD", "success", "approved",
			"Tuition Fee", "/static/uploads/avatars/student_12.jpg", "2026/2027", "First Term",
		).
		AddRow(
			102, 15, "RCCU/2026/015", "JSS 2", "=FormulaInjectionStudent",
			"Mrs. Injection", 35000.00, 35000.00, 0.00, testDatePaid, "bank_transfer", "Admin",
			testApprovedAt, "+REF-102-INJECT", "success", "approved",
			"-Discounted Fee", "", "2026/2027", "First Term",
		)

	mock.ExpectQuery(`SELECT .* FROM payments p .* WHERE p\.payment_status = 'success' AND p\.approval_status = 'approved'`).
		WillReturnRows(rows)

	req := httptest.NewRequest("GET", "/admin/payments/export?format=csv", nil)
	req = middleware.WithAuthContext(req, "admin-1", "admin")
	rec := httptest.NewRecorder()

	handler.ExportApprovedPayments(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d. Body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	contentType := rec.Header().Get("Content-Type")
	if !strings.Contains(contentType, "text/csv") {
		t.Errorf("expected Content-Type text/csv, got %q", contentType)
	}

	contentDisposition := rec.Header().Get("Content-Disposition")
	if !strings.Contains(contentDisposition, "attachment; filename=\"RCCU_Approved_Payments_") {
		t.Errorf("unexpected Content-Disposition: %q", contentDisposition)
	}

	bodyBytes := rec.Body.Bytes()

	// Verify UTF-8 BOM
	if !bytes.HasPrefix(bodyBytes, []byte("\xef\xbb\xbf")) {
		t.Errorf("expected body to begin with UTF-8 BOM")
	}

	// Parse CSV (strip BOM first)
	r := csv.NewReader(bytes.NewReader(bodyBytes[3:]))
	records, err := r.ReadAll()
	if err != nil {
		t.Fatalf("failed to parse generated CSV: %v", err)
	}

	if len(records) != 3 { // 1 header + 2 data rows
		t.Fatalf("expected 3 records, got %d", len(records))
	}

	headers := records[0]
	expectedHeaders := []string{
		"Student Profile Picture",
		"Student Full Name",
		"Student ID / Admission Number",
		"Student Class",
		"Payment Date",
		"Payment Time",
		"Payment Method",
		"Fee Amount",
		"School Payment Charge",
		"Amount Paid",
		"Payment Status",
		"Payment Reference",
		"Payment Description / Fee Type",
		"Academic Session",
		"Academic Term",
		"Approval Date",
		"Approved By",
	}

	for i, h := range expectedHeaders {
		if headers[i] != h {
			t.Errorf("header %d: got %q, want %q", i, headers[i], h)
		}
	}

	// Verify Row 1
	row1 := records[1]
	if row1[0] != "/static/uploads/avatars/student_12.jpg" {
		t.Errorf("row1 photo: got %q", row1[0])
	}
	if row1[1] != "Daniel Okoh" {
		t.Errorf("row1 name: got %q, want %q", row1[1], "Daniel Okoh")
	}
	if row1[2] != "RCCU/2026/012" {
		t.Errorf("row1 reg: got %q, want %q", row1[2], "RCCU/2026/012")
	}
	if row1[3] != "Primary 4" {
		t.Errorf("row1 class: got %q, want %q", row1[3], "Primary 4")
	}
	if row1[7] != "43750.00" {
		t.Errorf("row1 fee amount: got %q, want %q", row1[7], "43750.00")
	}
	if row1[8] != "1250.00" {
		t.Errorf("row1 charge amount: got %q, want %q", row1[8], "1250.00")
	}
	if row1[9] != "45000.00" {
		t.Errorf("row1 amount paid (total): got %q, want %q", row1[9], "45000.00")
	}
	if row1[10] != "Approved" {
		t.Errorf("row1 status: got %q, want %q", row1[10], "Approved")
	}
	if row1[11] != "REF-101-ABCD" {
		t.Errorf("row1 ref: got %q, want %q", row1[11], "REF-101-ABCD")
	}
	if row1[12] != "Tuition Fee" {
		t.Errorf("row1 fee_type: got %q, want %q", row1[12], "Tuition Fee")
	}
	if row1[13] != "2026/2027" {
		t.Errorf("row1 session: got %q, want %q", row1[13], "2026/2027")
	}
	if row1[14] != "First Term" {
		t.Errorf("row1 term: got %q, want %q", row1[14], "First Term")
	}
	if row1[16] != "Admin" {
		t.Errorf("row1 approved_by: got %q, want %q", row1[16], "Admin")
	}

	// Verify Formula Injection Sanitization on Row 2
	row2 := records[2]
	if row2[0] != "" {
		t.Errorf("row2 empty photo: got %q, want empty", row2[0])
	}
	// Name begins with '=', must be sanitized to "'=FormulaInjectionStudent"
	if row2[1] != "'=FormulaInjectionStudent" {
		t.Errorf("row2 sanitized formula name: got %q, want %q", row2[1], "'=FormulaInjectionStudent")
	}
	// Reference begins with '+', must be sanitized to "'+REF-102-INJECT"
	if row2[11] != "'+REF-102-INJECT" {
		t.Errorf("row2 sanitized formula reference: got %q, want %q", row2[11], "'+REF-102-INJECT")
	}
	// Fee type begins with '-', must be sanitized to "'-Discounted Fee"
	if row2[12] != "'-Discounted Fee" {
		t.Errorf("row2 sanitized fee_type: got %q, want %q", row2[12], "'-Discounted Fee")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled mock expectations: %v", err)
	}
}

func TestPaymentExportWithFilters(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock database: %v", err)
	}
	defer db.Close()

	handler := &PaymentHandler{DB: db}

	cols := []string{
		"id", "student_id", "student_reg_number", "student_class", "student_name",
		"paid_by", "amount_paid", "fee_amount", "charge_amount", "date_paid", "payment_method", "approved_by",
		"approved_at", "payment_reference", "payment_status", "approval_status",
		"fee_type", "avatar_path", "session_name", "term_name",
	}

	rows := sqlmock.NewRows(cols).
		AddRow(
			201, 20, "RCCU/2026/020", "SS 3", "Grace Unogwu",
			"Grace", 50000.00, 50000.00, 0.00, time.Now(), "card", "Admin",
			nil, "REF-201", "success", "approved",
			"Tuition Fee", "", "2026/2027", "Second Term",
		)

	// Verify that the query contains all filter conditions
	mock.ExpectQuery(`SELECT .* FROM payments p .* WHERE p\.payment_status = 'success' AND p\.approval_status = 'approved'` +
		` AND \(LOWER\(p\.student_name\) LIKE \$1 OR LOWER\(p\.student_reg_number\) LIKE \$1\)` +
		` AND LOWER\(p\.student_class\) = \$2` +
		` AND LOWER\(p\.payment_method\) = \$3` +
		` AND LOWER\(p\.fee_type\) = \$4` +
		` AND p\.academic_session_id = \$5` +
		` AND p\.term_id = \$6` +
		` AND p\.date_paid >= \$7` +
		` AND p\.date_paid <= \$8`).
		WithArgs(
			"%grace%",
			"ss 3",
			"card",
			"tuition fee",
			2,
			3,
			sqlmock.AnyArg(),
			sqlmock.AnyArg(),
		).
		WillReturnRows(rows)

	req := httptest.NewRequest("GET", "/admin/payments/export?search=Grace&class=SS+3&payment_method=card&fee_type=Tuition+Fee&session_id=2&term_id=3&date_from=2026-10-01&date_to=2026-10-31", nil)
	req = middleware.WithAuthContext(req, "admin-1", "admin")
	rec := httptest.NewRecorder()

	handler.ExportApprovedPayments(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d. Body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled mock expectations: %v", err)
	}
}

func TestPaymentExportZIPArchive(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock database: %v", err)
	}
	defer db.Close()

	handler := &PaymentHandler{DB: db}

	cols := []string{
		"id", "student_id", "student_reg_number", "student_class", "student_name",
		"paid_by", "amount_paid", "fee_amount", "charge_amount", "date_paid", "payment_method", "approved_by",
		"approved_at", "payment_reference", "payment_status", "approval_status",
		"fee_type", "avatar_path", "session_name", "term_name",
	}

	rows := sqlmock.NewRows(cols).
		AddRow(
			301, 30, "RCCU/2026/030", "Primary 1", "Ene Idoko",
			"Mr. Idoko", 25000.00, 25000.00, 0.00, time.Now(), "Paystack", "Admin",
			nil, "REF-301", "success", "approved",
			"Development Levy", "https://res.cloudinary.com/rccu/image/upload/avatar.jpg", "2026/2027", "First Term",
		)

	mock.ExpectQuery(`SELECT .* FROM payments p .* WHERE p\.payment_status = 'success' AND p\.approval_status = 'approved'`).
		WillReturnRows(rows)

	req := httptest.NewRequest("GET", "/admin/payments/export?format=zip", nil)
	req = middleware.WithAuthContext(req, "admin-1", "admin")
	rec := httptest.NewRecorder()

	handler.ExportApprovedPayments(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d. Body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	contentType := rec.Header().Get("Content-Type")
	if contentType != "application/zip" {
		t.Errorf("expected Content-Type application/zip, got %q", contentType)
	}

	// Verify valid zip archive
	bodyBytes := rec.Body.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(bodyBytes), int64(len(bodyBytes)))
	if err != nil {
		t.Fatalf("failed to parse output as ZIP archive: %v", err)
	}

	var foundCSV bool
	for _, f := range zr.File {
		if f.Name == "approved_payments.csv" {
			foundCSV = true
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("failed to open approved_payments.csv in ZIP: %v", err)
			}
			data, _ := io.ReadAll(rc)
			rc.Close()
			if !strings.Contains(string(data), "Ene Idoko") {
				t.Errorf("CSV in ZIP missing expected student: %s", string(data))
			}
		}
	}

	if !foundCSV {
		t.Errorf("ZIP archive did not contain approved_payments.csv")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled mock expectations: %v", err)
	}
}
