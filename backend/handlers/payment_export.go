package handlers

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"school-backend/middleware"
)

// paymentExportRecord encapsulates all fields required for the approved payments export.
type paymentExportRecord struct {
	ID               int
	StudentID        int
	StudentRegNumber string
	StudentClass     string
	StudentName      string
	PaidBy           string
	AmountPaid       float64
	// FeeAmount and ChargeAmount split AmountPaid (migration 038): the fee
	// portion that settles the student's fee, and the school payment charge
	// portion. Both are exported so the bursar's sheet reconciles by parts,
	// not just by total.
	FeeAmount        float64
	ChargeAmount     float64
	DatePaid         time.Time
	PaymentMethod    string
	ApprovedBy       string
	ApprovedAt       *time.Time
	PaymentReference string
	PaymentStatus    string
	ApprovalStatus   string
	FeeType          string
	AvatarPath       string
	AcademicSession  string
	AcademicTerm     string
}

// sanitizeCSVCell shields against spreadsheet formula injection (CSV Injection).
// If a cell begins with '=', '+', '-', '@', '\t', or '\r', it prepends a single quote.
func sanitizeCSVCell(val string) string {
	val = strings.TrimSpace(val)
	if val == "" {
		return ""
	}
	switch val[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + val
	default:
		return val
	}
}

