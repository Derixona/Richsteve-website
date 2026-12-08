package handlers

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"school-backend/middleware"
)

func TestFamilyPhoneNormalization(t *testing.T) {
	for raw, want := range map[string]string{"08012345678": "+2348012345678", "2348012345678": "+2348012345678", "+234 (801) 234-5678": "+2348012345678", "+442071234567": "+442071234567"} {
		got, err := NormalizeParentPhone(raw)
		if err != nil || got != want {
			t.Errorf("%q: %q %v", raw, got, err)
		}
	}
	for _, raw := range []string{"", "phone", "0801", "++2348012345678", "+0348012345678", "0801234abc8"} {
		if _, err := NormalizeParentPhone(raw); err == nil {
			t.Errorf("invalid phone accepted: %q", raw)
		}
	}
}
func TestFamilyPasswordPolicy(t *testing.T) {
	for _, password := range []string{"aA1!shortEnough", "UnicodeÉé9!", " Upper!9case "} {
		if err := ValidateParentPassword(password); err != nil {
			t.Errorf("valid password: %v", err)
		}
	}
	for _, password := range []string{"", "Ab1!", "lowercase1!", "UPPERCASE1!", "NoNumbers!", "NoSpecial1", strings.Repeat("Ab1!", 19)} {
		if ValidateParentPassword(password) == nil {
			t.Errorf("weak password accepted: %q", password)
		}
	}
}
func TestFamilyCSVValidation(t *testing.T) {
	header := "full_name,reg_number,class,session\n"
	for _, csv := range []string{"", header, header + "Aa,A1,P1,2026\nBb,a1,P1,2026", "full_name,class,session\nAa,P1,2026", header + "Aa,A1,P1", header + ",A1,P1,2026", header + "Aa,A1,,2026"} {
		if _, err := parseStudentRecords(csv); err == nil {
			t.Errorf("invalid CSV accepted: %q", csv)
		}
	}
	rows, err := parseStudentRecords("\ufeff" + header + "Ada,A1,Primary 1,2026\nBen,A2,Primary 2,2026")
	if err != nil || len(rows) != 2 {
		t.Fatalf("valid CSV: %+v %v", rows, err)
	}
}
func TestFamilyRegistrationNoEmailCreatesActiveParentWithoutChildLink(t *testing.T) {
	db, mock := mockDB(t)
	h := ParentHandler{DB: db}
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM parents WHERE phone_login`).WithArgs("+2348012345678", "2348012345678", "08012345678").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	hash := &hashCapture{}
	mock.ExpectQuery(`INSERT INTO parents.*FALSE,'parent',TRUE,'active'`).WithArgs("Parent One", "", "+2348012345678", hash).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(17))
	mock.ExpectExec(`INSERT INTO family_account_audit`).WithArgs("17", 17).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := httptest.NewRecorder()
	h.SelfRegister(w, httptest.NewRequest("POST", "/register", strings.NewReader(`{"full_name":"Parent One","phone_number":"08012345678","password":"Parent!2026Aa","confirm_password":"Parent!2026Aa"}`)))
	if w.Code != 201 || !strings.Contains(w.Body.String(), "sign in now") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "password") {
		t.Fatal("password leaked")
	}
}
func TestFamilyLegacyAmbiguousPhoneDoesNotCreateDuplicateParent(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT EXISTS`).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectRollback()
	w := httptest.NewRecorder()
	(&ParentHandler{DB: db}).SelfRegister(w, httptest.NewRequest("POST", "/register", strings.NewReader(`{"full_name":"Existing Parent","phone_number":"08012345678","password":"Parent!2026Aa","confirm_password":"Parent!2026Aa"}`)))
	if w.Code != 409 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
