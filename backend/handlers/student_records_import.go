package handlers

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"school-backend/helpers"
	"school-backend/middleware"
)

type studentImportRow struct {
	FullName  string `json:"full_name"`
	RegNumber string `json:"reg_number"`
	Class     string `json:"class"`
	Session   string `json:"session"`
	Gender    string `json:"gender"`
}

func parseStudentRecords(text string) ([]studentImportRow, error) {
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("CSV needs a header and at least one student")
	}
	columns := map[string]int{}
	for i, key := range header {
		key = strings.ToLower(strings.TrimSpace(key))
		if _, ok := columns[key]; ok {
			return nil, fmt.Errorf("duplicate CSV column %s", key)
		}
		switch key {
		case "full_name", "reg_number", "class", "session", "gender":
		default:
			return nil, fmt.Errorf("unsupported CSV column %q: use full_name,reg_number,class,session and optional gender only; student passport and document uploads are disabled", key)
		}
		columns[key] = i
	}
	for _, key := range []string{"full_name", "reg_number", "class", "session"} {
		if _, ok := columns[key]; !ok {
			return nil, fmt.Errorf("missing column %s", key)
		}
	}
	rows := []studentImportRow{}
	seen := map[string]bool{}
	for {
		values, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("invalid CSV row %d", len(rows)+2)
		}
		get := func(key string) string {
			index, ok := columns[key]
			if !ok {
				return ""
			}
			return strings.TrimSpace(values[index])
		}
		row := studentImportRow{get("full_name"), get("reg_number"), get("class"), get("session"), strings.ToLower(get("gender"))}
		if len(row.FullName) < 2 || len(row.FullName) > 150 || len(row.RegNumber) < 1 || len(row.RegNumber) > 50 || row.Class == "" || row.Session == "" {
			return nil, fmt.Errorf("row %d: name, admission number, class and session are required within their length limits", len(rows)+2)
		}
		if row.Gender != "" && row.Gender != "male" && row.Gender != "female" {
			return nil, fmt.Errorf("row %d: gender must be male, female or blank", len(rows)+2)
		}
		key := strings.ToLower(row.RegNumber)
		if seen[key] {
			return nil, fmt.Errorf("duplicate admission number %s", row.RegNumber)
		}
		seen[key] = true
		rows = append(rows, row)
		if len(rows) > 500 {
			return nil, fmt.Errorf("import at most 500 students per file")
		}
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("CSV contains no students")
	}
	return rows, nil
}

// The same validated transaction implements manual creation (a one-row CSV)
// and bulk import. No login, parent link, activation mail or password is issued.
func (h *StudentHandler) ImportRecords(w http.ResponseWriter, r *http.Request) {
	if !middleware.IsAdminOrAdminStaff(r) {
		writeJSONError(w, 403, "Forbidden")
		return
	}
	var req struct {
		CSV     string `json:"csv"`
		Confirm bool   `json:"confirm"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req) != nil {
		writeJSONError(w, 400, "Upload a CSV under 1 MB")
		return
	}
	records, err := parseStudentRecords(req.CSV)
	if err != nil {
		writeJSONError(w, 400, err.Error())
		return
	}
	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSONError(w, 500, "Student import unavailable")
		return
	}
	defer tx.Rollback()
	// All office import writers share this transaction lock, including previews.
	// Re-read duplicates under the lock before confirmation, not from browser preview.
	if _, err := tx.ExecContext(r.Context(), "SELECT pg_advisory_xact_lock(74103801)"); err != nil {
		writeJSONError(w, 500, "Student import unavailable")
		return
	}
	classes := map[string]bool{}
	sessions := map[string]bool{}
	existing := map[string]bool{}
	for _, lookup := range []struct {
		query string
		dest  map[string]bool
	}{{"SELECT name FROM classes", classes}, {"SELECT name FROM academic_sessions", sessions}, {"SELECT LOWER(reg_number) FROM students", existing}} {
		rows, err := tx.QueryContext(r.Context(), lookup.query)
		if err != nil {
			writeJSONError(w, 500, "Unable to validate student records")
			return
		}
		for rows.Next() {
			var value string
			if rows.Scan(&value) != nil {
				rows.Close()
				writeJSONError(w, 500, "Unable to validate student records")
				return
			}
			lookup.dest[value] = true
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			writeJSONError(w, 500, "Unable to validate student records")
			return
		}
	}
	for i, row := range records {
		if !classes[row.Class] || !sessions[row.Session] {
			writeJSONError(w, 400, fmt.Sprintf("Row %d: choose an existing class and academic session", i+2))
			return
		}
		if existing[strings.ToLower(row.RegNumber)] {
			writeJSONError(w, 409, "Admission number already exists: "+row.RegNumber)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	if !req.Confirm {
		json.NewEncoder(w).Encode(map[string]interface{}{"preview": records, "count": len(records), "message": "Review these records before importing. No student accounts or family links will be created."})
		return
	}
	token, err := randomFamilyToken()
	if err != nil {
		writeJSONError(w, 500, "Student import unavailable")
		return
	}
	sealed, err := helpers.HashPassword(token)
	if err != nil {
		writeJSONError(w, 500, "Student import unavailable")
		return
	}
	actor, _ := middleware.UserIDFromContext(r)
	for _, row := range records {
		var id int
		err = tx.QueryRowContext(r.Context(), `INSERT INTO students(full_name,email,class,session,reg_number,user_name,password_hashed,is_first_login,role,status,is_active,gender) VALUES($1,'',$2,$3,$4,$4,$5,FALSE,'student','active',TRUE,NULLIF($6,'')) RETURNING id`, row.FullName, row.Class, row.Session, row.RegNumber, sealed, row.Gender).Scan(&id)
		if err != nil {
			if isUniqueViolation(err) {
				writeJSONError(w, 409, "Admission number already exists; nothing imported")
			} else {
				writeJSONError(w, 500, "Student import failed; nothing imported")
			}
			return
		}
		if _, err = tx.ExecContext(r.Context(), `INSERT INTO family_account_audit(actor_id,action,student_id,note) VALUES($1,'student_record_created',$2,'Office record import; no student login')`, actor, id); err != nil {
			writeJSONError(w, 500, "Student import failed; nothing imported")
			return
		}
	}
	if tx.Commit() != nil {
		writeJSONError(w, 500, "Student import failed; nothing imported")
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"count": len(records), "message": fmt.Sprintf("Imported %d student records. Link their registered parents separately.", len(records))})
}
