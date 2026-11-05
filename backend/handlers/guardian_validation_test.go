package handlers

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"school-backend/models"

	"github.com/DATA-DOG/go-sqlmock"
)

// guardianRegistrationBody returns a valid form body with the given guardian values.
func guardianRegistrationBody(name, email, phone string) string {
	values := url.Values{
		"full_name":     {"Ada Okoro"},
		"email":         {"ada@example.com"},
		"phone_number":  {"08030000000"},
		"class":         {"JSS 1A"},
		"gender":        {"female"},
		"date_of_birth": {"2012-04-01"},
	}
	if name != "" {
		values.Set("guardian_name", name)
	}
	if email != "" {
		values.Set("guardian_email", email)
	}
	if phone != "" {
		values.Set("guardian_phone", phone)
	}
	return values.Encode()
}

// TestCompulsoryGuardianFieldsRequired ensures all 3 guardian fields are mandatory.
func TestCompulsoryGuardianFieldsRequired(t *testing.T) {
	cases := []struct {
		name          string
		guardianName  string
		guardianEmail string
		guardianPhone string
		wantSubstring string
	}{
		{
			name:          "missing guardian name",
			guardianName:  "",
			guardianEmail: "parent@example.com",
			guardianPhone: "08031234567",
			wantSubstring: "required",
		},
		{
			name:          "missing guardian email",
			guardianName:  "Chukwuemeka Okoro",
			guardianEmail: "",
			guardianPhone: "08031234567",
			wantSubstring: "required",
		},
		{
			name:          "missing guardian phone",
			guardianName:  "Chukwuemeka Okoro",
			guardianEmail: "parent@example.com",
			guardianPhone: "",
			wantSubstring: "required",
		},
		{
			name:          "malformed guardian email (no at)",
			guardianName:  "Chukwuemeka Okoro",
			guardianEmail: "notanemail",
			guardianPhone: "08031234567",
			wantSubstring: "valid parent/guardian email",
		},
		{
			name:          "dotless guardian email domain",
			guardianName:  "Chukwuemeka Okoro",
			guardianEmail: "parent@gmail",
			guardianPhone: "08031234567",
			wantSubstring: "valid parent/guardian email",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sealTestMail(t)
			handler, mock := newMockedRegistrationHandler(t)
			expectWindow(mock, 4, "2026/2027", true)

			body := guardianRegistrationBody(tc.guardianName, tc.guardianEmail, tc.guardianPhone)
			rec := postRegistration(handler, body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 Bad Request for %s, got %d: %s",
					tc.name, rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.wantSubstring) {
				t.Errorf("expected response to contain %q, got: %s",
					tc.wantSubstring, rec.Body.String())
			}
		})
	}
}

