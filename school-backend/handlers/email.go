package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"school-backend/email"
	"strings"
)

type EmailHandler struct {
	DB *sql.DB
}

func (h *EmailHandler) SendEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To      string `json:"to"`
		Subject string `json:"subject"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	req.To = strings.TrimSpace(req.To)
	req.Subject = strings.TrimSpace(req.Subject)
	req.Body = strings.TrimSpace(req.Body)
	if req.To == "" || req.Subject == "" || req.Body == "" {
		writeJSONError(w, http.StatusBadRequest, "To, subject and body are required")
		return
	}
	if err := email.SendEmail(req.To, req.Subject, req.Body); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Failed to send email: "+err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Email sent successfully"})
}
