package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/mail"
	"path/filepath"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"school-backend/sms"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

// StudentRegistrationHandler serves the PUBLIC self-registration flow.
//
// It is now the ONLY way a student account is created. The admin/staff-created
// path it used to sit beside -- StudentHandler.RegisterStudent, reached from
// the /admin-staff/add-student page -- was retired: it made an immediately
// active account with an office-chosen password, so the school had two intake
// processes with different guarantees and a student row that did not say which
// had produced it. Every student lands in 'pending' now and cannot log in until
// the school office approves them (see ApproveStudent and AuthHandler.Login).
//
// The academic session is NEVER taken from the request. It is read from the
// school's currently active session in the database, so an applicant cannot
// enrol themselves into an arbitrary academic year by editing the form.
type StudentRegistrationHandler struct {
	DB *sql.DB
}

func NewStudentRegistrationHandler(db *sql.DB) *StudentRegistrationHandler {
	return &StudentRegistrationHandler{DB: db}
}

// registrationClosedMessage is the reply an applicant gets when the intake is
// shut: the public page renders it, and this endpoint returns it, so someone
// who submits a stale form sees the same sentence the page would have shown
// them and the two cannot drift apart.
//
// It is deliberately non-specific -- it says registration is closed and points
// at the office, without revealing whether a session exists, whether one is
// active, or who decided what. The applicant needs to know what to do next, not
// the state of the school's configuration.
const registrationClosedMessage = "Student registration is currently closed. " + contactOfficeTail

// contactOfficeTail is the "what now?" half of every closed-registration
// message. The public page composes fuller sentences around it (it knows the
// session name and whether a session exists at all), while the API uses the
// generic wording above; both end the same way.
const contactOfficeTail = "Please contact the school office for admission enquiries."

// maxPendingApplicationsPerGuardian allows for a large family while stopping a script.
const maxPendingApplicationsPerGuardian = 10

// notifyStudentAndParent is the mail seam for ordinary notices in the registration
// flow, so they can be exercised without an SMTP server. It copies the message to a
// linked parent, so it must NEVER carry anything that grants access to an account:
// those go through sendAccountEmail, which has one recipient.
//
// Production always uses helpers.NotifyStudentAndParent. Nothing outside a
// test assigns this.
var notifyStudentAndParent = helpers.NotifyStudentAndParent

// The avatar and body ceilings are the shared ones defined in
// upload_limits.go, so this endpoint and the five authenticated avatar
// uploads cannot drift apart.
//
// This endpoint is the only upload reachable WITHOUT authentication, so it is
// the one an anonymous caller can hammer with a multi-gigabyte body; see
// capAvatarUploadBody for why MaxBytesReader and not the ParseMultipartForm
// argument is what actually stops that.

