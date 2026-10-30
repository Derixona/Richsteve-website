package middleware

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"school-backend/helpers"
	"strings"

	"github.com/gorilla/mux"
)

func writeAuthError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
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
				writeAuthError(w, http.StatusUnauthorized, "Unauthorized")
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
// token at login time.
//
// NOTE: the role is intentionally read from the session record created at
// login (see helpers.GenerateToken), not re-derived by probing the
// students/teachers/parents tables by ID. Those tables each have their own
// auto-incrementing primary key, so the same numeric ID can legitimately
// exist in more than one table (e.g. student #5 and parent #5). Re-deriving
// the role from ID alone previously caused the wrong role/permissions to be
// resolved whenever such an ID collision occurred.
func AuthMiddleWare(db *sql.DB) mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
			var token string
			if strings.HasPrefix(authHeader, "Bearer ") {
				token = strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
			} else if authCookie, err := r.Cookie("auth_token"); err == nil {
				token = strings.TrimSpace(authCookie.Value)
			}
			if token == "" {
				writeAuthError(w, http.StatusUnauthorized, "Unauthorized")
				return
			}

			userID, role, ok := helpers.ValidateToken(token)
			if !ok || strings.TrimSpace(role) == "" {
				writeAuthError(w, http.StatusUnauthorized, "Unauthorized")
				return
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

			var avatar string
			var isFirstLogin bool
			err := db.QueryRow("SELECT COALESCE(avatar_path, ''), is_first_login FROM students WHERE id = $1", userID).Scan(&avatar, &isFirstLogin)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			trimmedAvatar := strings.TrimSpace(avatar)
			hasValidAvatar := trimmedAvatar != "" && !strings.HasSuffix(trimmedAvatar, "default-avatar.svg") &&
				(strings.HasPrefix(trimmedAvatar, "/static/uploads/") || strings.HasPrefix(trimmedAvatar, "http://") || strings.HasPrefix(trimmedAvatar, "https://"))

			if isFirstLogin || !hasValidAvatar {
				writeAuthError(w, http.StatusForbidden, "First-time login setup is incomplete. Please complete your account setup.")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

