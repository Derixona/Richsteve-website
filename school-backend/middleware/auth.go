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

func resolveRoleByUserID(db *sql.DB, userID string) (string, bool) {
	if strings.TrimSpace(userID) == "admin" {
		return "admin", true
	}
	if strings.TrimSpace(userID) == "admin_staff" {
		return "staff", true
	}
	if db == nil {
		return "", false
	}
	if userID == "" {
		return "", false
	}
	var role string
	if err := db.QueryRow("SELECT role FROM students WHERE id = ? LIMIT 1", userID).Scan(&role); err == nil {
		return strings.ToLower(strings.TrimSpace(role)), true
	}
	if err := db.QueryRow("SELECT role FROM teachers WHERE id = ? LIMIT 1", userID).Scan(&role); err == nil {
		return strings.ToLower(strings.TrimSpace(role)), true
	}
	if err := db.QueryRow("SELECT role FROM parents WHERE id = ? LIMIT 1", userID).Scan(&role); err == nil {
		return strings.ToLower(strings.TrimSpace(role)), true
	}
	return "", false
}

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

			userID, ok := helpers.ValidateToken(token)
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, "Unauthorized")
				return
			}

			role, ok := resolveRoleByUserID(db, userID)
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, "Unauthorized")
				return
			}

			ctx := context.WithValue(r.Context(), userIDContextKey, userID)
			ctx = context.WithValue(ctx, roleContextKey, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