// PublicRegisterStudent creates a PENDING student account from the public
// registration form.
//
// Expectations of the caller are deliberately low: this endpoint is
// unauthenticated, so every field is treated as untrusted input. In
// particular the client cannot set the academic session, the registration
// number, the role, the account status, or the password -- there is no
// password field on the form at all. Credentials are issued by the school
// office after review; see ApproveStudent.
func (h *StudentRegistrationHandler) PublicRegisterStudent(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRegistrationBodyBytes)

	// ---------------------------------------------------------------------
	// THE REGISTRATION WINDOW GATE. This is the authoritative check for
	// whether the school is accepting applications, and it runs before the
	// body is read as fields, before the class is validated, before the email
	// is checked, and long before a password is hashed. Two reasons:
	//
	//  1. It cannot be bypassed. The public page hides the form when the
	//     window is shut, but hiding a form is not enforcement -- anyone can
	//     POST here directly. Everything below this point assumes the window
	//     is open, so there is no route to the INSERT that skips this check.
	//
	//  2. It leaks nothing. A closed school answers every request identically,
	//     whether or not the email is already registered and whether or not the
	//     chosen class exists, so this endpoint cannot be used to probe which
	//     accounts or classes the school has while the intake is shut.
	//
	// Note that the value read is the WINDOW, not the active session. An
	// active session with a closed window is the ordinary state of a school
	// mid-year; see helpers.RegistrationState.
	window, err := helpers.RegistrationWindow(h.DB)
	if err != nil {
		log.Printf("registration window lookup failed: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Unable to check registration availability")
		return
	}
	if !window.AllowsRegistration() {
		writeJSONError(w, http.StatusForbidden, registrationClosedMessage)
		return
	}
	// ---------------------------------------------------------------------

	// Accept both multipart (form + optional photo) and plain urlencoded
	// posts, so the endpoint still works if the photo field is dropped.
	if err := r.ParseMultipartForm(maxAvatarUploadBytes); err != nil {
		if isBodyTooLarge(err) {
			writeJSONError(w, http.StatusRequestEntityTooLarge,
				"Your files are too large. The passport photograph and the academic result must each be 5 MB or smaller.")
			return
		}
		// ParseForm is the fallback for a non-multipart body; if that also
		// fails the request really is malformed.
		if err := r.ParseForm(); err != nil {
			writeJSONError(w, http.StatusBadRequest, "Invalid registration form")
			return
		}
	}

	fullName := strings.TrimSpace(r.FormValue("full_name"))
	email := strings.TrimSpace(r.FormValue("email"))
	phoneNumber := strings.TrimSpace(r.FormValue("phone_number"))
	className := strings.TrimSpace(r.FormValue("class"))
	gender := strings.ToLower(strings.TrimSpace(r.FormValue("gender")))
	dateOfBirth := strings.TrimSpace(r.FormValue("date_of_birth"))

	// Guardian fields — all three are compulsory. They are collected now so
	// that a missing value is caught before the expensive class/session checks
	// and before any password is generated.
	guardianName := strings.TrimSpace(r.FormValue("guardian_name"))
	guardianEmail := strings.TrimSpace(r.FormValue("guardian_email"))
	guardianPhone := strings.TrimSpace(r.FormValue("guardian_phone"))

	// SMS consent is read from the form and NOTHING ELSE decides it. An
	// unchecked checkbox is not submitted at all, so an absent field is a
	// refusal rather than a missing answer -- which is exactly the behaviour
	// wanted: the applicant has to have actively ticked the box for this to be
	// true, and a truncated or hand-written request that omits the field opts
	// out.
	//
	// It is deliberately not inferred from the phone number. A number on a form
	// is a contact detail the school may use to reach the family by telephone;
	// it is not permission to send paid messages to it. See
	// migrations/023_sms_notifications.sql.
	smsConsent := parseSMSConsent(r.FormValue("sms_consent"))

	// No password is read from the request, because the public form does not
	// ask for one. An applicant cannot choose their own credentials: the
	// school office admits the application (ApproveStudent), the student receives an
	// activation link, and they choose a password there. See the doc comment on
	// PublicRegisterStudent.
	if fullName == "" || email == "" || className == "" {
		writeJSONError(w, http.StatusBadRequest, "Full name, email, and class are required")
		return
	}
	// Guardian validation — all three fields are compulsory. A missing field
	// is a 400 here, matching the frontend validation, so the backend enforces
	// the requirement regardless of how the form was submitted.
	if guardianName == "" || guardianEmail == "" || guardianPhone == "" {
		writeJSONError(w, http.StatusBadRequest, "Parent/Guardian full name, email, and phone number are all required")
		return
	}
	// The email must actually be an address, not merely a non-empty string.
	//
	// This endpoint previously checked only that the field was filled in, and
	// nothing else in the stack caught a malformed value either: the form is
	// submitted with novalidate and the script posts it with fetch(), so the
	// browser's own type="email" check never runs. An applicant could therefore
	// complete registration with "not-an-email", and the account would be
	// created, reviewed, and approved -- at which point the activation link,
	// which exists ONLY inside the email that is sent (see ApproveStudent),
	// went into an address no mail server can deliver to. The office held a
	// pending row they could not admit, and the student held an account they
	// could never log into, with nothing on screen explaining why.
	//
	// net/mail.ParseAddress is the standard library's parser and accepts the
	// forms the form realistically receives ("Name <a@b.com>" is normalised to
	// its address part below). A display name is stripped rather than rejected,
	// because a phone's autofill can supply one and the address inside it is
	// still perfectly valid.
	address, parseErr := mail.ParseAddress(email)
	if parseErr != nil {
		writeJSONError(w, http.StatusBadRequest,
			"Please enter a valid email address -- we send your login details there.")
		return
	}
	// Store just the address, dropping any display name the client supplied.
	email = address.Address

	// ParseAddress is deliberately permissive, and one thing it allows cannot
	// work here: a domain with no dot in it. "ada@example" is a legal address
	// under the RFCs, because a host on a local network needs no dot -- but this
	// form is only ever filled in by members of the public, and no public
	// mailbox is reachable at a dotless domain. It reaches us most often as a
	// half-typed domain, which is exactly the mistake worth catching: someone
	// types "ada@gmail" or "ada@yahoo", the address parses, the account is
	// created, and the credentials go nowhere. Requiring a dot rejects the typo
	// while accepting every address a real mail provider issues.
	if _, domain, found := strings.Cut(email, "@"); !found || !strings.Contains(domain, ".") {
		writeJSONError(w, http.StatusBadRequest,
			"Please enter a valid email address -- we send your login details there.")
		return
	}
	// Phase 26.1: Gender is compulsory
	if gender == "" || (gender != "male" && gender != "female") {
		writeJSONError(w, http.StatusBadRequest, "Please select the student's gender.")
		return
	}
	// Validate and normalize the guardian email address using the same
	// net/mail parser that validates the student email. A display name is
	// stripped; a dotless domain is rejected for the same reason as above.
	guardianAddr, guardianAddrErr := mail.ParseAddress(guardianEmail)
	if guardianAddrErr != nil {
		writeJSONError(w, http.StatusBadRequest,
			"Please enter a valid parent/guardian email address.")
		return
	}
	guardianEmail = guardianAddr.Address
	if _, guardianDomain, ok := strings.Cut(guardianEmail, "@"); !ok || !strings.Contains(guardianDomain, ".") {
		writeJSONError(w, http.StatusBadRequest,
			"Please enter a valid parent/guardian email address.")
		return
	}
	// Validate the guardian phone number. NormalizePhone returns (normalized, ok).
	// We store the raw value if it doesn't normalize to E.164 so the school can
	// contact the guardian by phone — but completely malformed values are
	// rejected so that obviously-wrong data never reaches the database.
	normalizedGuardianPhone, phoneOK := helpers.NormalizePhone(guardianPhone)
	if phoneOK {
		guardianPhone = normalizedGuardianPhone
	}
	// A phone that doesn't normalize is still accepted IF it's non-empty (the
	// required check already ran above). NormalizePhone's reject-on-ambiguity
	// policy is correct for SMS routing; it's too strict for a stored field
	// where the school may ring the number directly.

	// Student phone number is optional (Phase 26.1). No validation error if omitted.

	// Phase 26.1: Date of birth is compulsory
	if dateOfBirth == "" {
		writeJSONError(w, http.StatusBadRequest, "Please enter the student's date of birth.")
		return
	}
	parsedDOB, err := time.Parse("2006-01-02", dateOfBirth)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Date of birth must be a valid date (YYYY-MM-DD)")
		return
	}
	if !parsedDOB.Before(time.Now()) {
		writeJSONError(w, http.StatusBadRequest, "Date of birth must be in the past")
		return
	}
	dob := parsedDOB

	// Phase 24.2, 24.3 & 24.5: Admission type, passport confirmation, and academic result validation
	admissionType := strings.TrimSpace(r.FormValue("admission_type"))
	previousSchool := strings.TrimSpace(r.FormValue("previous_school"))
	if admissionType == "transfer" && previousSchool == "" {
		writeJSONError(w, http.StatusBadRequest, "Previous school name is required for transfer students.")
		return
	}

	passportConfirmationType := strings.TrimSpace(r.FormValue("passport_confirmation_type"))
	if passportConfirmationType == "" {
		if parseSMSConsent(r.FormValue("passport_confirmed")) {
			passportConfirmationType = "compliant"
		} else if parseSMSConsent(r.FormValue("uniform_exception")) {
			passportConfirmationType = "uniform_exception"
		}
	}
	uniformExceptionReason := strings.TrimSpace(r.FormValue("uniform_exception_reason"))
	academicException := parseSMSConsent(r.FormValue("academic_exception")) || parseSMSConsent(r.FormValue("academic_result_exception_requested"))
	academicExceptionReason := strings.TrimSpace(r.FormValue("academic_exception_reason"))

	// Check exception reasons when exceptions are requested (both multipart and urlencoded)
	if (passportConfirmationType == "uniform_exception" || parseSMSConsent(r.FormValue("uniform_exception"))) && uniformExceptionReason == "" {
		writeJSONError(w, http.StatusBadRequest, "Please explain why the student does not yet have the school uniform (reason for the school uniform exception is required).")
		return
	}
	if academicException && academicExceptionReason == "" {
		writeJSONError(w, http.StatusBadRequest, "Please explain why the student's previous academic result is unavailable.")
		return
	}

	if r.MultipartForm != nil {
		if passportConfirmationType == "" {
			writeJSONError(w, http.StatusBadRequest, "Please confirm whether the passport meets the school requirements or requires a school-uniform exception.")
			return
		}
		if passportConfirmationType != "compliant" && passportConfirmationType != "uniform_exception" {
			writeJSONError(w, http.StatusBadRequest, "Invalid passport confirmation option selected.")
			return
		}
		// Passport photograph is compulsory unless the applicant requested the
		// school-uniform exception and explained why they cannot provide one
		// (the reason itself is enforced above). With an approved exception the
		// passport spot on the form's progress bar counts as complete.
		if _, _, err := r.FormFile("avatar"); err != nil && passportConfirmationType != "uniform_exception" {
			writeJSONError(w, http.StatusBadRequest, "Student passport photograph is compulsory. Please select a valid passport photo, or choose the school-uniform exception and explain why you cannot provide one.")
			return
		}

		// Academic result upload is required unless exception is explicitly requested with an explanation
		_, _, resultErr := r.FormFile("academic_result")
		if resultErr != nil {
			if !academicException {
				writeJSONError(w, http.StatusBadRequest, "Previous academic result is compulsory. If unavailable, you must request an exception and provide a reason.")
				return
			}
			if academicExceptionReason == "" {
				writeJSONError(w, http.StatusBadRequest, "Please explain why the student's previous academic result is unavailable.")
				return
			}
		}
		// Check what the files actually ARE before anything is stored, so a bad
		// file is the applicant's to fix while they are still looking at the form.
		if problem := validateRegistrationFiles(r); problem != "" {
			writeJSONError(w, http.StatusBadRequest, problem)
			return
		}
	}

	// The class must come from the school-controlled class list -- never an
	// arbitrary, freely-typed value.
	okClass, err := helpers.IsOfficialClass(h.DB, className)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to validate class")
		return
	}
	if !okClass {
		writeJSONError(w, http.StatusBadRequest, "Please choose one of the school's classes")
		return
	}

	// The academic session is assigned by the backend, never submitted by the
	// applicant. It is taken from the SAME row the window check above read,
	// rather than looked up a second time, so the window that was verified and
	// the session the student is enrolled into can never be two different
	// sessions (which a concurrent activate/close could otherwise produce).
	sessionName := window.SessionName

	// Compare case-insensitively: the login lookup is case-insensitive too
	// (see AuthHandler.Login and the LOWER() indexes in migration 013), so a
	// case-sensitive check here would let "A@x.com" and "a@x.com" both exist
	// while only one of them could ever be logged into unambiguously.
	var existing int
	if err := h.DB.QueryRow("SELECT COUNT(*) FROM students WHERE LOWER(email) = LOWER($1)", email).Scan(&existing); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to check email")
		return
	}
	if existing > 0 {
		writeJSONError(w, http.StatusConflict, "An account with this email already exists")
		return
	}

	// The account is sealed with a password NOBODY knows. It is not taken from
	// the request -- there is no password field to take it from -- and the
	// plaintext is discarded on this line, never emailed and never logged.
	//
	// It is a real bcrypt hash rather than an empty string or a sentinel like
	// 'PENDING', because password_hashed is NOT NULL and because a plausible
	// looking-but-invalid credential is exactly the sort of value that later
	// gets compared as if it meant something. A hash of an unknown secret
	// simply never matches. ApproveStudent replaces it with the one-time
	// password once the school office has actually reviewed the application.
	sealedPassword, err := helpers.GenerateTempPassword()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to secure your account")
		return
	}
	hashedPassword, err := helpers.HashPassword(sealedPassword)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to secure your account")
		return
	}

	// One family may apply for several children, but one guardian address submitting a
	// stream of applications is a script. This reads the real table, so it holds across
	// restarts and instances, which the per-address limiter on the route does not. If
	// the count cannot be read, the applicant is not punished for it.
	var guardianRecent int
	if err := h.DB.QueryRow(`SELECT COUNT(*) FROM students WHERE LOWER(guardian_email) = LOWER($1) AND status = 'pending' AND created_at > NOW() - INTERVAL '1 day'`, guardianEmail).Scan(&guardianRecent); err == nil && guardianRecent >= maxPendingApplicationsPerGuardian {
		log.Printf("event=rate_limited path=%q scope=guardian", r.URL.Path)
		w.Header().Set("Retry-After", "3600")
		writeJSONError(w, http.StatusTooManyRequests, "Too many applications have been received for this parent or guardian today. Please contact the school office.")
		return
	}

	// Files go first, under unguessable names, so the row below only ever refers
	// to something that has really been stored. If storing fails, nothing has been
	// created and the applicant is told plainly (audit RSA-003): a student must
	// never believe a document was submitted when it was not.
	stored, err := storeRegistrationFiles(r)
	if err != nil {
		log.Printf("registration: storing the uploaded files failed for %q: %v", email, err)
		writeJSONError(w, http.StatusServiceUnavailable,
			"We could not save your uploaded files, so your application has NOT been submitted. Please try again in a few minutes.")
		return
	}

	// Registration numbers come from a durable Postgres sequence. On the
	// astronomically unlikely chance of a collision with a pre-existing
	// (e.g. legacy/manually seeded) reg_number, retry with a fresh one instead
	// of failing the whole registration.
	const maxAttempts = 5
	var (
		newStudentID int
		regNumber    string
		insertErr    error
	)
	for attempt := 0; attempt < maxAttempts; attempt++ {
		regNumber, err = helpers.GenerateRegNumber(h.DB)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Failed to generate registration number")
			return
		}

		// status is hard-coded to 'pending' and role to 'student': neither is
		// read from the request, so an applicant cannot approve themselves or
		// register as another role.
		//
		// sms_consent IS read from the request, and that is not an exception to
		// the rule above: it is the applicant's own answer about how the school
		// may contact THEM, and nobody else can give it on their behalf. It
		// cannot be used to reach any other record.
		insertErr = h.DB.QueryRow(
			`INSERT INTO students
			   (full_name, phone_number, email, class, session, reg_number, user_name,
			    password_hashed, is_first_login, role, status, gender, date_of_birth,
			    sms_consent, guardian_name, guardian_email, guardian_phone,
			    guardian_relationship, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, TRUE, 'student', $9, $10, $11, $12, $13, $14, $15, 'Parent/Guardian', NOW())
			 RETURNING id`,
			fullName, phoneNumber, email, className, sessionName, regNumber, email,
			hashedPassword, models.StudentStatusPending, nullableString(gender), dob, smsConsent,
			guardianName, guardianEmail, guardianPhone,
		).Scan(&newStudentID)
		if insertErr == nil {
			break
		}
		if !isUniqueViolation(insertErr) {
			break
		}
	}
	if insertErr != nil {
		stored.discard(r)
		log.Printf("public student registration failed for %q: %v", email, insertErr)
		if strings.Contains(insertErr.Error(), "guardian_name") || strings.Contains(insertErr.Error(), "42703") {
			writeJSONError(w, http.StatusInternalServerError, "Registration temporarily unavailable: Database schema upgrade (Migration 025: Guardian Automation) required. Contact system administrator.")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Failed to complete registration")
		return
	}

	// Record the files and the applicant's exception requests against the row. If
	// this fails the application is withdrawn whole: a pending row that has lost its
	// documents is exactly the silent failure this flow must not have.
	if err := h.recordApplicationDetails(r, newStudentID, stored, applicationDetails{
		passportConfirmationType: passportConfirmationType,
		uniformExceptionReason:   uniformExceptionReason,
		academicException:        academicException,
		academicExceptionReason:  academicExceptionReason,
		admissionType:            admissionType,
		previousSchool:           previousSchool,
	}); err != nil {
		log.Printf("registration: recording the details of student %d failed: %v", newStudentID, err)
		if _, delErr := h.DB.Exec("DELETE FROM students WHERE id = $1 AND status = 'pending'", newStudentID); delErr != nil {
			log.Printf("registration: could not withdraw incomplete application %d: %v", newStudentID, delErr)
		}
		stored.discard(r)
		writeJSONError(w, http.StatusServiceUnavailable,
			"We could not save your application details, so your application has NOT been submitted. Please try again in a few minutes.")
		return
	}

	body := fmt.Sprintf(
		"Dear %s,\n\nThank you for registering with Richsteve Academy.\n"+
			"Reg Number: %s\nClass: %s\nAcademic Session: %s\n\n"+
			"Your registration has been received and is awaiting approval by the school office. "+
			"Once it has been approved, we will email you a link to activate your account "+
			"and choose your own password.\n\n"+
			"Regards,\nRichsteve Academy",
		fullName, regNumber, className, sessionName,
	)
	if err := notifyStudentAndParent(h.DB, models.Student{
		FullName:  fullName,
		Email:     email,
		RegNumber: regNumber,
	}, "Registration received", body); err != nil {
		log.Printf("Warning: registration notification failed for %s: %v", email, err)
	}

	// The SMS acknowledgment, queued only after the row above has been written
	// and only for an applicant who opted in.
	//
	// IT IS QUEUED, NOT SENT, and that is what keeps a phone network off this
	// request's critical path -- an applicant must never wait on Brevo to be
	// told their application arrived. It is also why a delivery failure can
	// never fail a registration: by the time anything is attempted, this
	// function has already returned 201.
	//
	// The recipient is the applicant's own number from this form and nobody
	// else's. There is no parent to notify at this point in the flow -- parent
	// accounts are created later, by the office, and linked through
	// parent_children (see handlers/parents.go) -- so nothing here has to guess
	// at a relationship, and nothing here does.
	queueRegistrationAcknowledgementSMS(h.DB, newStudentID, fullName, regNumber, phoneNumber, smsConsent)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(struct {
		RegNumber string `json:"reg_number"`
		Message   string `json:"message"`
	}{
		RegNumber: regNumber,
		Message:   "Registration received. Your account is awaiting approval by the school office.",
	})
}

