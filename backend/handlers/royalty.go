package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"

	"school-backend/middleware"
)

// RoyaltyData is one year's Mr. and Miss Richsteve record.
type RoyaltyData struct {
	AcademicSession string `json:"academic_session"`
	MrName          string `json:"mr_name"`
	MrPhoto         string `json:"mr_photo"`
	MissName        string `json:"miss_name"`
	MissPhoto       string `json:"miss_photo"`
	JointPhoto      string `json:"joint_photo"`
	IsPublished     bool   `json:"is_published"`
	CoronationDate  string `json:"coronation_date,omitempty"`
	Description     string `json:"description,omitempty"`
	// ConsentConfirmed is the admin's statement, made when publishing, that consent
	// exists for these names and photographs. It is recorded, not assumed.
	ConsentConfirmed bool `json:"consent_confirmed,omitempty"`
}

// Column limits from migration 028, enforced here so that long input is a 400
// with a reason rather than a database error.
const (
	royaltySessionMax     = 50
	royaltyNameMax        = 150
	royaltyPhotoMax       = 255
	royaltyDescriptionMax = 2000
	royaltyBodyLimit      = 64 << 10
	royaltyUploadSubdir   = "royalty"
)

var (
	royaltySessionPattern = regexp.MustCompile(`^(\d{4})/(\d{4})$`)
	// A photograph is either a bundled asset's bare file name or the stored path
	// of a photograph uploaded through UploadRoyaltyPhoto. No other shape is
	// accepted, so this field cannot carry a URL or a path traversal.
	royaltyBundledPhoto  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.(?i:jpe?g|png|gif|webp)$`)
	royaltyUploadedPhoto = regexp.MustCompile(`^/static/uploads/royalty/[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// RoyaltyHandler serves the royalty showcase. It holds no state of its own: the
// database is the only place a winner is ever recorded (audit RSA-002, where an
// in-memory copy told an administrator the winners were published and then lost
// them at the next restart).
type RoyaltyHandler struct {
	DB *sql.DB
}

func NewRoyaltyHandler(db *sql.DB) *RoyaltyHandler {
	return &RoyaltyHandler{DB: db}
}

// royaltyPlaceholder is what the public page gets while nothing is published. It
// names nobody and carries no photograph: the frontend shows neutral artwork, so
// no real student is labelled as a winner (audit RSA-014).
func royaltyPlaceholder() RoyaltyData {
	return RoyaltyData{
		IsPublished: false,
		Description: "Annual Mr. & Miss Richsteve Academy Leadership and Ambassadorship Pageant.",
	}
}

// GetCurrentRoyalty returns the newest published record, or the placeholder.
//
// "Nothing published yet" and "migration not applied yet" are both legitimate
// states for a public page and answer with the placeholder. Any other database
// failure is a 503: that is an outage, and the caller is told so rather than
// being told, wrongly, that no winners exist.
func (h *RoyaltyHandler) GetCurrentRoyalty(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var rd RoyaltyData
	var coronation, desc sql.NullString
	err := h.DB.QueryRowContext(r.Context(), `
		SELECT academic_session, mr_name, mr_photo, miss_name, miss_photo, joint_photo, is_published,
		       to_char(coronation_date, 'YYYY-MM-DD'), description
		FROM school_royalty
		WHERE is_published = TRUE
		ORDER BY id DESC
		LIMIT 1
	`).Scan(&rd.AcademicSession, &rd.MrName, &rd.MrPhoto, &rd.MissName, &rd.MissPhoto, &rd.JointPhoto, &rd.IsPublished, &coronation, &desc)
	switch {
	case err == nil:
		rd.CoronationDate = coronation.String
		rd.Description = desc.String
		_ = json.NewEncoder(w).Encode(rd)
	case errors.Is(err, sql.ErrNoRows):
		_ = json.NewEncoder(w).Encode(royaltyPlaceholder())
	case isMissingSchema(err):
		log.Printf("royalty: school_royalty is not available (migration 028 not applied?): %v", err)
		_ = json.NewEncoder(w).Encode(royaltyPlaceholder())
	default:
		log.Printf("royalty: could not read the published record: %v", err)
		writeJSONError(w, http.StatusServiceUnavailable, "The royalty showcase is temporarily unavailable")
	}
}

// validate normalises req in place and returns the first problem as a sentence
// the administrator can act on.
func (req *RoyaltyData) validate() string {
	req.AcademicSession = strings.TrimSpace(req.AcademicSession)
	req.MrName = strings.TrimSpace(req.MrName)
	req.MissName = strings.TrimSpace(req.MissName)
	req.MrPhoto = strings.TrimSpace(req.MrPhoto)
	req.MissPhoto = strings.TrimSpace(req.MissPhoto)
	req.JointPhoto = strings.TrimSpace(req.JointPhoto)
	req.CoronationDate = strings.TrimSpace(req.CoronationDate)
	req.Description = strings.TrimSpace(req.Description)

	if len(req.AcademicSession) > royaltySessionMax {
		return "The academic session must look like 2026/2027"
	}
	match := royaltySessionPattern.FindStringSubmatch(req.AcademicSession)
	if match == nil {
		return "The academic session must look like 2026/2027"
	}
	start, _ := strconv.Atoi(match[1])
	end, _ := strconv.Atoi(match[2])
	if end != start+1 || start < 2000 || start > 2100 {
		return "The academic session must be two consecutive years, like 2026/2027"
	}
	if len(req.MrName) > royaltyNameMax || len(req.MissName) > royaltyNameMax {
		return fmt.Sprintf("Winner names must be %d characters or fewer", royaltyNameMax)
	}
	if len(req.Description) > royaltyDescriptionMax {
		return fmt.Sprintf("The description must be %d characters or fewer", royaltyDescriptionMax)
	}
	for _, photo := range []string{req.MrPhoto, req.MissPhoto, req.JointPhoto} {
		if photo == "" {
			continue
		}
		if len(photo) > royaltyPhotoMax || (!royaltyBundledPhoto.MatchString(photo) && !royaltyUploadedPhoto.MatchString(photo)) {
			return "Each photograph must be uploaded here, or be the file name of an image already on the site"
		}
	}
	if req.CoronationDate != "" {
		if _, err := time.Parse("2006-01-02", req.CoronationDate); err != nil {
			return "The coronation date must be a valid date (YYYY-MM-DD)"
		}
	}
	// A draft may be incomplete. What goes on the homepage may not.
	if req.IsPublished {
		if req.MrName == "" || req.MissName == "" {
			return "Enter both winners' names before publishing"
		}
		if req.MrPhoto == "" || req.MissPhoto == "" || req.JointPhoto == "" {
			return "Add all three photographs before publishing"
		}
		if !req.ConsentConfirmed {
			return "Confirm that consent is in place for these names and photographs before publishing"
		}
	}
	return ""
}

// PublishRoyalty records a winner set. Every save is a new row, so the record for
// an earlier year (or an earlier correction) is never overwritten.
//
// Success is reported only after the INSERT has returned its row. There is no
// fallback: if the row was not written, the administrator is told it was not.
func (h *RoyaltyHandler) PublishRoyalty(w http.ResponseWriter, r *http.Request) {
	// Re-checked here as well as at the router, so this cannot be opened up by a
	// wiring mistake.
	if !middleware.IsAdminOrAdminStaff(r) {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}
	userID, _ := middleware.UserIDFromContext(r)

	r.Body = http.MaxBytesReader(w, r.Body, royaltyBodyLimit)
	var req RoyaltyData
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid request payload")
		return
	}
	if problem := req.validate(); problem != "" {
		writeJSONError(w, http.StatusBadRequest, problem)
		return
	}

	var id int
	const insertSQL = `
		INSERT INTO school_royalty
		  (academic_session, mr_name, mr_photo, miss_name, miss_photo, joint_photo, is_published,
		   coronation_date, description, updated_by, updated_at,
		   consent_confirmed_by, consent_confirmed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7::boolean, NULLIF($8, '')::date, $9, $10::varchar, NOW(),
		        CASE WHEN $7::boolean THEN $10::varchar ELSE '' END, CASE WHEN $7::boolean THEN NOW() END)
		RETURNING id`
	args := []interface{}{req.AcademicSession, req.MrName, req.MrPhoto, req.MissName, req.MissPhoto, req.JointPhoto,
		req.IsPublished, req.CoronationDate, req.Description, userID}
	save := func(q interface {
		QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
	}) error {
		return q.QueryRowContext(r.Context(), insertSQL, args...).Scan(&id)
	}
	fail := func(err error) {
		log.Printf("royalty: insert failed: %v", err)
		if isMissingSchema(err) {
			writeJSONError(w, http.StatusServiceUnavailable,
				"The royalty showcase has not been set up on this server yet, so nothing was saved. A database migration is required.")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "The showcase could not be saved. Nothing was changed; please try again.")
	}

	if !req.IsPublished {
		if err := save(h.DB); err != nil {
			fail(err)
			return
		}
	} else {
		// Publishing withdraws every previously published record in the same
		// transaction, so only the newest showcase stays published (and its
		// photographs servable). Superseded rows and files are kept as private
		// history; nothing is deleted.
		tx, err := h.DB.BeginTx(r.Context(), nil)
		if err != nil {
			fail(err)
			return
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(r.Context(), `
			UPDATE school_royalty SET is_published = FALSE, updated_by = $1, updated_at = NOW()
			WHERE is_published = TRUE`, userID); err != nil {
			fail(err)
			return
		}
		if err := save(tx); err != nil {
			fail(err)
			return
		}
		if err := tx.Commit(); err != nil {
			fail(err)
			return
		}
	}
	log.Printf("royalty: %q saved record %d for %s (published=%v)", userID, id, req.AcademicSession, req.IsPublished)

	message := "Saved as a draft. The homepage has not changed."
	if req.IsPublished {
		message = "Published. The winners are now on the homepage."
	}
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":  "success",
		"message": message,
		"id":      id,
		"data":    req,
	})
}

