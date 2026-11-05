package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/gorilla/mux"

	"school-backend/middleware"
)

const galleryUploadSubdir = "gallery"

var galleryStoredPhoto = regexp.MustCompile(`^/static/uploads/gallery/[A-Za-z0-9][A-Za-z0-9._-]*$`)

// GalleryItem is one photograph in the public gallery.
type GalleryItem struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Category    string `json:"category"`
	Description string `json:"description"`
	PhotoURL    string `json:"photo_url"`
}

// GalleryHandler serves the admin-managed gallery (audit RSA-013).
type GalleryHandler struct {
	DB *sql.DB
}

func NewGalleryHandler(db *sql.DB) *GalleryHandler {
	return &GalleryHandler{DB: db}
}

func galleryPhotoURL(stored string) string {
	return "/api/gallery/photo/" + path.Base(stored)
}

// ListGallery is public. An empty list means the page keeps its bundled images,
// which is also the answer while migration 034 is not yet applied.
func (h *GalleryHandler) ListGallery(w http.ResponseWriter, r *http.Request) {
	items := make([]GalleryItem, 0)
	rows, err := h.DB.QueryContext(r.Context(), `SELECT id, title, category, description, photo_path FROM gallery_items ORDER BY id DESC`)
	if err != nil {
		if !isMissingSchema(err) {
			log.Printf("gallery: list failed: %v", err)
			writeJSONError(w, http.StatusServiceUnavailable, "The gallery is temporarily unavailable")
			return
		}
	} else {
		defer rows.Close()
		for rows.Next() {
			var item GalleryItem
			var stored string
			if err := rows.Scan(&item.ID, &item.Title, &item.Category, &item.Description, &stored); err != nil {
				log.Printf("gallery: scan failed: %v", err)
				writeJSONError(w, http.StatusServiceUnavailable, "The gallery is temporarily unavailable")
				return
			}
			item.PhotoURL = galleryPhotoURL(stored)
			items = append(items, item)
		}
		if err := rows.Err(); err != nil {
			log.Printf("gallery: read failed: %v", err)
			writeJSONError(w, http.StatusServiceUnavailable, "The gallery is temporarily unavailable")
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

// CreateGalleryItem stores the photograph first and removes it again if the row
// cannot be written, so a failure leaves neither a broken row nor a stray file.
func (h *GalleryHandler) CreateGalleryItem(w http.ResponseWriter, r *http.Request) {
	if role, _ := middleware.RoleFromContext(r); role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}
	userID, _ := middleware.UserIDFromContext(r)

	stored, ok := storePublicImage(w, r, galleryUploadSubdir, "gallery")
	if !ok {
		return
	}
	// A gallery photograph is public the moment it is saved, and may show children.
	if !parseSMSConsent(r.FormValue("consent_confirmed")) {
		deleteUploadQuietly(r.Context(), stored)
		writeJSONError(w, http.StatusBadRequest, "Confirm that consent is in place for anyone identifiable in this photograph before adding it")
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	category := strings.TrimSpace(r.FormValue("category"))
	description := strings.TrimSpace(r.FormValue("description"))
	if title == "" || len(title) > 150 || len(category) > 80 || len(description) > 2000 {
		deleteUploadQuietly(r.Context(), stored)
		writeJSONError(w, http.StatusBadRequest, "A title is required (150 characters at most); category 80, description 2000")
		return
	}

	item := GalleryItem{Title: title, Category: category, Description: description, PhotoURL: galleryPhotoURL(stored)}
	err := h.DB.QueryRowContext(r.Context(), `
		INSERT INTO gallery_items (title, category, description, photo_path, created_by, consent_confirmed_by, consent_confirmed_at)
		VALUES ($1, $2, $3, $4, $5, $5, NOW()) RETURNING id
	`, title, category, description, stored, userID).Scan(&item.ID)
	if err != nil {
		deleteUploadQuietly(r.Context(), stored)
		log.Printf("gallery: insert failed: %v", err)
		if isMissingSchema(err) {
			writeJSONError(w, http.StatusServiceUnavailable, "The gallery has not been set up on this server yet, so nothing was saved. A database migration is required.")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "The photograph could not be saved. Nothing was changed.")
		return
	}
	log.Printf("gallery: admin %q added item %d", userID, item.ID)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(item)
}

// DeleteGalleryItem removes the row first: once it is gone the photograph is no
// longer served, whatever happens to the cleanup of the file behind it.
func (h *GalleryHandler) DeleteGalleryItem(w http.ResponseWriter, r *http.Request) {
	if role, _ := middleware.RoleFromContext(r); role != "admin" {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Invalid gallery item")
		return
	}
	var stored string
	err = h.DB.QueryRowContext(r.Context(), `DELETE FROM gallery_items WHERE id = $1 RETURNING photo_path`, id).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSONError(w, http.StatusNotFound, "Gallery item not found")
		return
	}
	if err != nil {
		log.Printf("gallery: delete failed: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "The photograph could not be removed")
		return
	}
	deleteUploadQuietly(r.Context(), stored)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "Photograph removed"})
}

// ServeGalleryPhoto is public, and serves only a file a gallery row names.
func (h *GalleryHandler) ServeGalleryPhoto(w http.ResponseWriter, r *http.Request) {
	stored := uploadsURLPath + galleryUploadSubdir + "/" + path.Base(mux.Vars(r)["file"])
	if !galleryStoredPhoto.MatchString(stored) {
		writeJSONError(w, http.StatusNotFound, "Photograph not found")
		return
	}
	var exists bool
	err := h.DB.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM gallery_items WHERE photo_path = $1)`, stored).Scan(&exists)
	if err != nil {
		log.Printf("gallery: photograph lookup failed: %v", err)
		writeJSONError(w, http.StatusNotFound, "Photograph not found")
		return
	}
	if !exists {
		writeJSONError(w, http.StatusNotFound, "Photograph not found")
		return
	}
	(&AvatarHandler{}).serveAvatarFile(w, r, stored)
}