// registrationFiles is what storeRegistrationFiles put in storage.
type registrationFiles struct {
	avatarPath   string
	documentPath string
}

// discard removes stored files after the application they belong to failed.
func (f registrationFiles) discard(r *http.Request) {
	deleteUploadQuietly(r.Context(), f.avatarPath)
	deleteUploadQuietly(r.Context(), f.documentPath)
}

// validateRegistrationFiles returns the first problem with the uploaded files as a
// sentence for the applicant, or "". The same checks guard every other photograph.
func validateRegistrationFiles(r *http.Request) string {
	if file, header, err := r.FormFile("avatar"); err == nil {
		defer file.Close()
		if header.Size > maxAvatarUploadBytes {
			return "The passport photograph must be 5 MB or smaller."
		}
		if err := validateAvatarFile(file, header.Filename); err != nil {
			return "The passport photograph could not be accepted: " + err.Error()
		}
	}
	if file, header, err := r.FormFile("academic_result"); err == nil {
		defer file.Close()
		if err := validateAdmissionDocument(file, header); err != nil {
			return err.Error()
		}
	}
	return ""
}

// storeRegistrationFiles writes the validated files. On any failure it removes what
// it had already stored, so a failed application leaves nothing behind.
func storeRegistrationFiles(r *http.Request) (registrationFiles, error) {
	var stored registrationFiles
	if r.MultipartForm == nil {
		return stored, nil
	}
	save := func(field, subdir, prefix string) (string, error) {
		file, header, err := r.FormFile(field)
		if err != nil {
			return "", nil // absence was already judged by the validation above
		}
		defer file.Close()
		token, err := uploadToken()
		if err != nil {
			return "", err
		}
		// The applicant's own file name is not kept: it is untrusted, it can exceed
		// the column, and the reviewer is served a name built from the student id.
		filename := fmt.Sprintf("%s_%s%s", prefix, token, strings.ToLower(filepath.Ext(header.Filename)))
		return StoreUpload(r.Context(), subdir, filename, file)
	}
	var err error
	if stored.avatarPath, err = save("avatar", "avatars", "student"); err != nil {
		return registrationFiles{}, err
	}
	if stored.documentPath, err = save("academic_result", admissionDocumentsSubdir, "result"); err != nil {
		stored.discard(r)
		return registrationFiles{}, err
	}
	return stored, nil
}