// royaltyRecord is one saved record, as the admin's history shows it.
type royaltyRecord struct {
	ID int `json:"id"`
	RoyaltyData
	UpdatedAt time.Time `json:"updated_at"`
}

// ListRoyaltyRecords shows the admin every saved record: drafts, published and withdrawn.
func (h *RoyaltyHandler) ListRoyaltyRecords(w http.ResponseWriter, r *http.Request) {
	if !middleware.IsAdminOrAdminStaff(r) {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}
	rows, err := h.DB.QueryContext(r.Context(), `
		SELECT id, academic_session, mr_name, mr_photo, miss_name, miss_photo, joint_photo, is_published, updated_at
		FROM school_royalty ORDER BY id DESC LIMIT 200`)
	if err != nil {
		log.Printf("royalty: listing records failed: %v", err)
		writeJSONError(w, http.StatusServiceUnavailable, "Could not load the saved records")
		return
	}
	defer rows.Close()
	records := make([]royaltyRecord, 0)
	for rows.Next() {
		var rec royaltyRecord
		if err := rows.Scan(&rec.ID, &rec.AcademicSession, &rec.MrName, &rec.MrPhoto, &rec.MissName, &rec.MissPhoto, &rec.JointPhoto, &rec.IsPublished, &rec.UpdatedAt); err != nil {
			log.Printf("royalty: scanning a record failed: %v", err)
			writeJSONError(w, http.StatusServiceUnavailable, "Could not load the saved records")
			return
		}
		records = append(records, rec)
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusServiceUnavailable, "Could not load the saved records")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(records)
}

