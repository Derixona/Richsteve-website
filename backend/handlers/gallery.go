package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/gorilla/mux"
)

const galleryUploadSubdir = "gallery"

var galleryStoredPhoto = regexp.MustCompile(`^/static/uploads/gallery/[A-Za-z0-9][A-Za-z0-9._-]*$`)

// DeveloperGalleryItem represents a photograph configured in code by the developer.
type DeveloperGalleryItem struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	Category     string `json:"category"`
	ImageSrc     string `json:"image_src"`
	PhotoURL     string `json:"photo_url"` // Alias for backward compatibility
	AltText      string `json:"alt_text"`
	DisplayOrder int    `json:"display_order"`
	Enabled      bool   `json:"enabled"`
	Featured     bool   `json:"featured"`
}

// GalleryHandler serves the developer-controlled gallery.
type GalleryHandler struct {
	DB *sql.DB
}

func NewGalleryHandler(db *sql.DB) *GalleryHandler {
	return &GalleryHandler{DB: db}
}

// defaultDeveloperGallery provides the authoritative fallback item when
// gallery.json is missing or unreadable. Per project owner directive,
// student photographs are NEVER restored through hardcoded default items; only
// the approved neutral official school crest is served as fallback content.
func defaultDeveloperGallery() []DeveloperGalleryItem {
	return []DeveloperGalleryItem{
		{
			ID:           "richsteve-academy-crest",
			Title:        "Richsteve Academy",
			Description:  "Fostering excellence, moral rectitude, and academic distinction in Utonkon, Benue State.",
			Category:     "Institutional Identity",
			ImageSrc:     "/static/assets/img/Rcculogo.png",
			PhotoURL:     "/static/assets/img/Rcculogo.png",
			AltText:      "Official Richsteve Academy School Crest",
			DisplayOrder: 1,
			Enabled:      true,
			Featured:     true,
		},
	}
}

// LoadDeveloperGallery reads and validates the developer-controlled gallery configuration.
// It filters for enabled photographs, sets default fallback values, and orders by display_order.
func LoadDeveloperGallery() ([]DeveloperGalleryItem, error) {
	candidatePaths := []string{
		"frontend/data/gallery.json",
		"../frontend/data/gallery.json",
		"../../frontend/data/gallery.json",
	}

	var data []byte
	var readErr error
	for _, p := range candidatePaths {
		if b, err := os.ReadFile(p); err == nil {
			data = b
			readErr = nil
			break
		} else {
			readErr = err
		}
	}

	if readErr != nil || len(data) == 0 {
		return defaultDeveloperGallery(), readErr
	}

	var rawItems []DeveloperGalleryItem
	if err := json.Unmarshal(data, &rawItems); err != nil {
		log.Printf("gallery: parse gallery.json failed: %v", err)
		return defaultDeveloperGallery(), err
	}

	items := make([]DeveloperGalleryItem, 0, len(rawItems))
	for _, item := range rawItems {
		if !item.Enabled {
			continue
		}
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Title) == "" {
			continue
		}
		if strings.TrimSpace(item.ImageSrc) == "" {
			continue
		}
		if item.PhotoURL == "" {
			item.PhotoURL = item.ImageSrc
		}
		if item.AltText == "" {
			item.AltText = item.Title
		}
		items = append(items, item)
	}

	sort.SliceStable(items, func(i, j int) bool {
		return items[i].DisplayOrder < items[j].DisplayOrder
	})

	return items, nil
}

// ListGallery serves the public list of developer-controlled gallery items.
func (h *GalleryHandler) ListGallery(w http.ResponseWriter, r *http.Request) {
	items, err := LoadDeveloperGallery()
	if err != nil {
		log.Printf("gallery: fallback to default items: %v", err)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

// CreateGalleryItem rejects administrator photograph uploads because public gallery
// content is strictly developer-controlled through the project codebase.
func (h *GalleryHandler) CreateGalleryItem(w http.ResponseWriter, r *http.Request) {
	writeJSONError(w, http.StatusForbidden, "Administrator gallery management is decommissioned. Public gallery content is developer-controlled via codebase configuration.")
}

// DeleteGalleryItem rejects administrator photograph deletions because public gallery
// content is strictly developer-controlled through the project codebase.
func (h *GalleryHandler) DeleteGalleryItem(w http.ResponseWriter, r *http.Request) {
	writeJSONError(w, http.StatusForbidden, "Administrator gallery management is decommissioned. Public gallery content is developer-controlled via codebase configuration.")
}

// ServeGalleryPhoto serves previously uploaded photographs if still referenced.
func (h *GalleryHandler) ServeGalleryPhoto(w http.ResponseWriter, r *http.Request) {
	stored := uploadsURLPath + galleryUploadSubdir + "/" + path.Base(mux.Vars(r)["file"])
	if !galleryStoredPhoto.MatchString(stored) {
		writeJSONError(w, http.StatusNotFound, "Photograph not found")
		return
	}
	if h.DB != nil {
		var exists bool
		err := h.DB.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM gallery_items WHERE photo_path = $1)`, stored).Scan(&exists)
		if err == nil && exists {
			(&AvatarHandler{}).serveAvatarFile(w, r, stored)
			return
		}
	}
	writeJSONError(w, http.StatusNotFound, "Photograph not found")
}
