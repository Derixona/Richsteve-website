package middleware

import (
	"context"
	"net/http"
	"school-backend/helpers"
	"strings"
)

func AuthMiddleWare(next http.Handler) http.Handler {

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authToken := r.Header.Get("Authorization")
		if authToken == "" {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		token := strings.TrimPrefix(authToken, "Bearer ")
		userID, ok := helpers.ValidateToken(token)
		if !ok {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		ctx := context.WithValue(r.Context(), "UserID", userID)

		next.ServeHTTP(w, r.WithContext(ctx))

	})
}