// TestPublicRegistrationStoresNormalizedGuardianPhone proves Nigerian mobile
// numbers are normalized to E.164 and stored in the database.
func TestPublicRegistrationStoresNormalizedGuardianPhone(t *testing.T) {
	sealTestMail(t)
	handler, mock := newMockedRegistrationHandler(t)
	expectWindow(mock, 4, "2026/2027", true)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM classes WHERE name = $1`)).
		WithArgs("JSS 1A").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM students WHERE LOWER(email) = LOWER($1)`)).
		WithArgs("ada@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	mock.ExpectQuery(`FROM generate_series`).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"gs"}).AddRow(int64(1)))

	// The INSERT must receive normalized E.164 phone: "+2348031234567"
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO students`)).
		WithArgs(
			"Ada Okoro", "08030000000", "ada@example.com", "JSS 1A", "2026/2027",
			sqlmock.AnyArg(), "ada@example.com", sqlmock.AnyArg(),
			models.StudentStatusPending, sqlmock.AnyArg(), sqlmock.AnyArg(),
			false, // sms_consent
			"Chukwuemeka Okoro",
			"parent@example.com",
			"+2348031234567", // E.164 normalized
		).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(11))

	body := guardianRegistrationBody("Chukwuemeka Okoro", "parent@example.com", "0803 123 4567")
	rec := postRegistration(handler, body)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestListPendingStudentsIncludesGuardianInformation verifies that the office
// queue exposes guardian details so administrators can verify identity.
func TestListPendingStudentsIncludesGuardianInformation(t *testing.T) {
	handler, mock := newMockedRegistrationHandler(t)

	now := time.Now()
	rows := sqlmock.NewRows([]string{
		"id", "full_name", "email", "phone_number", "class", "session",
		"gender", "reg_number", "avatar_path", "created_at",
		"guardian_name", "guardian_email", "guardian_phone", "guardian_relationship",
		"academic_result_path", "passport_confirmation_type", "uniform_exception_reason",
		"academic_result_exception_requested", "academic_result_exception_reason",
		"admission_type", "previous_school",
	}).AddRow(
		15, "Ada Okoro", "ada@example.com", "08030000000", "JSS 1A", "2026/2027",
		"female", "RCCU/2026/0015", "", now,
		"Chukwuemeka Okoro", "parent@example.com", "+2348031234567", "Parent/Guardian",
		"/static/uploads/documents/result_abc.pdf", "compliant", "", false, "", "transfer", "Old School",
	)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, full_name, email, COALESCE(phone_number, ''), class, session,`)).
		WillReturnRows(rows)

	req := httptest.NewRequest(http.MethodGet, "/registration/pending", nil)
	rec := httptest.NewRecorder()
	handler.ListPendingStudents(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}

	var pending []struct {
		ID                   int
		FullName             string
		GuardianName         string
		GuardianEmail        string
		GuardianPhone        string
		GuardianRelationship string
		DocumentURL          string
		PreviousSchool       string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &pending); err != nil {
		t.Fatalf("failed to decode JSON response: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending registration, got %d", len(pending))
	}
	// The reviewer is pointed at the guarded route, never at the stored path.
	if pending[0].DocumentURL != "/registration/15/document" {
		t.Errorf("DocumentURL = %q", pending[0].DocumentURL)
	}
	if pending[0].PreviousSchool != "Old School" {
		t.Errorf("PreviousSchool = %q", pending[0].PreviousSchool)
	}
	if pending[0].GuardianName != "Chukwuemeka Okoro" {
		t.Errorf("expected GuardianName 'Chukwuemeka Okoro', got %q", pending[0].GuardianName)
	}
	if pending[0].GuardianEmail != "parent@example.com" {
		t.Errorf("expected GuardianEmail 'parent@example.com', got %q", pending[0].GuardianEmail)
	}
	if pending[0].GuardianPhone != "+2348031234567" {
		t.Errorf("expected GuardianPhone '+2348031234567', got %q", pending[0].GuardianPhone)
	}
}

