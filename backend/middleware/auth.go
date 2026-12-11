package middleware

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"school-backend/helpers"
	"strings"

	"github.com/gorilla/mux"
)

func writeAuthError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// isHTMLRequest reports whether an unauthenticated request appears to be a browser
// page navigation expecting an HTML document rather than an API consumer.
func isHTMLRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if strings.EqualFold(r.Header.Get("X-Requested-With"), "xmlhttprequest") {
		return false
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	if !strings.Contains(accept, "text/html") {
		return false
	}
	// If the client explicitly prioritizes application/json over text/html, treat as API
	jsonIdx := strings.Index(accept, "application/json")
	if jsonIdx != -1 {
		htmlIdx := strings.Index(accept, "text/html")
		if jsonIdx < htmlIdx {
			return false
		}
	}
	return true
}

// sanitizeReturnPath validates that a redirect return path is a safe, relative
// application path on this origin, defending against open redirect vulnerabilities,
// scheme injection, CRLF injection, and protocol-relative URLs.
func sanitizeReturnPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// Must begin with a single slash; disallow protocol-relative URLs (//)
	// and backslashes which browsers or resolvers might normalize to slashes.
	if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.Contains(raw, "\\") {
		return ""
	}
	// Reject control characters (prevent CRLF / HTTP response splitting)
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x20 || raw[i] == 0x7f {
			return ""
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	// Must have no scheme and no host
	if parsed.Scheme != "" || parsed.Host != "" {
		return ""
	}
	// Path component must start with "/" and not "//"
	if !strings.HasPrefix(parsed.Path, "/") || strings.HasPrefix(parsed.Path, "//") {
		return ""
	}
	// Prevent loopback to login or logout, or redundant root
	cleanPath := path.Clean(parsed.Path)
	if cleanPath == "/login" || cleanPath == "/logout" || cleanPath == "/" || cleanPath == "." {
		return ""
	}
	return raw
}