func TestFamilyEmailVerificationIsHashedAndSingleUse(t *testing.T) {
	for _, valid := range []bool{true, false} {
		t.Run(strconv.FormatBool(valid), func(t *testing.T) {
			db, mock := mockDB(t)
			token := strings.Repeat("c", 64)
			mock.ExpectBegin()
			q := mock.ExpectQuery(`UPDATE parent_email_verifications SET used_at=NOW\(\).*used_at IS NULL AND expires_at>NOW\(\)`).WithArgs(hashResetToken(token))
			if valid {
				q.WillReturnRows(sqlmock.NewRows([]string{"parent_id"}).AddRow(9))
				mock.ExpectExec(`UPDATE parents SET status='active',is_active=TRUE`).WithArgs(9).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec(`INSERT INTO family_account_audit`).WithArgs("9", 9).WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			} else {
				q.WillReturnError(sql.ErrNoRows)
				mock.ExpectRollback()
			}
			w := httptest.NewRecorder()
			(&ParentHandler{DB: db}).VerifyEmail(w, httptest.NewRequest("GET", "/verify-parent?token="+token, nil))
			want := 400
			if valid {
				want = 303
			}
			if w.Code != want {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
		})
	}
}
func TestFamilyImportAndIdentityActionsRejectNonOfficeCallers(t *testing.T) {
	for _, role := range []string{"parent", "teacher", "student", ""} {
		for _, action := range []http.HandlerFunc{(&StudentHandler{}).ImportRecords, (&ParentHandler{}).VerifyAccount, (&ParentHandler{}).IssueOfficeReset} {
			w := httptest.NewRecorder()
			action(w, middleware.WithIdentity(httptest.NewRequest("POST", "/", strings.NewReader(`{}`)), "3", role))
			if w.Code != 403 {
				t.Fatalf("role=%q: %d", role, w.Code)
			}
		}
	}
}
func TestFamilyLinkedChildrenMissingVerificationSchemaFailsClosed(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery(`pc.verification_status = 'verified'`).WithArgs(3).WillReturnError(sql.ErrConnDone)
	if _, err := (&PageHandler{DB: db}).linkedChildren(3); err == nil {
		t.Fatal("schema/read failure was silently treated as access")
	}
}
func TestFamilyParentPaymentBindsChildNotSelectedURLOrPayerID(t *testing.T) {
	gateway := &stubPaystack{authorizationURL: "https://checkout.paystack.com/family", accessCode: "family-code"}
	h, mock := newInitializePaymentHandler(t, gateway)
	mock.ExpectQuery(`FROM parent_children WHERE parent_id = \$1 AND student_id = \$2`).WithArgs("3", "11").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(1))
	mock.ExpectQuery(`SELECT full_name, email FROM parents`).WithArgs("3").WillReturnRows(sqlmock.NewRows([]string{"name", "email"}).AddRow("Verified Parent", ""))
	expectInitializeLookups(mock, "11", 25000, 0)
	expectPendingAttemptRetired(mock, 11)
	ref := new(string)
	mock.ExpectExec(`INSERT INTO payments`).WithArgs(11, "RC-011", "JSS 1", "Ada Okoro", "Verified Parent", 25000.0, captureString{into: ref}, "tuition", 1, 2, 25000.0, 0.0).WillReturnResult(sqlmock.NewResult(1, 1))
	w := httptest.NewRecorder()
	r := middleware.WithIdentity(httptest.NewRequest("POST", "/payment/initialize?child_id=99", strings.NewReader(`{"child_id":11,"fee_type":"tuition","billing_email":"receipt@example.invalid","student_id":99,"amount":1}`)), "3", "parent")
	h.InitializePayment(w, r)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if gateway.initEmail != "receipt@example.invalid" || gateway.initAmountKobo != 2500000 || !strings.HasSuffix(gateway.initCallbackURL, "/parent/dashboard?child_id=11") || *ref != gateway.initReference {
		t.Fatalf("checkout not bound to verified child: %+v", gateway)
	}
	var response map[string]interface{}
	if json.Unmarshal(w.Body.Bytes(), &response) != nil {
		t.Fatal("invalid response")
	}
}