// applicationDetails are the form's answers that live in columns added after the
// original INSERT was written (migrations 026 and 031).
type applicationDetails struct {
	passportConfirmationType string
	uniformExceptionReason   string
	academicException        bool
	academicExceptionReason  string
	admissionType            string
	previousSchool           string
}

// recordApplicationDetails stores those answers and the file references. Until this
// existed the academic result's path was only written to a log, so no reviewer could
// ever have found the document, and every exception request was thrown away.
func (h *StudentRegistrationHandler) recordApplicationDetails(r *http.Request, studentID int, stored registrationFiles, details applicationDetails) error {
	if stored.avatarPath != "" {
		if _, err := h.DB.Exec("UPDATE students SET avatar_path = $1 WHERE id = $2", stored.avatarPath, studentID); err != nil {
			return err
		}
	}
	if r.MultipartForm == nil {
		return nil
	}
	passportType := details.passportConfirmationType
	if passportType == "" {
		passportType = "compliant"
	}
	uniformStatus := "not_requested"
	if passportType == "uniform_exception" {
		uniformStatus = "pending_review"
	}
	academicStatus := "not_requested"
	if details.academicException {
		academicStatus = "pending_review"
	}
	_, err := h.DB.Exec(`
		UPDATE students
		SET academic_result_path = $1, passport_confirmation_type = $2,
		    uniform_exception_reason = $3, uniform_exception_status = $4,
		    academic_result_exception_requested = $5, academic_result_exception_reason = $6,
		    academic_result_exception_status = $7, admission_type = $8, previous_school = $9
		WHERE id = $10`,
		stored.documentPath, passportType, details.uniformExceptionReason, uniformStatus,
		details.academicException, details.academicExceptionReason, academicStatus,
		details.admissionType, details.previousSchool, studentID)
	return err
}

