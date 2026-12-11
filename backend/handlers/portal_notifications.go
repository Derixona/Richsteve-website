package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"
	"school-backend/middleware"
	"school-backend/services"
)

type PortalNotificationHandler struct{ DB *sql.DB }

// Keep diagnostics useful without recording SQL text, connection strings,
// recipient details or raw driver errors (which can contain private values).
func notificationFailure(w http.ResponseWriter, stage, message string, err error) {
	code := "unknown"
	var state interface{ SQLState() string }
	if errors.As(err, &state) {
		candidate := state.SQLState()
		valid := len(candidate) == 5
		for _, c := range candidate {
			if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z') {
				valid = false
			}
		}
		if valid {
			code = candidate
		}
	}
	kind := "database"
	if errors.Is(err, context.Canceled) {
		kind = "canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		kind = "timeout"
	}
	log.Printf("event=portal_notification_failure stage=%s kind=%s sqlstate=%s", stage, kind, code)
	writeJSONError(w, http.StatusServiceUnavailable, message)
}

// A browser can cancel polling during navigation. Do not turn a disconnected
// request into a fabricated 503. Active-request DB failures and real deadlines
// still use the sanitised diagnostic path above.
func notificationRequestFailure(w http.ResponseWriter, r *http.Request, stage, message string, err error) {
	if errors.Is(r.Context().Err(), context.Canceled) {
		return
	}
	notificationFailure(w, stage, message, err)
}

type portalNotificationItem struct {
	ID        int64     `json:"id"`
	Event     string    `json:"event"`
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
	Unread    bool      `json:"unread"`
	Href      string    `json:"href"`
}

func notificationIdentity(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	role, _ := middleware.RoleFromContext(r)
	id, _ := middleware.UserIDFromContext(r)
	if id == "" {
		writeJSONError(w, 401, "Sign in to view notifications")
		return "", "", false
	}
	switch role {
	case "admin", "staff", "teacher", "parent":
		return role, id, true
	}
	writeJSONError(w, 403, "This account has no active notification inbox")
	return "", "", false
}

func notificationHref(role string, classID, sessionID, termID int, student sql.NullInt64) string {
	if role == "parent" {
		return fmt.Sprintf("/parent/result?child_id=%d", student.Int64)
	}
	path := map[string]string{"admin": "/admin/results", "staff": "/admin-staff/result-entry", "teacher": "/teacher/score-entry"}[role]
	return fmt.Sprintf("%s?class_id=%d&session_id=%d&term_id=%d", path, classID, sessionID, termID)
}