// TestApproveStudentRejectsApplicationWithMissingGuardianData proves that legacy
// applications missing guardian info cannot be approved without completing the data.
func TestApproveStudentRejectsApplicationWithMissingGuardianData(t *testing.T) {
	sealTestMail(t)
	handler, mock := newMockedRegistrationHandler(t)

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT id, full_name, email, reg_number, class, session,
		        COALESCE(guardian_name, ''), COALESCE(guardian_email, ''), COALESCE(guardian_phone, '')
		 FROM students WHERE id = $1 AND status = 'pending' FOR UPDATE`)).
		WithArgs(11).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "full_name", "email", "reg_number", "class", "session",
			"guardian_name", "guardian_email", "guardian_phone",
		}).AddRow(11, "Ada Okoro", "ada@example.com", "RCCU/2026/0011", "JSS 1A", "2026/2027", "", "", ""))

	mock.ExpectRollback()

	rec := approveRequest(handler, "11")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for missing guardian info, got %d: %s",
			rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "missing parent/guardian information") {
		t.Errorf("expected missing guardian notice, got: %s", rec.Body.String())
	}
}

// TestPhase24RegistrationAdmissionAndPhotoValidation verifies Phase 24.2 and Phase 24.3
// backend validation rules for passport confirmation, uniform exception reason, and transfer requirements.
func TestPhase24RegistrationAdmissionAndPhotoValidation(t *testing.T) {
	cases := []struct {
		name          string
		fields        map[string]string
		wantStatus    int
		wantSubstring string
	}{
		{
			name: "uniform exception missing reason",
			fields: map[string]string{
				"full_name":         "Ada Okoro",
				"email":             "ada@example.com",
				"class":             "JSS 1A",
				"guardian_name":     "Chukwuemeka Okoro",
				"guardian_email":    "parent@example.com",
				"guardian_phone":    "08031234567",
				"uniform_exception": "true",
			},
			wantStatus:    http.StatusBadRequest,
			wantSubstring: "reason for the school uniform exception",
		},
		{
			name: "transfer admission missing previous school",
			fields: map[string]string{
				"full_name":      "Ada Okoro",
				"email":          "ada@example.com",
				"class":          "JSS 1A",
				"guardian_name":  "Chukwuemeka Okoro",
				"guardian_email": "parent@example.com",
				"guardian_phone": "08031234567",
				"admission_type": "transfer",
			},
			wantStatus:    http.StatusBadRequest,
			wantSubstring: "Previous school name is required for transfer students",
		},
		{
			name: "passport confirmed but missing avatar file",
			fields: map[string]string{
				"full_name":          "Ada Okoro",
				"email":              "ada@example.com",
				"class":              "JSS 1A",
				"guardian_name":      "Chukwuemeka Okoro",
				"guardian_email":     "parent@example.com",
				"guardian_phone":     "08031234567",
				"passport_confirmed": "true",
			},
			wantStatus:    http.StatusBadRequest,
			wantSubstring: "Student passport photograph is compulsory",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sealTestMail(t)
			handler, mock := newMockedRegistrationHandler(t)
			expectWindow(mock, 4, "2026/2027", true)

			var buf bytes.Buffer
			writer := multipart.NewWriter(&buf)
			for k, v := range tc.fields {
				_ = writer.WriteField(k, v)
			}
			if tc.fields["gender"] == "" {
				_ = writer.WriteField("gender", "female")
			}
			if tc.fields["date_of_birth"] == "" {
				_ = writer.WriteField("date_of_birth", "2012-04-01")
			}
			if tc.fields["gender"] == "" {
				_ = writer.WriteField("gender", "female")
			}
			if tc.fields["date_of_birth"] == "" {
				_ = writer.WriteField("date_of_birth", "2012-04-01")
			}
			_ = writer.Close()

			req := httptest.NewRequest(http.MethodPost, "/register", &buf)
			req.Header.Set("Content-Type", writer.FormDataContentType())
			rec := httptest.NewRecorder()

			handler.PublicRegisterStudent(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d: %s", tc.wantStatus, rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.wantSubstring) {
				t.Errorf("expected %q in response, got %s", tc.wantSubstring, rec.Body.String())
			}
		})
	}
}

// TestPhase24_5PassportSingleChoiceAndAcademicExceptionValidation tests Phase 24.5
// passport single-choice confirmation and mandatory academic result or exception workflows.
func TestPhase24_5PassportSingleChoiceAndAcademicExceptionValidation(t *testing.T) {
	cases := []struct {
		name          string
		fields        map[string]string
		withAvatar    bool
		withResult    bool
		wantStatus    int
		wantSubstring string
	}{
		{
			name: "missing passport confirmation option",
			fields: map[string]string{
				"full_name":      "Emeka Eze",
				"email":          "emeka@example.com",
				"class":          "JSS 1A",
				"guardian_name":  "Ngozi Eze",
				"guardian_email": "ngozi@example.com",
				"guardian_phone": "08031112233",
			},
			withAvatar:    false,
			wantStatus:    http.StatusBadRequest,
			wantSubstring: "Please confirm whether the passport meets the school requirements or requires a school-uniform exception",
		},
		{
			name: "invalid passport confirmation option",
			fields: map[string]string{
				"full_name":                  "Emeka Eze",
				"email":                      "emeka@example.com",
				"class":                      "JSS 1A",
				"guardian_name":              "Ngozi Eze",
				"guardian_email":             "ngozi@example.com",
				"guardian_phone":             "08031112233",
				"passport_confirmation_type": "arbitrary_choice",
			},
			withAvatar:    false,
			wantStatus:    http.StatusBadRequest,
			wantSubstring: "Invalid passport confirmation option selected",
		},
		{
			name: "uniform exception chosen without reason",
			fields: map[string]string{
				"full_name":                  "Emeka Eze",
				"email":                      "emeka@example.com",
				"class":                      "JSS 1A",
				"guardian_name":              "Ngozi Eze",
				"guardian_email":             "ngozi@example.com",
				"guardian_phone":             "08031112233",
				"passport_confirmation_type": "uniform_exception",
				"uniform_exception_reason":   "",
			},
			withAvatar:    false,
			wantStatus:    http.StatusBadRequest,
			wantSubstring: "Please explain why the student does not yet have the school uniform",
		},
		{
			name: "compliant passport confirmation without avatar upload",
			fields: map[string]string{
				"full_name":                  "Emeka Eze",
				"email":                      "emeka@example.com",
				"class":                      "JSS 1A",
				"guardian_name":              "Ngozi Eze",
				"guardian_email":             "ngozi@example.com",
				"guardian_phone":             "08031112233",
				"passport_confirmation_type": "compliant",
			},
			withAvatar:    false,
			wantStatus:    http.StatusBadRequest,
			wantSubstring: "Student passport photograph is compulsory",
		},
		{
			name: "avatar provided but missing academic result and no exception",
			fields: map[string]string{
				"full_name":                  "Emeka Eze",
				"email":                      "emeka@example.com",
				"class":                      "JSS 1A",
				"guardian_name":              "Ngozi Eze",
				"guardian_email":             "ngozi@example.com",
				"guardian_phone":             "08031112233",
				"passport_confirmation_type": "compliant",
			},
			withAvatar:    true,
			withResult:    false,
			wantStatus:    http.StatusBadRequest,
			wantSubstring: "Previous academic result is compulsory. If unavailable, you must request an exception and provide a reason.",
		},
		{
			name: "academic exception requested without explanation",
			fields: map[string]string{
				"full_name":                  "Emeka Eze",
				"email":                      "emeka@example.com",
				"class":                      "JSS 1A",
				"guardian_name":              "Ngozi Eze",
				"guardian_email":             "ngozi@example.com",
				"guardian_phone":             "08031112233",
				"passport_confirmation_type": "compliant",
				"academic_exception":         "true",
				"academic_exception_reason":  "",
			},
			withAvatar:    true,
			withResult:    false,
			wantStatus:    http.StatusBadRequest,
			wantSubstring: "Please explain why the student's previous academic result is unavailable",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sealTestMail(t)
			handler, mock := newMockedRegistrationHandler(t)
			expectWindow(mock, 4, "2026/2027", true)

			var buf bytes.Buffer
			writer := multipart.NewWriter(&buf)
			for k, v := range tc.fields {
				_ = writer.WriteField(k, v)
			}
			if tc.fields["gender"] == "" {
				_ = writer.WriteField("gender", "female")
			}
			if tc.fields["date_of_birth"] == "" {
				_ = writer.WriteField("date_of_birth", "2012-04-01")
			}
			if tc.withAvatar {
				part, err := writer.CreateFormFile("avatar", "passport.jpg")
				if err != nil {
					t.Fatalf("failed to create avatar form file: %v", err)
				}
				_, _ = part.Write([]byte("fake image data"))
			}
			if tc.withResult {
				part, err := writer.CreateFormFile("academic_result", "result.pdf")
				if err != nil {
					t.Fatalf("failed to create academic_result form file: %v", err)
				}
				_, _ = part.Write([]byte("%PDF-1.4 fake pdf data"))
			}
			_ = writer.Close()

			req := httptest.NewRequest(http.MethodPost, "/register", &buf)
			req.Header.Set("Content-Type", writer.FormDataContentType())
			rec := httptest.NewRecorder()

			handler.PublicRegisterStudent(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d: %s", tc.wantStatus, rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.wantSubstring) {
				t.Errorf("expected %q in response, got %s", tc.wantSubstring, rec.Body.String())
			}
		})
	}
}

// TestPhase26_1MandatoryGenderDOBAndOptionalPhoneValidation tests Phase 26.1
// mandatory Gender, mandatory Date of Birth, and optional student phone number validation.
func TestPhase26_1MandatoryGenderDOBAndOptionalPhoneValidation(t *testing.T) {
	cases := []struct {
		name          string
		gender        string
		dob           string
		phone         string
		wantStatus    int
		wantSubstring string
	}{
		{
			name:          "missing gender",
			gender:        "",
			dob:           "2012-04-01",
			phone:         "08031234567",
			wantStatus:    http.StatusBadRequest,
			wantSubstring: "Please select the student's gender",
		},
		{
			name:          "invalid gender",
			gender:        "other",
			dob:           "2012-04-01",
			phone:         "08031234567",
			wantStatus:    http.StatusBadRequest,
			wantSubstring: "Please select the student's gender",
		},
		{
			name:          "missing date of birth",
			gender:        "female",
			dob:           "",
			phone:         "08031234567",
			wantStatus:    http.StatusBadRequest,
			wantSubstring: "Please enter the student's date of birth",
		},
		{
			name:          "future date of birth",
			gender:        "female",
			dob:           time.Now().AddDate(1, 0, 0).Format("2006-01-02"),
			phone:         "08031234567",
			wantStatus:    http.StatusBadRequest,
			wantSubstring: "Date of birth must be in the past",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sealTestMail(t)
			handler, mock := newMockedRegistrationHandler(t)
			expectWindow(mock, 4, "2026/2027", true)

			values := url.Values{
				"full_name":      {"Ada Okoro"},
				"email":          {"ada@example.com"},
				"class":          {"JSS 1A"},
				"guardian_name":  {"Chukwuemeka Okoro"},
				"guardian_email": {"parent@example.com"},
				"guardian_phone": {"08031234567"},
			}
			if tc.gender != "" {
				values.Set("gender", tc.gender)
			}
			if tc.dob != "" {
				values.Set("date_of_birth", tc.dob)
			}
			if tc.phone != "" {
				values.Set("phone_number", tc.phone)
			}

			rec := postRegistration(handler, values.Encode())

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d: %s", tc.wantStatus, rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.wantSubstring) {
				t.Errorf("expected %q in response, got %s", tc.wantSubstring, rec.Body.String())
			}
		})
	}
}

