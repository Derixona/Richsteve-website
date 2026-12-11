package handlers

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"school-backend/helpers"
	"school-backend/middleware"
	"school-backend/models"
	"strconv"
	"strings"
	//"unicode"
)

type AuthHandler struct {
	DB *sql.DB
}

// LoginRequest is the sign-in body.
//
// Role is READ AND IGNORED. It is what the old login form used to say which
// kind of account was signing in, and which table to look that account up in;
// the field is kept only so that a browser still holding a cached copy of that
// page -- or an older API client -- does not fail to sign in after this change.
// Nothing selects, grants or denies on its value: the account and its role are
// resolved server-side from the credentials alone. See AuthHandler.Login.
type LoginRequest struct {
	Role     string `json:"role"`
	ID       string `json:"id"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// authenticatedIdentity is the account a set of credentials was verified
// against, as the SERVER understands it: the ID and role that will be written
// into the token, never anything the caller supplied.
type authenticatedIdentity struct {
	userID string
	// role is always one of the canonical helpers.Role* values. Each source
	// below maps the value it read from its own table into that vocabulary
	// before returning, so everything downstream -- the token, the redirect, and
	// every RequireRole guard the account later meets -- compares the same
	// spelling.
	role string
	name string
}

// loginRejection ends a sign-in attempt with a response.
//
// It carries the status and the message together because the two must agree:
// the generic "Invalid credentials" every credential failure shares is only
// generic if no other path can be distinguished by it.
type loginRejection struct {
	status  int
	message string
}

// invalidCredentials is the single answer to "no such account" and "wrong
// password" -- and, deliberately, to "that identifier matches a row whose
// stored role is not one this school issues". Telling them apart would let an
// attacker enumerate which identifiers exist, which is the one thing the login
// endpoint must not do.
func invalidCredentials() *loginRejection {
	return &loginRejection{status: http.StatusUnauthorized, message: "Invalid credentials"}
}

// signingInFailed is the answer to a database failure during sign-in. It says
// nothing about which lookup failed or what it found, so a client cannot use a
// sick database as an oracle; the cause goes to the server log instead.
func signingInFailed() *loginRejection {
	return &loginRejection{
		status:  http.StatusInternalServerError,
		message: "Unable to sign you in right now. Please try again.",
	}
}

// credentialSource checks one place an account can live, and answers one of
// three ways:
//
//   - (identity, nil)      -- the credentials belong to this account;
//   - (nil, nil)           -- this identifier is nothing here (or its password
//     did not match this row), so the next source may still have it;
//   - (nil, rejection)     -- stop: a refusal that ends the attempt.
//
// A source returns an identity ONLY after verifying the password against that
// row's own hash, which is what makes the fixed order below safe: where one
// identifier exists in two tables at once, the row that wins is the one whose
// password was actually typed.
type credentialSource func(identifier, password string) (*authenticatedIdentity, *loginRejection)

// LoginResponse is what a successful sign-in returns.
//
// Redirect is the server's answer to "where does this account belong", derived
// from the verified role via helpers.DashboardPathForRole. The client navigates
// to it, and the server independently protects it: every dashboard it can name
// is registered in main.go behind AuthMiddleWare and RequireRole, so following
// the redirect grants nothing that a typed URL would not have to earn too.
type LoginResponse struct {
	Token    string `json:"token"`
	Role     string `json:"role"`
	UserName string `json:"user_name"`
	Redirect string `json:"redirect"`
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// Login signs in ANY account this school issues: a student, a teacher, a
// parent, admin staff, or the administrator.
//
// The caller submits credentials and nothing else; there is no role selector on
// the form and none is honoured here. What this handler does, in order, is:
//
//  1. read the identifier and password from the request,
//  2. find the account they belong to -- one lookup per place an account can
//     live, each of which verifies the password against that row's own hash
//     (detectIdentity),
//  3. take the ROLE from the account row the server just read, never from the
//     request,
//  4. map that role to its dashboard through the one central mapping
//     (helpers.DashboardPathForRole), refusing an unrecognised role outright,
//  5. issue the session token and the cookie,
//  6. return the role and its landing page so the browser can navigate.
//
// Nothing in the request body, the URL, a query parameter or browser storage
// can influence steps 3 to 6. A "role" field on the body is accepted and
// ignored -- see LoginRequest -- so a client cannot ask to be looked up as an
// administrator, and cannot claim a role it was not issued.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	// A successful response includes a session token; never store it in a cache.
	w.Header().Set("Cache-Control", "no-store")
	var creds LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&creds); err != nil {
		if isBodyTooLarge(err) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "The request is too large.")
			return
		}
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Either field may carry the identifier: the form posts "email", and older
	// API clients post "id". They mean the same thing -- the one identifier the
	// user knows, which for a student may be a registration number and for an
	// employee an employee number or username.
	identifier := strings.TrimSpace(creds.Email)
	if identifier == "" {
		identifier = strings.TrimSpace(creds.ID)
	}
	// Passwords are parent-selected. Preserve them exactly, including whitespace.
	password := creds.Password
	if identifier == "" || password == "" {
		writeJSONError(w, http.StatusBadRequest, "Enter your email, ID or username and your password.")
		return
	}

	identity, rejection := h.detectIdentity(identifier, password)
	if rejection != nil {
		writeJSONError(w, rejection.status, rejection.message)
		return
	}

	// The role is now a value read from a server-side row. This is the last
	// place it is checked before a session exists, and it is the reason an
	// account whose stored role is unknown gets no session at all: there is no
	// default dashboard, and least of all an administrative one.
	dashboard, knownRole := helpers.DashboardPathForRole(identity.role)
	if !knownRole {
		log.Printf("login: refusing to sign in an account whose stored role has no dashboard mapped to it")
		writeJSONError(w, http.StatusForbidden, "Your account is not permitted to sign in. Please contact the school office.")
		return
	}

	token, err := helpers.GenerateToken(identity.userID, identity.role)
	if err != nil {
		log.Printf("login: could not issue a session: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to generate token")
		return
	}
	// The auth cookie carries the JWT, so it must travel only over HTTPS in
	// production (APP_DEBUG unset). During local development (APP_DEBUG=true)
	// the app runs on plain HTTP, so the Secure flag is disabled there --
	// otherwise the browser would refuse to store the cookie entirely.
	secureCookie := !debugEnabled()
	http.SetCookie(w, &http.Cookie{
		Name:     "auth_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(LoginResponse{
		Token:    token,
		Role:     identity.role,
		UserName: identity.name,
		Redirect: dashboard,
	})
}

// detectIdentity finds the account a set of credentials belongs to, and the
// role that account holds, using nothing but server-side data.
//
// THE ORDER IS FIXED, and it is not a guess about which kind of account is most
// likely. The three identity tables (students, teachers, parents) each have
// their own sequence, and an identifier is not guaranteed unique across them:
// nothing in the schema stops a student's email from also being a parent's
// username or a teacher's employee number. Running the lookups in a fixed order
// and letting the password settle a collision is what makes this deterministic.
// A source only returns an identity once the submitted password has matched
// that row's own hash, so where two rows answer to one identifier, the one that
// signs in is the one whose password was actually typed -- never simply the
// first table in this list.
//
// The two environment-configured accounts (the administrator and the
// admin-staff account) are checked first because their identifiers are fixed by
// configuration rather than by a row, and their passwords are verified the same
// way as everything else. An unconfigured one is skipped silently: a
// deployment without an admin account must not announce that fact to whoever
// asks for it.
func (h *AuthHandler) detectIdentity(identifier, password string) (authenticatedIdentity, *loginRejection) {
	for _, source := range []credentialSource{
		h.matchConfiguredAdmin,
		h.matchConfiguredAdminStaff,
		h.matchTeacherAccount,
		h.matchParentAccount,
	} {
		identity, rejection := source(identifier, password)
		if rejection != nil {
			return authenticatedIdentity{}, rejection
		}
		if identity != nil {
			return *identity, nil
		}
	}

	// Every account this school issues has now been asked and none of them
	// answered. The caller learns nothing more than that -- see
	// invalidCredentials -- but the operator is given the one fact that turns
	// "Invalid credentials" in a support request into an answer: whether this
	// deployment has an administrator configured at all. A missing
	// ADMIN_PASSWORD_HASH and a mistyped password are the same sentence to the
	// person signing in, and completely different problems to fix.
	//
	// It names no identifier, no password and no hash -- only a yes or a no.
	adminID, adminHash := configuredAccount("ADMIN_ID", "ADMIN_PASSWORD_HASH", "ADMIN_PASSWORD_HASH_B64")
	log.Printf("login: no account matched the supplied identifier (administrator account configured: %t)", adminID != "" && adminHash != "")

	return authenticatedIdentity{}, invalidCredentials()
}

// configuredAccount reads an environment-configured account's identifier and
// password hash for the named variables.
//
// The hash may be given either literally or base64-encoded, and the encoded
// form is only consulted when the literal one is empty -- the ordering the
// login handler has always used for these two accounts, kept here so both of
// them read their configuration exactly the same way.
func configuredAccount(idVar, hashVar, encodedHashVar string) (id string, hash string) {
	id = strings.TrimSpace(os.Getenv(idVar))
	hash = strings.TrimSpace(os.Getenv(hashVar))
	if hash == "" {
		if encoded := strings.TrimSpace(os.Getenv(encodedHashVar)); encoded != "" {
			if decoded, err := base64.StdEncoding.DecodeString(encoded); err == nil {
				hash = strings.TrimSpace(string(decoded))
			}
		}
	}
	return id, hash
}

// configuredAccountSpec is what checkConfiguredAccount needs to know about one
// environment-configured account: where its identifier and hash live, how to
// describe it in the log, and the identity to hand back when its password
// verifies.
type configuredAccountSpec struct {
	idVar          string
	hashVar        string
	encodedHashVar string
	// description is how this account is named in a log line. It is never sent
	// to a client.
	description string
	identity    authenticatedIdentity
}

// sameIdentifier reports whether a submitted identifier is the configured one.
//
// Case and surrounding space are folded, which is what every OTHER identity
// source already does: the students, teachers and parents lookups all compare
// with LOWER() on both sides, precisely because an identifier typed by a person
// is not guaranteed to be capitalised the way it was stored. The configured
// accounts were the one remaining place where a correct identifier had to be
// spelled exactly, and the rule is invisible to whoever is signing in -- a phone
// keyboard capitalises the first letter of a text field, and a browser's
// autofill restores whatever was saved, so "Admin@rccu.ng" arrives where
// "admin@rccu.ng" was configured and the answer is the same "Invalid
// credentials" a wrong password gets.
//
// This weakens nothing. An identifier is not a secret and letter case is not an
// access control; the password is, and it is still verified on its own,
// immediately after, against the configured hash.
func sameIdentifier(submitted, configured string) bool {
	return strings.EqualFold(strings.TrimSpace(submitted), strings.TrimSpace(configured))
}

// checkConfiguredAccount verifies credentials against one environment-configured
// account, and is what both the administrator and the admin-staff account are
// checked with.
//
// Two failures that used to be indistinguishable from the outside are named in
// the server log here, because they are not the same problem to fix and neither
// can be reported to the caller without saying which accounts exist:
//
//   - a stored hash bcrypt cannot read at all (a "$" expanded by a hosting
//     dashboard, a quote left around the value, a truncated value) means NO
//     password can ever match this account;
//   - an identifier that matched with a password that did not.
//
// Both lines carry no password, no hash and no identifier.
func (h *AuthHandler) checkConfiguredAccount(account configuredAccountSpec, identifier, password string) (*authenticatedIdentity, *loginRejection) {
	id, hash := configuredAccount(account.idVar, account.hashVar, account.encodedHashVar)
	// An account this deployment does not configure is skipped silently: a
	// school with no administrator configured must not announce that fact to
	// whoever asks for it. detectIdentity logs the configuration state only once
	// a sign-in has failed on every account.
	if id == "" || hash == "" || !sameIdentifier(identifier, id) {
		return nil, nil
	}

	effectiveHash := helpers.EffectiveAdminPasswordHash(h.DB, id, hash)
	if !helpers.IsUsablePasswordHash(effectiveHash) {
		log.Printf("login: the %s account's password hash cannot be read by bcrypt (check %s / %s, or the stored override); no password can match it until that is corrected", account.description, account.hashVar, account.encodedHashVar)
		return nil, nil
	}
	if !helpers.CheckPasswordMatch(effectiveHash, password) {
		log.Printf("login: the %s account's identifier was recognised but the password did not match", account.description)
		return nil, nil
	}

	identity := account.identity
	return &identity, nil
}

// matchConfiguredAdmin checks the administrator account configured through
// ADMIN_ID / ADMIN_PASSWORD_HASH (/ _B64), with any password change stored in
// admin_credentials taking precedence over the configured baseline.
func (h *AuthHandler) matchConfiguredAdmin(identifier, password string) (*authenticatedIdentity, *loginRejection) {
	return h.checkConfiguredAccount(configuredAccountSpec{
		idVar:          "ADMIN_ID",
		hashVar:        "ADMIN_PASSWORD_HASH",
		encodedHashVar: "ADMIN_PASSWORD_HASH_B64",
		description:    "administrator",
		identity:       authenticatedIdentity{userID: "admin", role: helpers.RoleAdmin, name: "Administrator"},
	}, identifier, password)
}

// matchConfiguredAdminStaff checks the environment-configured admin-staff
// account (ADMIN_STAFF_ID / ADMIN_STAFF_PASSWORD_HASH / _B64).
//
// It is a SEPARATE identity from an admin-staff employee stored as a row in the
// teachers table (which matchTeacherAccount handles via employee_role): this is
// the account behind ADMIN_STAFF_ID, and handlers/admin_settings.go,
// handlers/pages.go and handlers/parents.go all key off the user ID
// "admin_staff" for it. Both paths end at role "staff", so both land on
// /admin-staff/dashboard.
//
// This account is optional -- most deployments staff the office through the
// teachers table -- so an unconfigured ADMIN_STAFF_ID is not reported as a
// fault the way an unconfigured administrator is.
func (h *AuthHandler) matchConfiguredAdminStaff(identifier, password string) (*authenticatedIdentity, *loginRejection) {
	return h.checkConfiguredAccount(configuredAccountSpec{
		idVar:          "ADMIN_STAFF_ID",
		hashVar:        "ADMIN_STAFF_PASSWORD_HASH",
		encodedHashVar: "ADMIN_STAFF_PASSWORD_HASH_B64",
		description:    "admin staff",
		identity:       authenticatedIdentity{userID: "admin_staff", role: helpers.RoleStaff, name: "Admin Staff"},
	}, identifier, password)
}

// matchStudentAccount checks the students table.
func (h *AuthHandler) matchStudentAccount(identifier, password string) (*authenticatedIdentity, *loginRejection) {
	var studentID int
	var fullName, passwordHash, role, status string

	// status is fetched alongside the credentials so a self-registered account
	// that the school office has not yet approved can be stopped here. See the
	// pending check below.
	//
	// LOWER() on BOTH sides makes the lookup case-insensitive: a student who
	// types their email or registration number with different capitalisation
	// than it was stored with still logs in, instead of getting a misleading
	// "invalid credentials" error. identifier was already trimmed by the caller.
	//
	// The identifier set is the one this endpoint has always matched for
	// students -- email or registration number. A student's user_name is
	// deliberately NOT matched here: it is not a login credential anywhere in
	// the school's procedures, and adding it would widen what an identifier can
	// collide with for no operational gain.
	err := h.DB.QueryRow(
		"SELECT id, full_name, password_hashed, role, COALESCE(status, '') FROM students WHERE LOWER(email) = LOWER($1) OR LOWER(reg_number) = LOWER($1)",
		identifier,
	).Scan(&studentID, &fullName, &passwordHash, &role, &status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// No account with this identifier in this table. Spend the same
			// bcrypt work a real row would have cost, so response timing
			// cannot reveal whether the identifier exists anywhere.
			helpers.BurnDummyPasswordCheck(password)
			return nil, nil
		}
		log.Printf("login: the students lookup failed: %v", err)
		return nil, signingInFailed()
	}
	if !helpers.CheckPasswordMatch(passwordHash, password) {
		return nil, nil
	}

	// Past this point the password is verified, so the messages below may say
	// something about this account without becoming a way to discover which
	// identifiers exist.
	studentRole := strings.ToLower(strings.TrimSpace(role))
	// A students row carries "student"; an older one may carry "admin". Anything
	// else is a value this endpoint does not issue sessions for, and is treated
	// as no account here rather than mapped to something convenient.
	if studentRole != helpers.RoleStudent && studentRole != helpers.RoleAdmin {
		return nil, nil
	}

	// THE APPROVAL GATE. A student who self-registered through the public form
	// holds status='pending' until the school office admits them, and must not
	// receive a token before then -- without this check the whole registration
	// approval step would be decorative.
	//
	// The check sits AFTER password verification on purpose: rejecting on status
	// first would tell an attacker which email addresses exist without them
	// proving they know the password.
	if strings.EqualFold(strings.TrimSpace(status), models.StudentStatusPending) {
		return nil, &loginRejection{
			status:  http.StatusForbidden,
			message: "Your registration is still awaiting approval by the school office. You will be able to log in once it has been approved.",
		}
	}

	if strings.EqualFold(strings.TrimSpace(status), "inactive") {
		return nil, &loginRejection{status: http.StatusForbidden, message: "This account is inactive. Please contact the school office."}
	}
	// Student records no longer authenticate, including legacy sessions/accounts.
	return nil, nil
}

// matchTeacherAccount checks the teachers table, which is also where admin
// staff are stored.
func (h *AuthHandler) matchTeacherAccount(identifier, password string) (*authenticatedIdentity, *loginRejection) {
	var teacherID int
	var fullName, passwordHash, role, employeeRole string

	// This is the query that used to fail with
	//   teacher login lookup failed for "EMP-2026-000001": sql: no rows in result set
	// even though the teacher existed. The cause was an exact, case-sensitive
	// comparison: the stored email or employee number only differed from what
	// the teacher typed by letter case (or the teacher's identity was stored in
	// user_name rather than employee_number). Matching on LOWER() for email,
	// employee_number, AND user_name makes the lookup tolerant of all of that,
	// so the correct teacher record is found.
	err := h.DB.QueryRow(
		"SELECT id, full_name, password_hashed, role, COALESCE(employee_role, '') FROM teachers WHERE LOWER(email) = LOWER($1) OR LOWER(employee_number) = LOWER($1) OR LOWER(user_name) = LOWER($1)",
		identifier,
	).Scan(&teacherID, &fullName, &passwordHash, &role, &employeeRole)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// No account with this identifier in this table. Spend the same
			// bcrypt work a real row would have cost, so response timing
			// cannot reveal whether the identifier exists anywhere.
			helpers.BurnDummyPasswordCheck(password)
			return nil, nil
		}
		log.Printf("login: the teachers lookup failed: %v", err)
		return nil, signingInFailed()
	}
	if !helpers.CheckPasswordMatch(passwordHash, password) {
		return nil, nil
	}
	if strings.ToLower(strings.TrimSpace(role)) != helpers.RoleTeacher {
		return nil, nil
	}

	// Admin staff are stored in the teachers table like any other employee;
	// employee_role is what separates them. They get the "staff" role so the
	// token sends them to /admin-staff/dashboard, while every other
	// employee_role stays a plain "teacher".
	if strings.EqualFold(strings.TrimSpace(employeeRole), "admin staff") {
		return &authenticatedIdentity{userID: strconv.Itoa(teacherID), role: helpers.RoleStaff, name: fullName}, nil
	}
	return &authenticatedIdentity{userID: strconv.Itoa(teacherID), role: helpers.RoleTeacher, name: fullName}, nil
}

// matchParentAccount checks the parents table.
func (h *AuthHandler) matchParentAccount(identifier, password string) (*authenticatedIdentity, *loginRejection) {
	if phone, err := NormalizeParentPhone(identifier); err == nil {
		identifier = phone
	}
	var parentID int
	var fullName, passwordHash, role string

	// Case-insensitive match on email and user_name, for the same reasons as
	// the students and teachers lookups above.
	err := h.DB.QueryRow(
		"SELECT id, full_name, password_hashed, role FROM parents WHERE (LOWER(email) = LOWER($1) OR LOWER(user_name) = LOWER($1) OR phone_login = $1) AND status = 'active' AND is_active = TRUE",
		identifier,
	).Scan(&parentID, &fullName, &passwordHash, &role)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// No account with this identifier in this table. Spend the same
			// bcrypt work a real row would have cost, so response timing
			// cannot reveal whether the identifier exists anywhere.
			helpers.BurnDummyPasswordCheck(password)
			return nil, nil
		}
		log.Printf("login: the parents lookup failed: %v", err)
		return nil, signingInFailed()
	}
	if !helpers.CheckPasswordMatch(passwordHash, password) {
		return nil, nil
	}
	if strings.ToLower(strings.TrimSpace(role)) != helpers.RoleParent {
		return nil, nil
	}
	return &authenticatedIdentity{userID: strconv.Itoa(parentID), role: helpers.RoleParent, name: fullName}, nil
}

// currentSessionToken is the session token this request presented.
func currentSessionToken(r *http.Request) string {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(header, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	if authCookie, err := r.Cookie("auth_token"); err == nil {
		return strings.TrimSpace(authCookie.Value)
	}
	return ""
}

// Logout removes the user's token from the active token store and clears the auth cookie.
// It receives the request and deletes the current bearer token or cookie value if it is present.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {

	token := currentSessionToken(r)
	if token == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if err := helpers.DeleteToken(token); err != nil {
		log.Printf("logout: session revocation failed")
		writeJSONError(w, http.StatusServiceUnavailable, "Could not end your session. Please try again.")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "auth_token", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: !debugEnabled(), SameSite: http.SameSiteLaxMode})

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Logged out successfully"})

}

// ChangePassword lets a logged-in user update their password after validating the old one.
// It receives the current user ID from the request context and the old/new password values,
// verifies the current hash, stores the new bcrypt hash, and marks the first-login flag as false.
//
// Every failure replies with JSON ({"error": ...}), because that is what the
// settings pages parse. This handler previously used http.Error, which writes
// plain text: the browser's response.json() then threw, the real reason was
// discarded, and every failure -- wrong current password, expired session,
// missing row -- surfaced as the same generic "Password update failed".
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {

	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}

	userID, ok := middleware.UserIDFromContext(r)
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "Your session has expired. Please log in again.")
		return
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if role, _ := middleware.RoleFromContext(r); role == "parent" {
		if err := ValidateParentPassword(req.NewPassword); err != nil {
			writeJSONError(w, 400, err.Error())
			return
		}
	}
	if strings.TrimSpace(req.OldPassword) == "" || strings.TrimSpace(req.NewPassword) == "" {
		writeJSONError(w, http.StatusBadRequest, "Old and new passwords are required")
		return
	}
	if len(strings.TrimSpace(req.NewPassword)) < helpers.MinPasswordLength {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("New password must be at least %d characters", helpers.MinPasswordLength))
		return
	}

	var passwordHash, role string
	// Use the role from the verified token to pick the correct table, rather
	// than probing students -> teachers -> parents by ID. The three tables
	// each have their own auto-incrementing IDs, so the same numeric ID can
	// exist in more than one of them (student #5 AND parent #5). Probing by ID
	// could load and update the WRONG person's row -- an account-takeover bug.
	tokenRole, _ := middleware.RoleFromContext(r)
	tokenRole = strings.ToLower(strings.TrimSpace(tokenRole))
	var lookupTable string
	switch tokenRole {
	case "student":
		lookupTable = "students"
	case "teacher":
		lookupTable = "teachers"
	case "parent":
		lookupTable = "parents"
	case "admin", "staff":
		// The admin and admin-staff accounts are environment-configured, not
		// rows in these tables. They change their password through
		// AdminSettingsHandler.ChangeAdminPassword instead.
		writeJSONError(w, http.StatusBadRequest, "Please use the Settings page to change the administrator password")
		return
	default:
		writeJSONError(w, http.StatusForbidden, "Unsupported account type for this action")
		return
	}
	if err := h.DB.QueryRow("SELECT password_hashed, role FROM "+lookupTable+" WHERE id = $1", userID).Scan(&passwordHash, &role); err != nil {
		if err == sql.ErrNoRows {
			writeJSONError(w, http.StatusUnauthorized, "Your account could not be found. Please log in again.")
			return
		}
		log.Printf("change password lookup failed for %s %s: %v", tokenRole, userID, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not read your account right now. Please try again.")
		return
	}
	role = strings.ToLower(strings.TrimSpace(role))
	if role != "student" && role != "teacher" && role != "parent" {
		writeJSONError(w, http.StatusUnauthorized, "Your account could not be found. Please log in again.")
		return
	}

	if !helpers.CheckPasswordMatch(passwordHash, req.OldPassword) {
		writeJSONError(w, http.StatusUnauthorized, "Your current password is incorrect")
		return
	}
	newHash, err := helpers.HashPassword(req.NewPassword)
	if err != nil {
		writePasswordHashError(w, err, "change password")
		return
	}

	// The new password and the end of every other session commit together, so the
	// password cannot change while someone holding the old one stays signed in for
	// up to the 24 hours left on their token (audit RSA-009).
	tx, err := h.DB.BeginTx(r.Context(), nil)
	if err != nil {
		log.Printf("change password: begin failed for %s %s: %v", role, userID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update password")
		return
	}
	defer tx.Rollback() //nolint:errcheck

	tableName := role + "s"
	result, err := tx.Exec("UPDATE "+tableName+" SET password_hashed = $1, is_first_login = $2 WHERE id = $3", newHash, false, userID)
	if err != nil {
		log.Printf("change password update failed for %s %s: %v", role, userID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update password")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		writeJSONError(w, http.StatusUnauthorized, "Your account could not be found. Please log in again.")
		return
	}
	if _, err := tx.Exec(`DELETE FROM sessions WHERE user_id = $1 AND role = $2 AND token <> $3`, userID, tokenRole, currentSessionToken(r)); err != nil {
		log.Printf("change password: session revocation failed for %s %s: %v", role, userID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update password")
		return
	}
	if err := tx.Commit(); err != nil {
		log.Printf("change password: commit failed for %s %s: %v", role, userID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update password")
		return
	}
	if role == "student" {
		var student models.Student
		if err := h.DB.QueryRow("SELECT id, full_name, email, reg_number FROM students WHERE id = $1", userID).Scan(&student.ID, &student.FullName, &student.Email, &student.RegNumber); err == nil {
			body := fmt.Sprintf("Dear %s,\n\nYour password has been changed.\nIf you did not make this change please contact the school immediately.\n\nRegards,\nRichsteve Academy", student.FullName)
			if err := helpers.NotifyStudentAndParent(h.DB, student, "Password Changed", body); err != nil {
				log.Printf("Warning: password notification failed: %v", err)
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(struct {
		Message string `json:"message"`
	}{Message: "Password Updated Successfully"})
}
