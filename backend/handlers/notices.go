package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"school-backend/middleware"

	"github.com/gorilla/mux"
)

type NoticeHandler struct {
	DB  *sql.DB
	Now func() time.Time
}

func NewNoticeHandler(db *sql.DB) *NoticeHandler {
	return &NoticeHandler{DB: db, Now: time.Now}
}

func (h *NoticeHandler) currentTime() time.Time {
	if h != nil && h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

func lagosLocation() *time.Location {
	loc, err := time.LoadLocation("Africa/Lagos")
	if err != nil {
		return time.FixedZone("WAT", 3600)
	}
	return loc
}

// resolveNoticeExpiration computes the exact UTC instant when a notice expires.
// An event_date (YYYY-MM-DD) remains visible through event_date and event_date+1,
// expiring at 00:00:00 WAT on event_date+2. If event_date is omitted and expires_at
// is provided (YYYY-MM-DD or RFC3339), that date is respected (end of day WAT for
// YYYY-MM-DD). Otherwise a 7-day rolling expiry from now is used.
func resolveNoticeExpiration(eventDateRaw, expiresAtRaw string, now time.Time) (time.Time, error) {
	loc := lagosLocation()
	eventDateRaw = strings.TrimSpace(eventDateRaw)
	if eventDateRaw != "" {
		d, err := time.ParseInLocation("2006-01-02", eventDateRaw, loc)
		if err != nil {
			return time.Time{}, fmt.Errorf("event_date must be YYYY-MM-DD")
		}
		return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 2).UTC(), nil
	}

	expiresAtRaw = strings.TrimSpace(expiresAtRaw)
	if expiresAtRaw != "" {
		if d, err := time.ParseInLocation("2006-01-02", expiresAtRaw, loc); err == nil {
			return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1).UTC(), nil
		}
		if ts, err := time.Parse(time.RFC3339, expiresAtRaw); err == nil {
			return ts.UTC(), nil
		}
		return time.Time{}, fmt.Errorf("expires_at must be YYYY-MM-DD or RFC3339")
	}

	return now.UTC().Add(7 * 24 * time.Hour), nil
}

type NoticeItem struct {
	ID         int       `json:"id"`
	Subject    string    `json:"subject"`
	Content    string    `json:"content"`
	Category   string    `json:"category"`
	Audience   string    `json:"audience"`
	Status     string    `json:"status"`
	AuthorID   *int      `json:"author_id"`
	AuthorName string    `json:"author_name"`
	AuthorRole string    `json:"author_role"`
	Pinned     bool      `json:"pinned"`
	ExpiresAt  time.Time `json:"expires_at"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func buildNoticeWhere(role string, r *http.Request, now time.Time) (string, []interface{}) {
	var clauses []string
	var args []interface{}

	if role == "admin" || role == "staff" {
		statusParam := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
		includeArchived := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("include_archived")), "true") ||
			strings.TrimSpace(r.URL.Query().Get("archived")) == "1"
		includeExpired := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("include_expired")), "true")

		switch {
		case statusParam == "archived":
			clauses = append(clauses, "status = 'archived'")
		case statusParam == "draft":
			clauses = append(clauses, "status = 'draft'")
		case includeArchived:
			clauses = append(clauses, "status IN ('published', 'archived')")
		default:
			clauses = append(clauses, "status = 'published'")
		}

		if !includeExpired && statusParam != "archived" && statusParam != "draft" && !includeArchived {
			args = append(args, now.UTC())
			clauses = append(clauses, fmt.Sprintf("expires_at > $%d", len(args)))
		}
	} else {
		var targetAudience string
		switch role {
		case "student":
			targetAudience = "students"
		case "parent":
			targetAudience = "parents"
		case "teacher":
			targetAudience = "teachers"
		default:
			targetAudience = "all"
		}
		args = append(args, targetAudience, now.UTC())
		clauses = append(clauses, "status = 'published'", "expires_at > $2", "(audience = 'all' OR audience = $1)")
	}

	return strings.Join(clauses, " AND "), args
}

// GetNotices returns active announcements that have NOT expired (expires_at > NOW()).
// Automatically filters according to the caller's role/audience, and exposes archived
// or expired announcements to authorized admin/staff callers on request.
func (h *NoticeHandler) GetNotices(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role == "" {
		role = "all"
	}

	pageParam := r.URL.Query().Get("page")
	page, _ := strconv.Atoi(pageParam)
	if page < 1 {
		page = 1
	}
	limitParam := r.URL.Query().Get("limit")
	limit, _ := strconv.Atoi(limitParam)
	if limit < 1 || limit > 50 {
		limit = 10
	}
	offset := (page - 1) * limit

	now := h.currentTime()
	whereSQL, baseArgs := buildNoticeWhere(role, r, now)

	// Count total matching notices using the exact same role/audience/archive filter.
	var total int
	_ = h.DB.QueryRow("SELECT COUNT(*) FROM notices WHERE "+whereSQL, baseArgs...).Scan(&total)

	listArgs := append(append([]interface{}{}, baseArgs...), limit, offset)
	limitIdx := len(baseArgs) + 1
	offsetIdx := len(baseArgs) + 2

	rows, err := h.DB.Query(fmt.Sprintf(`
		SELECT id, subject, content, category, audience, status,
		       author_id, author_name, author_role, pinned, expires_at, created_at, updated_at
		FROM notices
		WHERE %s
		ORDER BY pinned DESC, created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, limitIdx, offsetIdx), listArgs...)
	if err != nil {
		log.Printf("failed to query notices: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to load notices")
		return
	}
	defer rows.Close()

	notices := make([]NoticeItem, 0)
	for rows.Next() {
		var n NoticeItem
		if err := rows.Scan(
			&n.ID, &n.Subject, &n.Content, &n.Category, &n.Audience, &n.Status,
			&n.AuthorID, &n.AuthorName, &n.AuthorRole, &n.Pinned, &n.ExpiresAt, &n.CreatedAt, &n.UpdatedAt,
		); err != nil {
			log.Printf("failed to scan notice item: %v", err)
			continue
		}
		notices = append(notices, n)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"notices": notices,
		"page":    page,
		"limit":   limit,
		"total":   total,
	})
}