// ExportApprovedPayments streams a CSV or ZIP export of approved school fee payments.
// Access is strictly restricted to authenticated administrators.
func (h *PaymentHandler) ExportApprovedPayments(w http.ResponseWriter, r *http.Request) {
	// 1. Role Authorization: Only Main Admin may export payments.
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Only administrators can export payment records")
		return
	}

	// 2. School Timezone: Default to Africa/Lagos (West Africa Time, UTC+1).
	loc, err := time.LoadLocation("Africa/Lagos")
	if err != nil {
		loc = time.FixedZone("WAT", 1*60*60)
	}

	q := r.URL.Query()
	format := strings.ToLower(strings.TrimSpace(q.Get("format")))
	if format == "" {
		format = "csv"
	}
	if format != "csv" && format != "zip" {
		writeJSONError(w, http.StatusBadRequest, "Invalid export format. Must be 'csv' or 'zip'")
		return
	}

	// 3. Build Dynamic Filtering Query
	// CRITICAL: Always restrict to verified, approved payments.
	query := `
		SELECT 
			p.id,
			p.student_id,
			COALESCE(p.student_reg_number, ''),
			COALESCE(p.student_class, ''),
			COALESCE(p.student_name, ''),
			COALESCE(p.paid_by, ''),
			p.amount_paid,
			p.fee_amount,
			p.charge_amount,
			p.date_paid,
			COALESCE(p.payment_method, ''),
			COALESCE(p.approved_by, ''),
			p.approved_at,
			COALESCE(p.payment_reference, ''),
			COALESCE(p.payment_status, ''),
			COALESCE(p.approval_status, ''),
			COALESCE(p.fee_type, ''),
			COALESCE(s.avatar_path, ''),
			COALESCE(sess.name, ''),
			COALESCE(t.name, '')
		FROM payments p
		LEFT JOIN students s ON p.student_id = s.id
		LEFT JOIN academic_sessions sess ON p.academic_session_id = sess.id
		LEFT JOIN terms t ON p.term_id = t.id
		WHERE p.payment_status = 'success' AND p.approval_status = 'approved'`

	var args []interface{}

	// Filter: Search (Student name or Reg Number)
	if search := strings.TrimSpace(q.Get("search")); search != "" {
		args = append(args, "%"+strings.ToLower(search)+"%")
		query += fmt.Sprintf(" AND (LOWER(p.student_name) LIKE $%d OR LOWER(p.student_reg_number) LIKE $%d)", len(args), len(args))
	}

	// Filter: Class
	if class := strings.TrimSpace(q.Get("class")); class != "" {
		args = append(args, strings.ToLower(class))
		query += fmt.Sprintf(" AND LOWER(p.student_class) = $%d", len(args))
	}

	// Filter: Payment Method
	if method := strings.TrimSpace(q.Get("payment_method")); method != "" {
		args = append(args, strings.ToLower(method))
		query += fmt.Sprintf(" AND LOWER(p.payment_method) = $%d", len(args))
	}

	// Filter: Fee Type
	if feeType := strings.TrimSpace(q.Get("fee_type")); feeType != "" {
		args = append(args, strings.ToLower(feeType))
		query += fmt.Sprintf(" AND LOWER(p.fee_type) = $%d", len(args))
	}

	// Filter: Academic Session ID
	if sessIDStr := strings.TrimSpace(q.Get("session_id")); sessIDStr != "" {
		if sessID, err := strconv.Atoi(sessIDStr); err == nil && sessID > 0 {
			args = append(args, sessID)
			query += fmt.Sprintf(" AND p.academic_session_id = $%d", len(args))
		}
	}

	// Filter: Term ID
	if termIDStr := strings.TrimSpace(q.Get("term_id")); termIDStr != "" {
		if termID, err := strconv.Atoi(termIDStr); err == nil && termID > 0 {
			args = append(args, termID)
			query += fmt.Sprintf(" AND p.term_id = $%d", len(args))
		}
	}

	// Filter: Date Range (from / to)
	if dateFrom := strings.TrimSpace(q.Get("date_from")); dateFrom != "" {
		if tFrom, err := time.ParseInLocation("2006-01-02", dateFrom, loc); err == nil {
			args = append(args, tFrom)
			query += fmt.Sprintf(" AND p.date_paid >= $%d", len(args))
		}
	}

	if dateTo := strings.TrimSpace(q.Get("date_to")); dateTo != "" {
		if tTo, err := time.ParseInLocation("2006-01-02", dateTo, loc); err == nil {
			// Extend to end of day 23:59:59.999
			tTo = tTo.Add(24*time.Hour - time.Nanosecond)
			args = append(args, tTo)
			query += fmt.Sprintf(" AND p.date_paid <= $%d", len(args))
		}
	}

	// Stable ordering: chronological by date_paid descending, then by primary key id descending
	query += " ORDER BY p.date_paid DESC, p.id DESC"

	// 4. Query Database
	rows, err := h.DB.Query(query, args...)
	if err != nil {
		// Logged, not returned: a driver error can name tables, columns and
		// values, and an export response body is not the place for the schema.
		log.Printf("payment export query failed: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "The payment export could not be prepared. Please try again.")
		return
	}
	defer rows.Close()

	var records []paymentExportRecord
	for rows.Next() {
		var rec paymentExportRecord
		var approvedAt sql.NullTime
		if err := rows.Scan(
			&rec.ID,
			&rec.StudentID,
			&rec.StudentRegNumber,
			&rec.StudentClass,
			&rec.StudentName,
			&rec.PaidBy,
			&rec.AmountPaid,
			&rec.FeeAmount,
			&rec.ChargeAmount,
			&rec.DatePaid,
			&rec.PaymentMethod,
			&rec.ApprovedBy,
			&approvedAt,
			&rec.PaymentReference,
			&rec.PaymentStatus,
			&rec.ApprovalStatus,
			&rec.FeeType,
			&rec.AvatarPath,
			&rec.AcademicSession,
			&rec.AcademicTerm,
		); err != nil {
			log.Printf("payment export scan failed: %v", err)
			writeJSONError(w, http.StatusInternalServerError, "The payment export could not be prepared. Please try again.")
			return
		}
		if approvedAt.Valid {
			rec.ApprovedAt = &approvedAt.Time
		}
		records = append(records, rec)
	}

	if err := rows.Err(); err != nil {
		log.Printf("payment export read failed: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "The payment export could not be prepared. Please try again.")
		return
	}

	// 5. Generate Output
	now := time.Now().In(loc)
	dateStamp := now.Format("2006-01-02")

	// Standard CSV Headers
	headers := []string{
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

	if format == "zip" {
		// ZIP Export: includes approved_payments.csv and photos/ folder
		filename := fmt.Sprintf("RCCU_Approved_Payments_%s.zip", dateStamp)
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))

		zw := zip.NewWriter(w)
		defer zw.Close()

		var csvBuf bytes.Buffer
		// UTF-8 BOM
		csvBuf.WriteString("\xef\xbb\xbf")
		cw := csv.NewWriter(&csvBuf)
		if err := cw.Write(headers); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to write CSV headers")
			return
		}

		uploadsRoot := UploadsDir()

		for _, rec := range records {
			photoRef := ""
			if rec.AvatarPath != "" {
				if strings.HasPrefix(rec.AvatarPath, "http://") || strings.HasPrefix(rec.AvatarPath, "https://") {
					photoRef = rec.AvatarPath
				} else {
					cleanPath := strings.TrimPrefix(rec.AvatarPath, "/static/uploads/")
					cleanPath = strings.TrimPrefix(cleanPath, "uploads/")
					localPath := filepath.Join(uploadsRoot, cleanPath)

					if fi, err := os.Stat(localPath); err == nil && !fi.IsDir() {
						baseName := filepath.Base(cleanPath)
						zipPhotoName := fmt.Sprintf("photos/student_%d_%s", rec.StudentID, baseName)
						photoRef = zipPhotoName

						// Write photo file into zip
						if photoData, err := os.ReadFile(localPath); err == nil {
							if pw, err := zw.Create(zipPhotoName); err == nil {
								_, _ = pw.Write(photoData)
							}
						}
					} else {
						// Store safe URL/path reference if local file is missing
						photoRef = rec.AvatarPath
					}
				}
			}

			row := formatExportCSVRow(rec, loc, photoRef)
			_ = cw.Write(row)
		}
		cw.Flush()

		// Write approved_payments.csv to zip
		csvZipEntry, err := zw.Create("approved_payments.csv")
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to create CSV in ZIP")
			return
		}
		if _, err := io.Copy(csvZipEntry, &csvBuf); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to write CSV data into ZIP")
			return
		}
		return
	}

	// Default CSV Export
	filename := fmt.Sprintf("RCCU_Approved_Payments_%s.csv", dateStamp)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))

	// Prepend UTF-8 BOM
	if _, err := w.Write([]byte("\xef\xbb\xbf")); err != nil {
		return
	}

	cw := csv.NewWriter(w)
	if err := cw.Write(headers); err != nil {
		return
	}

	for _, rec := range records {
		photoRef := ""
		if rec.AvatarPath != "" {
			if strings.HasPrefix(rec.AvatarPath, "http://") || strings.HasPrefix(rec.AvatarPath, "https://") {
				photoRef = rec.AvatarPath
			} else if strings.HasPrefix(rec.AvatarPath, "/") {
				photoRef = rec.AvatarPath
			} else {
				photoRef = "/static/uploads/" + strings.TrimPrefix(rec.AvatarPath, "uploads/")
			}
		}

		row := formatExportCSVRow(rec, loc, photoRef)
		if err := cw.Write(row); err != nil {
			return
		}
	}
	cw.Flush()
}