// UnpublishRoyalty takes a record off the public site at once, for instance when consent
// is withdrawn. Its photographs stop being served too, unless another published record
// names them. The record itself stays, as history.
func (h *RoyaltyHandler) UnpublishRoyalty(w http.ResponseWriter, r *http.Request) {
	if !middleware.IsAdminOrAdminStaff(r) {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}
	userID, _ := middleware.UserIDFromContext(r)
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid record")
		return
	}
	result, err := h.DB.ExecContext(r.Context(), `UPDATE school_royalty SET is_published = FALSE, updated_by = $1, updated_at = NOW() WHERE id = $2 AND is_published = TRUE`, userID, id)
	if err != nil {
		log.Printf("royalty: unpublishing %d failed: %v", id, err)
		writeJSONError(w, http.StatusInternalServerError, "The record could not be withdrawn. It is still published.")
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected == 0 {
		writeJSONError(w, http.StatusNotFound, "That record is not published")
		return
	}
	log.Printf("event=royalty_unpublished user=%q id=%d", userID, id)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Withdrawn. It no longer appears on the public site."})
}

// UploadRoyaltyPhoto stores one winner photograph and returns the value to put in
// the record. It is stored like every other upload (authenticated in Cloudinary).
func (h *RoyaltyHandler) UploadRoyaltyPhoto(w http.ResponseWriter, r *http.Request) {
	if !middleware.IsAdminOrAdminStaff(r) {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}
	path, ok := storePublicImage(w, r, royaltyUploadSubdir, "royalty")
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{"path": path})
}

// ServeRoyaltyPhoto is the public route for uploaded winner photographs. A file
// is served only while a PUBLISHED record names it, so a draft's photograph, or a
// photograph that was never published, stays private however its name is guessed.
func (h *RoyaltyHandler) ServeRoyaltyPhoto(w http.ResponseWriter, r *http.Request) {
	stored := uploadsURLPath + royaltyUploadSubdir + "/" + path.Base(mux.Vars(r)["file"])
	if !royaltyUploadedPhoto.MatchString(stored) {
		writeJSONError(w, http.StatusNotFound, "Photograph not found")
		return
	}
	var published bool
	err := h.DB.QueryRowContext(r.Context(), `
		SELECT EXISTS (
			SELECT 1 FROM school_royalty
			WHERE is_published = TRUE AND (mr_photo = $1 OR miss_photo = $1 OR joint_photo = $1)
		)`, stored).Scan(&published)
	if err != nil {
		log.Printf("royalty: photograph lookup failed: %v", err)
		writeJSONError(w, http.StatusNotFound, "Photograph not found")
		return
	}
	if !published {
		writeJSONError(w, http.StatusNotFound, "Photograph not found")
		return
	}
	(&AvatarHandler{}).serveAvatarFile(w, r, stored)
}