// List returns the newest 30 visible events, but the count includes ALL visible
// unread events. One snapshot keeps count/list/cutoff consistent during new events.
func (h *PortalNotificationHandler) List(w http.ResponseWriter, r *http.Request) {
	role, user, ok := notificationIdentity(w, r)
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	tx, err := h.DB.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		notificationRequestFailure(w, r, "begin", "Notifications are temporarily unavailable", err)
		return
	}
	defer tx.Rollback()
	var unread int
	var latest int64
	err = tx.QueryRowContext(r.Context(), `SELECT COUNT(*) FILTER(WHERE NOT EXISTS(SELECT 1 FROM portal_notification_reads nr WHERE nr.notification_id=n.id AND nr.reader_role=$1 AND nr.reader_id=$2)),COALESCE(MAX(n.id),0)
 FROM portal_notifications n WHERE `+services.PortalNotificationVisibility, role, user).Scan(&unread, &latest)
	if err != nil {
		notificationRequestFailure(w, r, "count", "Notifications are temporarily unavailable", err)
		return
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT n.id,n.event_type,c.name,a.name,t.name,COALESCE(NULLIF(pupil.full_name,''),'Your child'),n.created_at,n.class_id,n.session_id,n.term_id,n.student_id,
 NOT EXISTS(SELECT 1 FROM portal_notification_reads nr WHERE nr.notification_id=n.id AND nr.reader_role=$1 AND nr.reader_id=$2)
 FROM portal_notifications n
 JOIN classes c ON c.id=n.class_id
 JOIN academic_sessions a ON a.id=n.session_id
 JOIN terms t ON t.id=n.term_id AND t.session_id=n.session_id
 LEFT JOIN result_workflow_pupils pupil ON pupil.class_id=n.class_id AND pupil.session_id=n.session_id AND pupil.term_id=n.term_id AND pupil.student_id=n.student_id
 WHERE `+services.PortalNotificationVisibility+` ORDER BY n.id DESC LIMIT 30`, role, user)
	if err != nil {
		notificationRequestFailure(w, r, "list", "Notifications are temporarily unavailable", err)
		return
	}
	items := []portalNotificationItem{}
	for rows.Next() {
		var item portalNotificationItem
		var classID, sessionID, termID int
		var student sql.NullInt64
		var className, sessionName, termName, pupilName string
		if err = rows.Scan(&item.ID, &item.Event, &className, &sessionName, &termName, &pupilName, &item.CreatedAt, &classID, &sessionID, &termID, &student, &item.Unread); err != nil {
			rows.Close()
			notificationRequestFailure(w, r, "scan", "Notifications could not be read", err)
			return
		}
		item.Title, item.Message = services.ResultNotificationCopy(role, item.Event, className, sessionName, termName, pupilName)
		item.Href = notificationHref(role, classID, sessionID, termID, student)
		items = append(items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		notificationRequestFailure(w, r, "rows", "Notifications could not be read", err)
		return
	}
	if err = tx.Commit(); err != nil {
		notificationRequestFailure(w, r, "commit", "Notifications could not be confirmed", err)
		return
	}
	workflowJSON(w, map[string]any{"items": items, "unread_count": unread, "latest_id": latest})
}

// Read ignores all browser-supplied roles/recipient IDs. Inaccessible IDs and
// nonexistent IDs get the same answer. Repeated reads are idempotent.
func (h *PortalNotificationHandler) Read(w http.ResponseWriter, r *http.Request) {
	role, user, ok := notificationIdentity(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil || id < 1 {
		writeJSONError(w, 400, "Invalid notification")
		return
	}
	var saved int64
	err = h.DB.QueryRowContext(r.Context(), `INSERT INTO portal_notification_reads(notification_id,reader_role,reader_id)
 SELECT n.id,$1::text,$2::text FROM portal_notifications n WHERE `+services.PortalNotificationVisibility+` AND n.id=$3
 ON CONFLICT(notification_id,reader_role,reader_id) DO UPDATE SET read_at=portal_notification_reads.read_at
 RETURNING notification_id`, role, user, id).Scan(&saved)
	if err == sql.ErrNoRows {
		writeJSONError(w, 404, "Notification unavailable")
		return
	}
	if err != nil {
		notificationRequestFailure(w, r, "read", "Read status was not confirmed. Please retry.", err)
		return
	}
	workflowJSON(w, map[string]any{"message": "Notification marked read", "id": saved})
}

// ReadAll only acknowledges events in the snapshot the browser last fetched.
// Concurrently arriving notifications above that cutoff stay unread.
func (h *PortalNotificationHandler) ReadAll(w http.ResponseWriter, r *http.Request) {
	role, user, ok := notificationIdentity(w, r)
	if !ok {
		return
	}
	var q struct {
		ThroughID int64 `json:"through_id"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&q) != nil || q.ThroughID < 1 {
		writeJSONError(w, 400, "Reload notifications before marking them read")
		return
	}
	result, err := h.DB.ExecContext(r.Context(), `INSERT INTO portal_notification_reads(notification_id,reader_role,reader_id)
 SELECT n.id,$1::text,$2::text FROM portal_notifications n WHERE `+services.PortalNotificationVisibility+` AND n.id<=$3
 ON CONFLICT(notification_id,reader_role,reader_id) DO NOTHING`, role, user, q.ThroughID)
	if err != nil {
		notificationRequestFailure(w, r, "read_all", "Read status was not confirmed. Please retry.", err)
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		notificationRequestFailure(w, r, "read_all_count", "Read status was not confirmed", err)
		return
	}
	workflowJSON(w, map[string]any{"message": "Notifications marked read", "marked_count": count})
}