// handleUnauthorized responds to unauthenticated requests by redirecting
// browser page navigations to /login with a validated return path, while
// returning a 401 JSON error for API calls and non-GET requests.
func handleUnauthorized(w http.ResponseWriter, r *http.Request) {
	if isHTMLRequest(r) {
		loginURL := "/login"
		var rawURI string
		if r != nil && r.URL != nil {
			rawURI = r.URL.RequestURI()
		}
		if returnPath := sanitizeReturnPath(rawURI); returnPath != "" {
			loginURL = "/login?return_to=" + url.QueryEscape(returnPath)
		}
		// Clear any invalid or expired auth cookie to avoid stale session state loops
		if r != nil {
			if _, err := r.Cookie("auth_token"); err == nil {
				http.SetCookie(w, &http.Cookie{
					Name:     "auth_token",
					Value:    "",
					Path:     "/",
					MaxAge:   -1,
					HttpOnly: true,
					SameSite: http.SameSiteLaxMode,
				})
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, loginURL, http.StatusSeeOther)
		return
	}
	writeAuthError(w, http.StatusUnauthorized, "Unauthorized")
}

type contextKey string

const userIDContextKey contextKey = "userID"
const roleContextKey contextKey = "role"

// UserIDFromContext safely reads the signed-in user's ID from the request context.
// It accepts the typed context key and keeps a small compatibility fallback for older handlers.
func UserIDFromContext(r *http.Request) (string, bool) {
	if r == nil {
		return "", false
	}
	if userID, ok := r.Context().Value(userIDContextKey).(string); ok && strings.TrimSpace(userID) != "" {
		return strings.TrimSpace(userID), true
	}
	if userID, ok := r.Context().Value("UserID").(string); ok && strings.TrimSpace(userID) != "" {
		return strings.TrimSpace(userID), true
	}
	return "", false
}

// RoleFromContext safely reads the role stored in the request context.
func RoleFromContext(r *http.Request) (string, bool) {
	if r == nil {
		return "", false
	}
	role, ok := r.Context().Value(roleContextKey).(string)
	if ok && strings.TrimSpace(role) != "" {
		return strings.ToLower(strings.TrimSpace(role)), true
	}
	if role, ok := r.Context().Value("Role").(string); ok && strings.TrimSpace(role) != "" {
		return strings.ToLower(strings.TrimSpace(role)), true
	}
	return "", false
}

// WithAuthContext returns a copy of r with userID and role attached to its context.
func WithAuthContext(r *http.Request, userID, role string) *http.Request {
	ctx := context.WithValue(r.Context(), userIDContextKey, userID)
	ctx = context.WithValue(ctx, roleContextKey, role)
	return r.WithContext(ctx)
}

// normalizeRole reduces the several spellings of a role to the one the router
// compares against, so that a guard written as RequireRole("staff") and a token
// carrying "ADMIN_STAFF" still match.
//
// It defers to helpers.NormalizeRole, which is also what turns a role into its
// post-login landing page (helpers.DashboardPathForRole): one file decides what
// "staff" means, so a role guard and the redirect a login performs cannot drift
// apart. The fallback keeps this package's older behaviour for a string it does
// not recognise -- compare it lowercased, so an unknown role matches only a
// guard that names that same unknown role and never a guard naming a known one.
func normalizeRole(role string) string {
	if normalized := helpers.NormalizeRole(role); normalized != "" {
		return normalized
	}
	return strings.ToLower(strings.TrimSpace(role))
}

// RequireRole returns middleware that permits only the supplied roles.
func RequireRole(allowed ...string) func(http.Handler) http.Handler {
	allowedMap := make(map[string]bool, len(allowed))
	for _, role := range allowed {
		allowedMap[normalizeRole(role)] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, ok := RoleFromContext(r)
			if !ok {
				handleUnauthorized(w, r)
				return
			}
			if !allowedMap[normalizeRole(role)] {
				writeAuthError(w, http.StatusForbidden, "Forbidden")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireAnyRole is retained for compatibility with existing route wiring.
func RequireAnyRole(allowed ...string) func(http.Handler) http.Handler {
	return RequireRole(allowed...)
}

// IsAdminOrAdminStaff reports whether the request identity is the main admin
// account or an admin-staff account. There are two kinds of admin-staff
// account, and both carry role "staff": the environment-configured office
// account (user ID "admin_staff") and employees stored in the teachers table
// with employee_role "Admin Staff", whose user ID is their teacher record ID
// (see handlers/auth.go matchTeacherAccount). Ordinary teachers carry role
// "teacher", never "staff", so the staff role IS the admin-staff distinction:
// there is no third, lesser kind of staff account to exclude.
func IsAdminOrAdminStaff(r *http.Request) bool {
	role, ok := RoleFromContext(r)
	if !ok {
		return false
	}
	switch normalizeRole(role) {
	case helpers.RoleAdmin, helpers.RoleStaff:
		return true
	}
	return false
}

// RequireAdminOrAdminStaff permits the main admin and admin-staff accounts
// (both the env office account and Admin Staff employees -- see
// IsAdminOrAdminStaff). All other roles are refused.
func RequireAdminOrAdminStaff(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := RoleFromContext(r); !ok {
			handleUnauthorized(w, r)
			return
		}
		if !IsAdminOrAdminStaff(r) {
			writeAuthError(w, http.StatusForbidden, "Forbidden")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireAdminStaff permits only admin-staff accounts (role "staff": the env
// office account and Admin Staff employees alike), for office pages under
// /admin-staff/. The main admin is refused here and uses the /admin pages.
func RequireAdminStaff(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := RoleFromContext(r); !ok {
			handleUnauthorized(w, r)
			return
		}
		role, _ := RoleFromContext(r)
		if normalizeRole(role) != helpers.RoleStaff {
			writeAuthError(w, http.StatusForbidden, "Forbidden")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// WithIdentity returns a copy of r carrying the same identity that
// AuthMiddleWare puts on a request once it has validated a token.
//
// It exists so a handler can be exercised directly, through the same context
// keys the middleware populates, rather than by standing up a JWT and a session
// row for every case. Handlers outside this package cannot set those keys
// themselves -- they are unexported precisely so that nothing can claim an
// identity without a token -- and a test that reached for a different key would
// be testing a request the real server never produces.
//
// This is NOT an authentication mechanism. It asserts an identity; it does not
// establish one. Nothing on a request path may call it.
func WithIdentity(r *http.Request, userID, role string) *http.Request {
	ctx := context.WithValue(r.Context(), userIDContextKey, userID)
	ctx = context.WithValue(ctx, roleContextKey, role)
	return r.WithContext(ctx)
}

// AuthMiddleWare validates the bearer/cookie token against the sessions
// table and attaches the user ID and role that were recorded for that
// token at login time, with employee-role validity rechecked server-side.
//
// NOTE: the role is intentionally read from the session record created at
// login (see helpers.GenerateToken), not guessed by probing the
// students/teachers/parents tables by ID. Those tables each have their own
// auto-incrementing primary key, so the same numeric ID can legitimately
// exist in more than one table (e.g. student #5 and parent #5). Re-deriving
// the role from ID alone previously caused the wrong role/permissions to be
// resolved whenever such an ID collision occurred.
func AuthMiddleWare(db *sql.DB) mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Set before any auth/role/ownership check, so successes, redirects
			// and errors all refuse storage of private pages and API responses.
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
			var token string
			if strings.HasPrefix(authHeader, "Bearer ") {
				token = strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
			} else if authCookie, err := r.Cookie("auth_token"); err == nil {
				token = strings.TrimSpace(authCookie.Value)
			}
			if token == "" {
				handleUnauthorized(w, r)
				return
			}

			userID, role, ok := helpers.ValidateToken(token)
			if !ok || strings.TrimSpace(role) == "" {
				handleUnauthorized(w, r)
				return
			}

			if role == "student" && r.URL.Path != "/logout" {
				writeAuthError(w, http.StatusForbidden, "Forbidden: student access has been retired. Please use a verified parent account.")
				return
			}
			if role == "parent" && db != nil && r.URL.Path != "/logout" {
				var active bool
				if err := db.QueryRowContext(r.Context(), "SELECT is_active AND status = 'active' FROM parents WHERE id = $1", userID).Scan(&active); err != nil || !active {
					handleUnauthorized(w, r)
					return
				}
			}
			ctx := context.WithValue(r.Context(), userIDContextKey, userID)
			ctx = context.WithValue(ctx, roleContextKey, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireStudentOnboardingComplete ensures that authenticated students who have not
// completed mandatory first-time setup (password change and valid passport photo) cannot
// access protected data and mutation endpoints.
func RequireStudentOnboardingComplete(db *sql.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, ok := RoleFromContext(r)
			if !ok || role != "student" {
				next.ServeHTTP(w, r)
				return
			}
			userID, ok := UserIDFromContext(r)
			if !ok || userID == "" || db == nil {
				next.ServeHTTP(w, r)
				return
			}

			var avatar, exceptionStatus string
			var isFirstLogin bool
			err := db.QueryRow("SELECT COALESCE(avatar_path, ''), is_first_login, COALESCE(uniform_exception_status, '') FROM students WHERE id = $1", userID).Scan(&avatar, &isFirstLogin, &exceptionStatus)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			trimmedAvatar := strings.TrimSpace(avatar)
			hasValidAvatar := trimmedAvatar != "" && !strings.HasSuffix(trimmedAvatar, "default-avatar.svg") &&
				(strings.HasPrefix(trimmedAvatar, "/static/uploads/") || strings.HasPrefix(trimmedAvatar, "http://") || strings.HasPrefix(trimmedAvatar, "https://"))
			// An approved uniform exception (reason given at application) stands
			// in for the passport photograph: the student cannot provide one.
			if exceptionStatus == "approved" {
				hasValidAvatar = true
			}

			if isFirstLogin || !hasValidAvatar {
				writeAuthError(w, http.StatusForbidden, "First-time login setup is incomplete. Please complete your account setup.")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