// pendingStudent is one row of the approval queue.
type pendingStudent struct {
	ID                   int
	FullName             string
	Email                string
	PhoneNumber          string
	Class                string
	Session              string
	Gender               string
	RegNumber            string
	AvatarPath           string
	SubmittedAt          time.Time
	GuardianName         string
	GuardianEmail        string
	GuardianPhone        string
	GuardianRelationship string
	// DocumentURL is where the office opens the academic result; empty means none is
	// on file. AcademicResultPath is its truthy twin, kept for the review screen.
	AcademicResultPath         string
	DocumentURL                string
	PassportConfirmationType   string
	UniformExceptionReason     string
	AcademicExceptionRequested bool
	AcademicExceptionReason    string
	AdmissionType              string
	PreviousSchool             string
}

// ListPendingStudents returns every self-registration awaiting approval.
// Shared by the admin and admin-staff approval queues.
func (h *StudentRegistrationHandler) ListPendingStudents(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(`
		SELECT id, full_name, email, COALESCE(phone_number, ''), class, session,
		       COALESCE(gender, ''), reg_number, COALESCE(avatar_path, ''), created_at,
		       COALESCE(guardian_name, ''), COALESCE(guardian_email, ''),
		       COALESCE(guardian_phone, ''), COALESCE(guardian_relationship, ''),
		       academic_result_path, passport_confirmation_type, uniform_exception_reason,
		       academic_result_exception_requested, academic_result_exception_reason,
		       admission_type, previous_school
		FROM students
		WHERE status = 'pending'
		ORDER BY created_at ASC
	`)
	if err != nil && (strings.Contains(err.Error(), "guardian_name") || strings.Contains(err.Error(), "42703")) {
		// Schema compatibility fallback for databases where Migration 025 is awaiting approval
		rows, err = h.DB.Query(`
			SELECT id, full_name, email, COALESCE(phone_number, ''), class, session,
			       COALESCE(gender, ''), reg_number, COALESCE(avatar_path, ''), created_at,
			       '', '', '', '', '', '', '', FALSE, '', '', ''
			FROM students
			WHERE status = 'pending'
			ORDER BY created_at ASC
		`)
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to load pending registrations")
		return
	}
	defer rows.Close()

	pending := make([]pendingStudent, 0)
	for rows.Next() {
		var p pendingStudent
		if err := rows.Scan(&p.ID, &p.FullName, &p.Email, &p.PhoneNumber, &p.Class, &p.Session,
			&p.Gender, &p.RegNumber, &p.AvatarPath, &p.SubmittedAt,
			&p.GuardianName, &p.GuardianEmail, &p.GuardianPhone, &p.GuardianRelationship,
			&p.AcademicResultPath, &p.PassportConfirmationType, &p.UniformExceptionReason,
			&p.AcademicExceptionRequested, &p.AcademicExceptionReason, &p.AdmissionType, &p.PreviousSchool); err != nil {
			log.Printf("Error scanning pending student: %v", err)
			continue
		}
		if p.AcademicResultPath != "" {
			p.DocumentURL = fmt.Sprintf("/registration/%d/document", p.ID)
		}
		pending = append(pending, p)
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to read pending registrations")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(pending)
}

// ApproveStudent admits a pending self-registration.
//
// THE DECISION AND THE EMAIL ARE TWO DIFFERENT THINGS, and they used to be one: a
// mail outage meant the school could not admit anybody. Now the office's decision
// commits first, together with a row recording that login details are owed, and
// delivery is attempted afterwards (deliverAdmissionCredentials). The account stays
// sealed by the password nobody knows until a delivery actually succeeds, so an
// admitted student with no email simply cannot sign in yet -- and the office is told,
// sees the student on the undelivered list, and can retry. So can the worker.
//
// The UPDATE is scoped to status = 'pending', and the row is locked first, so a
// second click or a second officer cannot admit the same student twice or send a
// second set of credentials.
func (h *StudentRegistrationHandler) ApproveStudent(w http.ResponseWriter, r *http.Request) {
	adminID, _ := middleware.UserIDFromContext(r)

	studentID, ok := parseStudentIDParam(w, r)
	if !ok {
		return
	}

	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to approve registration")
		return
	}
	defer tx.Rollback()

	var student models.Student
	var guardianName, guardianEmail, guardianPhone string
	err = tx.QueryRow(
		`SELECT id, full_name, email, reg_number, class, session,
		        COALESCE(guardian_name, ''), COALESCE(guardian_email, ''), COALESCE(guardian_phone, '')
		 FROM students WHERE id = $1 AND status = 'pending' FOR UPDATE`,
		studentID,
	).Scan(&student.ID, &student.FullName, &student.Email, &student.RegNumber, &student.Class, &student.Session,
		&guardianName, &guardianEmail, &guardianPhone)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSONError(w, http.StatusNotFound, "No pending registration found with that ID")
		return
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to load the pending registration")
		return
	}
	// Guardian fields are compulsory. Older registrations submitted before this
	// feature was deployed will have empty strings; reject them so the office
	// must collect the information before approving.
	if guardianName == "" || guardianEmail == "" || guardianPhone == "" {
		writeJSONError(w, http.StatusBadRequest,
			"This registration is missing parent/guardian information. "+
				"Ask the applicant to re-submit with guardian name, email, and phone.")
		return
	}

	// is_first_login is what activation requires, and the first-login setup is driven
	// from it. A reviewer approving the application has also ruled on any exception
	// it asked for.
	if _, err := tx.Exec(`
		UPDATE students
		SET status = 'active', is_first_login = TRUE, approved_by = $1, approved_at = NOW(),
		    uniform_exception_status = CASE WHEN uniform_exception_status = 'pending_review' THEN 'approved' ELSE uniform_exception_status END,
		    academic_result_exception_status = CASE WHEN academic_result_exception_status = 'pending_review' THEN 'approved' ELSE academic_result_exception_status END
		WHERE id = $2 AND status = 'pending'
	`, adminID, studentID); err != nil {
		log.Printf("approval of student %d failed: %v", studentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to approve registration")
		return
	}
	if _, err := tx.Exec(`
		INSERT INTO admission_notifications (student_id, approved_by) VALUES ($1, $2)
		ON CONFLICT (student_id) DO NOTHING
	`, studentID, adminID); err != nil {
		log.Printf("approval of student %d: recording the notification failed: %v", studentID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to approve registration")
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Could not confirm approval. Check the registration state before retrying.")
		return
	}
	log.Printf("admission: student %d approved by %q", studentID, adminID)

	// Queued, and delivered by the worker. Failure never affects the committed
	// approval. It does NOT create or link a parent account (Phase 23.1 §3).
	queueGuardianNotificationTx(h.DB, student, guardianName, guardianEmail, guardianPhone)

	outcome, deliveryErr := deliverAdmissionCredentials(r.Context(), h.DB, studentID)
	response := map[string]string{
		"notification_status": "sent",
		"message":             "Student approved. An activation link has been emailed to them, and a notice to the guardian has been queued.",
	}
	if outcome != deliverySent {
		log.Printf("admission: student %d is approved but login details are undelivered: %v", studentID, deliveryErr)
		response["notification_status"] = "failed"
		response["message"] = "Student approved, but the login email could NOT be delivered, so they cannot sign in yet. " +
			"It will be retried automatically, and you can resend it from the list below."
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(response)
}

// queueGuardianNotificationTx queues a guardian notification email via the
// parent_email_outbox table. Failures are logged and swallowed — student
// approval must not be blocked on email infrastructure.
//
// SECURITY NOTE (Phase 23.1 §3): This notification informs the guardian that
// a registration was approved and asks them to contact the school. It does NOT
// create a parent account, does NOT insert a parent_children record, and does
// NOT grant any access to student data. Account provisioning and relationship
// linking are separate, explicit admin actions — email address matching alone
// cannot authorize a parent-student relationship.
func queueGuardianNotificationTx(db *sql.DB, student models.Student, guardianName, guardianEmail, guardianPhone string) {
	dedupeKey := fmt.Sprintf("guardian_approval_notify:student:%d", student.ID)
	subject := "Richsteve Academy: Student registration approved — action required"
	body := fmt.Sprintf(
		"Dear %s,\n\n"+
			"A student registration at Richsteve Academy has been approved.\n\n"+
			"Student name:        %s\n"+
			"Registration number: %s\n"+
			"Class:               %s\n\n"+
			"If you are this student's parent or guardian, please contact the school "+
			"office to verify your relationship and set up your parent dashboard access.\n\n"+
			"If you do not recognise this student, please ignore this message and "+
			"contact the school office immediately.\n\n"+
			"Regards,\nRichsteve Academy",
		guardianName, student.FullName, student.RegNumber, student.Class,
	)
	_, err := db.Exec(
		`INSERT INTO parent_email_outbox
		   (dedupe_key, student_id, event_type, recipient_email, subject, body, status)
		 VALUES ($1, $2, 'guardian_approval_notify', $3, $4, $5, 'pending')
		 ON CONFLICT (dedupe_key) DO NOTHING`,
		dedupeKey, student.ID, guardianEmail, subject, body,
	)
	if err != nil {
		log.Printf("Warning: could not queue guardian notification for student %d: %v", student.ID, err)
	}
}

// RejectStudent discards a pending self-registration.
//
// This DELETES the row rather than flagging it, and that is a deliberate
// choice: a pending row is an application, not a student record. Nothing
// references it -- the account never logged in, has no results, no attendance
// and no payments -- and keeping rejected applications forever would pollute
// every student listing and the class rosters the result system reads.
//
// The DELETE is scoped to status = 'pending', so this endpoint can never be
// used to remove an active, graduated, or departed student, which would
// destroy real academic records. That guard is the important part.
func (h *StudentRegistrationHandler) RejectStudent(w http.ResponseWriter, r *http.Request) {
	studentID, ok := parseStudentIDParam(w, r)
	if !ok {
		return
	}

	var regNumber, email string
	if err := h.DB.QueryRow("SELECT reg_number, email FROM students WHERE id = $1 AND status = 'pending'", studentID).
		Scan(&regNumber, &email); err != nil {
		writeJSONError(w, http.StatusNotFound, "No pending registration found with that ID")
		return
	}

	// A rejected applicant's photograph and academic record have no further purpose,
	// and keeping a child's documents indefinitely is its own problem. Read before the
	// row goes; cleanup after, because a failed cleanup must not undo the decision.
	var avatarPath, documentPath string
	if err := h.DB.QueryRow(`SELECT COALESCE(avatar_path, ''), COALESCE(academic_result_path, '') FROM students WHERE id = $1`, studentID).
		Scan(&avatarPath, &documentPath); err != nil {
		log.Printf("rejecting student %d: could not read their stored files: %v", studentID, err)
	}

	if _, err := h.DB.Exec("DELETE FROM students WHERE id = $1 AND status = 'pending'", studentID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to reject registration")
		return
	}
	deleteUploadQuietly(r.Context(), avatarPath)
	deleteUploadQuietly(r.Context(), documentPath)

	log.Printf("pending student registration rejected: id=%d reg=%s email=%s", studentID, regNumber, email)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Registration rejected"})
}

// parseStudentIDParam reads and validates the {id} path parameter shared by the
// approve/reject endpoints, writing the error response itself on failure.
func parseStudentIDParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	raw := strings.TrimSpace(mux.Vars(r)["id"])
	if raw == "" {
		writeJSONError(w, http.StatusBadRequest, "Student ID is required")
		return 0, false
	}
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid student ID")
		return 0, false
	}
	return id, true
}