// Avoid accidentally weakening short-lived recovery to the normal account token lifetime.
func TestFamilyRecoveryTokenLifetime(t *testing.T) {
	db, mock := mockDB(t)
	t.Setenv("APP_BASE_URL", "https://school.example")
	mock.ExpectBegin()
	mock.ExpectQuery(`FROM parents WHERE id=\$1 FOR UPDATE`).WithArgs(3).WillReturnRows(sqlmock.NewRows([]string{"active"}).AddRow(true))
	mock.ExpectExec(`UPDATE password_reset_tokens SET invalidated_at=NOW\(\)`).WithArgs("3").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO password_reset_tokens`).WithArgs(sqlmock.AnyArg(), "3", sqlmock.AnyArg(), familyShortExpiry{}).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO family_account_audit`).WithArgs("office", 3, "Identity checked privately").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := httptest.NewRecorder()
	(&ParentHandler{DB: db}).IssueOfficeReset(w, middleware.WithIdentity(httptest.NewRequest("POST", "/parent/office-reset", strings.NewReader(`{"parent_id":3,"identity_confirmed":true,"note":"Identity checked privately"}`)), "office", "staff"))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

type familyShortExpiry struct{}

func (familyShortExpiry) Match(v driver.Value) bool {
	expiry, ok := v.(time.Time)
	return ok && time.Until(expiry) > 14*time.Minute && time.Until(expiry) <= 15*time.Minute
}

func TestFamilyRegistrationEmailNeedsNoActivationOrMail(t *testing.T) {
	db, mock := mockDB(t)
	t.Setenv("APP_BASE_URL", "https://school.example")
	previous := sendAccountEmail
	var message string
	sendAccountEmail = func(to, subject, body string) error {
		if to != "parent@example.invalid" {
			t.Errorf("wrong recipient %q", to)
		}
		message = body
		return nil
	}
	t.Cleanup(func() { sendAccountEmail = previous })
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT EXISTS`).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery(`INSERT INTO parents`).WithArgs("Parent Two", "parent@example.invalid", "+2348012345678", sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(18))
	mock.ExpectExec(`INSERT INTO family_account_audit`).WithArgs("18", 18).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := httptest.NewRecorder()
	(&ParentHandler{DB: db}).SelfRegister(w, httptest.NewRequest("POST", "/register", strings.NewReader(`{"full_name":"Parent Two","phone_number":"08012345678","email":"Parent@Example.invalid","password":"Parent!2026Aa","confirm_password":"Parent!2026Aa"}`)))
	if w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if message != "" {
		t.Fatal("Self-registration must not depend on activation email")
	}
	if !strings.Contains(w.Body.String(), "sign in now") {
		t.Fatal("Immediate sign-in guidance missing")
	}

}
func TestFamilyLegacyStudentActivationAndResetCannotSetPasswords(t *testing.T) {
	for _, activation := range []bool{false, true} {
		t.Run(strconv.FormatBool(activation), func(t *testing.T) {
			db, mock := mockDB(t)
			mock.ExpectBegin()
			table := "password_reset_tokens"
			if activation {
				table = "account_activation_tokens"
			}
			mock.ExpectQuery(`UPDATE ` + table).WillReturnRows(sqlmock.NewRows([]string{"user_id", "role"}).AddRow("7", "student"))
			mock.ExpectRollback()
			w := httptest.NewRecorder()
			r := httptest.NewRequest("POST", "/", strings.NewReader(`{"token":"old-link","new_password":"Student!2026Aa"}`))
			if activation {
				NewAccountActivationHandler(db).CompleteActivation(w, r)
			} else {
				NewPasswordResetHandler(db).CompleteReset(w, r)
			}
			if w.Code != 410 {
				t.Fatalf("retired student token answered %d: %s", w.Code, w.Body.String())
			}
		})
	}
}
