package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"

	"school-backend/middleware"
)

// NotificationOutboxHandler is the main admin's review of guardian messages that the
// worker will not send on its own: the backlog that predates the worker, anything that
// sat too long, and anything that failed permanently. Admin only, because releasing
// messages to families in bulk is a decision for the person who runs the school.
//
// Nothing here ever deletes a row. Suppressing keeps the record, and who decided.
type NotificationOutboxHandler struct {
	DB *sql.DB
}

func NewNotificationOutboxHandler(db *sql.DB) *NotificationOutboxHandler {
	return &NotificationOutboxHandler{DB: db}
}

type outboxReviewItem struct {
	ID             int64     `json:"id"`
	EventType      string    `json:"event_type"`
	RecipientEmail string    `json:"recipient_email"`
	Subject        string    `json:"subject"`
	Status         string    `json:"status"`
	ReleaseState   string    `json:"release_state"`
	HoldReason     string    `json:"hold_reason"`
	Attempts       int       `json:"attempts"`
	LastError      string    `json:"last_error"`
	CreatedAt      time.Time `json:"created_at"`
}

func requireMainAdmin(w http.ResponseWriter, r *http.Request) (string, bool) {
	if role, _ := middleware.RoleFromContext(r); role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return "", false
	}
	userID, _ := middleware.UserIDFromContext(r)
	return userID, true
}

// ListForReview also shows retrying result deliveries as soon as the first
// provider failure is recorded, not only after retry exhaustion.
func (h *NotificationOutboxHandler) ListForReview(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireMainAdmin(w, r); !ok {
		return
	}
	rows, err := h.DB.QueryContext(r.Context(), `
		SELECT id, event_type, recipient_email, subject, status, release_state, hold_reason, attempts, last_error, created_at
		FROM parent_email_outbox
		WHERE (release_state = 'held' AND status = 'pending') OR (status = 'failed' AND release_state = 'released')
          OR (result_parent_id IS NOT NULL AND status='pending' AND release_state='released' AND attempts>0 AND last_error<>'')
		ORDER BY created_at ASC
		LIMIT 500
	`)
	if err != nil {
		log.Printf("notification queue: list failed: %v", err)
		writeJSONError(w, http.StatusServiceUnavailable, "Could not load the notification queue")
		return
	}
	defer rows.Close()
	items := make([]outboxReviewItem, 0)
	for rows.Next() {
		var i outboxReviewItem
		if err := rows.Scan(&i.ID, &i.EventType, &i.RecipientEmail, &i.Subject, &i.Status, &i.ReleaseState, &i.HoldReason, &i.Attempts, &i.LastError, &i.CreatedAt); err != nil {
			log.Printf("notification queue: scan failed: %v", err)
			writeJSONError(w, http.StatusServiceUnavailable, "Could not load the notification queue")
			return
		}
		items = append(items, i)
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusServiceUnavailable, "Could not load the notification queue")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

const (
	outboxReleaseSQL = `
		UPDATE parent_email_outbox
		SET release_state = 'released', status = 'pending', attempts = 0, next_attempt_at = NOW(),
		    reviewed_by = $1, reviewed_at = NOW()
		WHERE status <> 'sent' AND release_state <> 'suppressed'`
	outboxSuppressSQL = `
		UPDATE parent_email_outbox
		SET release_state = 'suppressed', reviewed_by = $1, reviewed_at = NOW()
		WHERE status <> 'sent' AND release_state <> 'suppressed'`
)

func outboxActionSQL(action string) (string, bool) {
	switch action {
	case "release":
		return outboxReleaseSQL, true
	case "suppress":
		return outboxSuppressSQL, true
	}
	return "", false
}

// Decide answers POST /admin/notification-queue/{id}/{action}.
func (h *NotificationOutboxHandler) Decide(w http.ResponseWriter, r *http.Request) {
	adminID, ok := requireMainAdmin(w, r)
	if !ok {
		return
	}
	query, ok := outboxActionSQL(mux.Vars(r)["action"])
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "Unknown action")
		return
	}
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid message")
		return
	}
	result, err := h.DB.ExecContext(r.Context(), query+` AND id = $2`, adminID, id)
	if err != nil {
		log.Printf("notification queue: decision on %d failed: %v", id, err)
		writeJSONError(w, http.StatusInternalServerError, "The decision could not be saved")
		return
	}
	affected, err := result.RowsAffected()
	if err != nil || affected == 0 {
		writeJSONError(w, http.StatusNotFound, "That message is not awaiting a decision")
		return
	}
	log.Printf("event=notification_reviewed admin=%q action=%s id=%d", adminID, mux.Vars(r)["action"], id)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Decision recorded."})
}

// DecideAllHeld answers POST /admin/notification-queue/all-held/{action}: one decision
// for everything currently held. Permanently failed messages are left for one-by-one
// review, since each failed for its own reason.
func (h *NotificationOutboxHandler) DecideAllHeld(w http.ResponseWriter, r *http.Request) {
	adminID, ok := requireMainAdmin(w, r)
	if !ok {
		return
	}
	query, ok := outboxActionSQL(mux.Vars(r)["action"])
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "Unknown action")
		return
	}
	result, err := h.DB.ExecContext(r.Context(), query+` AND release_state = 'held'`, adminID)
	if err != nil {
		log.Printf("notification queue: bulk decision failed: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "The decision could not be saved")
		return
	}
	affected, _ := result.RowsAffected()
	log.Printf("event=notification_reviewed admin=%q action=%s scope=all_held count=%d", adminID, mux.Vars(r)["action"], affected)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]int64{"count": affected})
}