// formatExportCSVRow formats a single payment record into sanitized CSV columns.
func formatExportCSVRow(rec paymentExportRecord, loc *time.Location, photoRef string) []string {
	paidTime := rec.DatePaid.In(loc)
	paymentDate := paidTime.Format("02/01/2006")
	paymentClock := paidTime.Format("03:04 PM")

	approvalDate := ""
	if rec.ApprovedAt != nil {
		approvalDate = rec.ApprovedAt.In(loc).Format("02/01/2006 03:04 PM")
	}

	method := rec.PaymentMethod
	if method == "" {
		method = "Paystack"
	}

	feeType := rec.FeeType
	if feeType == "" {
		feeType = "School Fees"
	}

	amountStr := fmt.Sprintf("%.2f", rec.AmountPaid)
	feeAmountStr := fmt.Sprintf("%.2f", rec.FeeAmount)
	chargeAmountStr := fmt.Sprintf("%.2f", rec.ChargeAmount)

	statusStr := "Approved"
	if rec.ApprovalStatus == "approved" {
		statusStr = "Approved"
	} else if rec.ApprovalStatus != "" {
		statusStr = rec.ApprovalStatus
	}

	return []string{
		sanitizeCSVCell(photoRef),
		sanitizeCSVCell(rec.StudentName),
		sanitizeCSVCell(rec.StudentRegNumber),
		sanitizeCSVCell(rec.StudentClass),
		sanitizeCSVCell(paymentDate),
		sanitizeCSVCell(paymentClock),
		sanitizeCSVCell(method),
		sanitizeCSVCell(feeAmountStr),
		sanitizeCSVCell(chargeAmountStr),
		sanitizeCSVCell(amountStr),
		sanitizeCSVCell(statusStr),
		sanitizeCSVCell(rec.PaymentReference),
		sanitizeCSVCell(feeType),
		sanitizeCSVCell(rec.AcademicSession),
		sanitizeCSVCell(rec.AcademicTerm),
		sanitizeCSVCell(approvalDate),
		sanitizeCSVCell(rec.ApprovedBy),
	}
}