// CreateNotice creates a new notice.
// Authorized roles: admin, staff, teacher (both Class and Subject teachers).
// Supports event_date (expires at 00:00 WAT on event_date+2), optional expires_at,
// or defaults to 7 days from creation.
func (h *NoticeHandler) CreateNotice(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" && role != "staff" && role != "teacher" {
		writeJSONError(w, http.StatusForbidden, "Only administrators, staff, and teachers may create notices")
		return
	}

	userIDStr, _ := middleware.UserIDFromContext(r)
	authorID, _ := strconv.Atoi(userIDStr)

	var req struct {
		Subject   string `json:"subject"`
		Content   string `json:"content"`
		Category  string `json:"category"`
		Audience  string `json:"audience"`
		Pinned    bool   `json:"pinned"`
		EventDate string `json:"event_date"`
		ExpiresAt string `json:"expires_at"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	req.Subject = strings.TrimSpace(req.Subject)
	req.Content = strings.TrimSpace(req.Content)
	if req.Subject == "" || req.Content == "" {
		writeJSONError(w, http.StatusBadRequest, "Title and content are required")
		return
	}

	now := h.currentTime()
	expiresAt, expErr := resolveNoticeExpiration(req.EventDate, req.ExpiresAt, now)
	if expErr != nil {
		writeJSONError(w, http.StatusBadRequest, expErr.Error())
		return
	}

	if req.Category == "" {
		req.Category = "General"
	}
	req.Audience = strings.ToLower(strings.TrimSpace(req.Audience))
	if req.Audience == "" {
		req.Audience = "all"
	}

	// Resolve author name & role label
	authorName := "Faculty Member"
	authorRoleLabel := "Teacher"
	switch role {
	case "admin":
		authorName = "Administrator"
		authorRoleLabel = "Administration"
	case "staff":
		authorName = "Admin Staff"
		authorRoleLabel = "Staff"
	case "teacher":
		var tName, eRole string
		if err := h.DB.QueryRow("SELECT full_name, employee_role FROM teachers WHERE id = $1", authorID).Scan(&tName, &eRole); err == nil {
			authorName = tName
			authorRoleLabel = eRole
		}
	}

	var noticeID int
	err := h.DB.QueryRow(`
		INSERT INTO notices (
			subject, content, category, audience, status,
			author_id, author_name, author_role, pinned,
			expires_at, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, 'published',
			$5, $6, $7, $8,
			$9, NOW(), NOW()
		) RETURNING id
	`, req.Subject, req.Content, req.Category, req.Audience,
		authorID, authorName, authorRoleLabel, req.Pinned, expiresAt).Scan(&noticeID)

	if err != nil {
		log.Printf("failed to insert notice: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to create announcement")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":    "Notice created successfully",
		"id":         noticeID,
		"expires_at": expiresAt.In(lagosLocation()).Format(time.RFC3339),
		"author":     authorName,
	})
}

// DeleteNotice archives a notice (soft delete: status = 'archived') so authorized
// administrators retain historical notice records.
func (h *NoticeHandler) DeleteNotice(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	userIDStr, _ := middleware.UserIDFromContext(r)
	callerID, _ := strconv.Atoi(userIDStr)

	noticeIDStr := mux.Vars(r)["id"]
	noticeID, err := strconv.Atoi(noticeIDStr)
	if err != nil || noticeID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid notice ID")
		return
	}

	var authorID *int
	err = h.DB.QueryRow("SELECT author_id FROM notices WHERE id = $1", noticeID).Scan(&authorID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Notice not found")
		return
	}

	if role != "admin" {
		if authorID == nil || *authorID != callerID {
			writeJSONError(w, http.StatusForbidden, "You can only delete notices that you created")
			return
		}
	}

	_, err = h.DB.Exec("UPDATE notices SET status = 'archived', updated_at = NOW() WHERE id = $1", noticeID)
	if err != nil {
		log.Printf("failed to archive notice %d: %v", noticeID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to archive notice")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Notice archived successfully",
		"id":      noticeID,
	})
}

