package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"school-backend/middleware"

	"github.com/gorilla/mux"
)

type NoticeHandler struct {
	DB *sql.DB
}

func NewNoticeHandler(db *sql.DB) *NoticeHandler {
	return &NoticeHandler{DB: db}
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

// GetNotices returns active announcements that have NOT expired (expires_at > NOW()).
// Automatically filters according to the caller's role/audience.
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

	// Query active notices where expires_at > NOW()
	// Admin and staff see all active notices; others see notices targeted to 'all' or their own role
	var rows *sql.Rows
	var err error

	if role == "admin" || role == "staff" {
		rows, err = h.DB.Query(`
			SELECT id, subject, content, category, audience, status,
			       author_id, author_name, author_role, pinned, expires_at, created_at, updated_at
			FROM notices
			WHERE status = 'published' AND expires_at > NOW()
			ORDER BY pinned DESC, created_at DESC
			LIMIT $1 OFFSET $2
		`, limit, offset)
	} else {
		// Specific audience or 'all'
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

		rows, err = h.DB.Query(`
			SELECT id, subject, content, category, audience, status,
			       author_id, author_name, author_role, pinned, expires_at, created_at, updated_at
			FROM notices
			WHERE status = 'published' AND expires_at > NOW()
			  AND (audience = 'all' OR audience = $1)
			ORDER BY pinned DESC, created_at DESC
			LIMIT $2 OFFSET $3
		`, targetAudience, limit, offset)
	}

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

	// Count total active unexpired notices
	var total int
	_ = h.DB.QueryRow("SELECT COUNT(*) FROM notices WHERE status = 'published' AND expires_at > NOW()").Scan(&total)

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
// Enforces automatic 7-day expiration: expires_at = NOW() + INTERVAL '7 days'.
func (h *NoticeHandler) CreateNotice(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" && role != "staff" && role != "teacher" {
		writeJSONError(w, http.StatusForbidden, "Only administrators, staff, and teachers may create notices")
		return
	}

	userIDStr, _ := middleware.UserIDFromContext(r)
	authorID, _ := strconv.Atoi(userIDStr)

	var req struct {
		Subject  string `json:"subject"`
		Content  string `json:"content"`
		Category string `json:"category"`
		Audience string `json:"audience"`
		Status   string `json:"status"`
		Pinned   bool   `json:"pinned"`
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

	if req.Category == "" {
		req.Category = "General"
	}
	req.Audience = strings.ToLower(strings.TrimSpace(req.Audience))
	if req.Audience == "" {
		req.Audience = "all"
	}

	switch req.Audience {
	case "all", "students", "parents", "teachers", "staff":
	default:
		writeJSONError(w, 400, "Select an authorised notice audience")
		return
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
		// An Admin Staff employee stored in the teachers table posts under
		// their own name (the env office account has no row and stays generic).
		if authorID > 0 {
			var tName string
			if err := h.DB.QueryRow("SELECT full_name FROM teachers WHERE id = $1", authorID).Scan(&tName); err == nil && tName != "" {
				authorName = tName
			}
		}
	case "teacher":
		var tName, eRole string
		if err := h.DB.QueryRow("SELECT full_name, employee_role FROM teachers WHERE id = $1", authorID).Scan(&tName, &eRole); err == nil {
			authorName = tName
			authorRoleLabel = eRole
		}
	}

	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status != "draft" {
		status = "published"
	}
	// Expiration: published notices archive after 7 days; drafts get 30 days
	// so unfinished announcements are not silently dropped within the week.
	// Computed in Go and passed as a parameter: writing the CASE in SQL made
	// PostgreSQL reject $5's type outright (42P08 inconsistent types deduced).
	expiryDays := 7
	if status == "draft" {
		expiryDays = 30
	}
	expiresAt := time.Now().Add(time.Duration(expiryDays) * 24 * time.Hour)
	var noticeID int
	err := h.DB.QueryRow(`
		INSERT INTO notices (
			subject, content, category, audience, status,
			author_id, author_name, author_role, pinned,
			expires_at, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9,
			$10, NOW(), NOW()
		) RETURNING id
	`, req.Subject, req.Content, req.Category, req.Audience, status,
		authorID, authorName, authorRoleLabel, req.Pinned, expiresAt).Scan(&noticeID)

	if err != nil {
		log.Printf("failed to insert notice: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to create announcement")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Notice created successfully",
		"id":      noticeID,
		"expires": "7 days",
		"author":  authorName,
	})
}

// UpdateNotice edits a notice. Authorized for the main admin (any notice) or
// the notice's own author (teacher / admin-staff). The frontend edit flow has
// always called this endpoint; it simply was not routed.
func (h *NoticeHandler) UpdateNotice(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	userIDStr, _ := middleware.UserIDFromContext(r)
	callerID, _ := strconv.Atoi(userIDStr)

	noticeID, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil || noticeID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid notice ID")
		return
	}
	var authorID *int
	if err := h.DB.QueryRow("SELECT author_id FROM notices WHERE id = $1", noticeID).Scan(&authorID); err != nil {
		writeJSONError(w, http.StatusNotFound, "Notice not found")
		return
	}
	if role != "admin" && (authorID == nil || *authorID != callerID) {
		writeJSONError(w, http.StatusForbidden, "You can only edit notices that you created")
		return
	}

	var req struct {
		Subject   string `json:"subject"`
		Content   string `json:"content"`
		Category  string `json:"category"`
		Audience  string `json:"audience"`
		Status    string `json:"status"`
		Pinned    bool   `json:"pinned"`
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
	if req.Category == "" {
		req.Category = "General"
	}
	req.Audience = strings.ToLower(strings.TrimSpace(req.Audience))
	switch req.Audience {
	case "all", "students", "parents", "teachers", "staff":
	default:
		req.Audience = "all"
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status != "draft" {
		status = "published"
	}
	if _, err := h.DB.Exec(`
		UPDATE notices
		SET subject = $1, content = $2, category = $3, audience = $4, status = $5, pinned = $6,
		    expires_at = COALESCE(NULLIF($7, '')::timestamptz, expires_at),
		    updated_at = NOW()
		WHERE id = $8`,
		req.Subject, req.Content, req.Category, req.Audience, status, req.Pinned,
		strings.TrimSpace(req.ExpiresAt), noticeID); err != nil {
		log.Printf("failed to update notice %d: %v", noticeID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to update announcement")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{"message": "Notice updated successfully", "id": noticeID})
}

// DeleteNotice removes a notice. Authorized for author or admin.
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

	_, err = h.DB.Exec("DELETE FROM notices WHERE id = $1", noticeID)
	if err != nil {
		log.Printf("failed to delete notice %d: %v", noticeID, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to delete notice")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Notice deleted successfully",
		"id":      noticeID,
	})
}
