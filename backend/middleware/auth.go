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
	return "", false
}

func normalizeRole(role string) string {
	role = strings.ToLower(strings.TrimSpace(role))
	if role == "admin_staff" {
		return "staff"
	}
	return role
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