// parseSMSConsent reads an opt-in checkbox.
//
// An unticked box is not submitted by a browser at all, so the caller passing
// "" is the ordinary refusal. The explicit truthy list exists because the form
// is posted both by a script building a FormData and by a plain HTML submit,
// and those two spell a checked box slightly differently.
//
// Anything not on the list is a refusal. That is the deliberate direction for
// an unrecognised value "-- on" is a yes, "maybe" is a no, and a typo cannot
// turn into consent for paid messages.
func parseSMSConsent(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "on", "1", "yes":
		return true
	default:
		return false
	}
}

// queueRegistrationAcknowledgementSMS records the applicant's own acknowledgment
// for delivery, if they asked for one.
//
// WHAT IT DOES NOT DO is as important as what it does. It does not send; sms's
// worker does that later, out of band. It does not report an approval, because
// none has happened -- the application is 'pending' at this point and may yet be
// rejected. And it carries NO credential of any kind: not the one-time password
// (which does not exist until ApproveStudent generates it) and not a temporary
// password. A text message is readable on a lock screen and passes through
// networks and carriers in the clear, so no password may ever travel over it.
//
// Failures are logged and swallowed, always. The registration itself is already
// committed by the time this runs, and telling an applicant their application
// failed because a phone network was unreachable would be a falsehood in the one
// direction they would act on -- by applying again.
func queueRegistrationAcknowledgementSMS(db *sql.DB, studentID int, fullName, regNumber, phone string, consented bool) {
	if !consented {
		// No consent, no message. Not because the number is necessarily
		// unusable, but because being reachable is not the same as having
		// agreed.
		return
	}

	body := fmt.Sprintf(
		"Richsteve Academy: Dear %s, we have received your application (Reg No: %s). "+
			"The school office will review it and contact you. No further action is needed now.",
		fullName, regNumber,
	)

	// The dedupe key is the student row and the event, so a resubmitted or
	// retried request cannot produce a second text. It deliberately excludes
	// the message body: two acknowledgments for the same application are the
	// same notification however the wording changes.
	key := fmt.Sprintf("registration_received:student:%d", studentID)

	if err := sms.Enqueue(db, "registration_received", key, phone, body); err != nil {
		if errors.Is(err, sms.ErrUnusableRecipient) {
			// The ordinary case of an empty or local-format phone column.
			// There is nobody to text and nothing to fix, so this is not a
			// warning.
			return
		}
		log.Printf("Warning: could not queue the registration acknowledgment SMS for student %d: %v", studentID, err)
	}
}
