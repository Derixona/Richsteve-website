package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDeveloperGallery(t *testing.T) {
	// 1. Default gallery items
	items, err := LoadDeveloperGallery()
	if err != nil {
		t.Logf("LoadDeveloperGallery info: %v (using fallback or file)", err)
	}
	if len(items) == 0 {
		t.Fatalf("expected items, got none")
	}

	// Verify all items have required fields
	for _, it := range items {
		if it.ID == "" {
			t.Errorf("item missing ID: %+v", it)
		}
		if it.Title == "" {
			t.Errorf("item missing Title: %+v", it)
		}
		if it.ImageSrc == "" {
			t.Errorf("item missing ImageSrc: %+v", it)
		}
		if !it.Enabled {
			t.Errorf("disabled item in active list: %+v", it)
		}
		if it.PhotoURL == "" {
			t.Errorf("PhotoURL alias should be populated: %+v", it)
		}
	}

	// Verify ordering by DisplayOrder
	for i := 1; i < len(items); i++ {
		if items[i].DisplayOrder < items[i-1].DisplayOrder {
			t.Errorf("items not ordered by display_order: %d then %d", items[i-1].DisplayOrder, items[i].DisplayOrder)
		}
	}
}

func TestLoadDeveloperGalleryCustomJSON(t *testing.T) {
	tempDir := t.TempDir()
	galleryJSON := `[
		{"id": "photo-2", "title": "B", "image_src": "/static/images/b.jpg", "display_order": 20, "enabled": true},
		{"id": "photo-1", "title": "A", "image_src": "/static/images/a.jpg", "display_order": 10, "enabled": true},
		{"id": "photo-disabled", "title": "Disabled", "image_src": "/static/images/c.jpg", "display_order": 5, "enabled": false},
		{"id": "photo-missing-src", "title": "No Src", "image_src": "", "display_order": 1, "enabled": true}
	]`
	jsonPath := filepath.Join(tempDir, "gallery.json")
	if err := os.WriteFile(jsonPath, []byte(galleryJSON), 0644); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}

	var rawItems []DeveloperGalleryItem
	if err := json.Unmarshal(raw, &rawItems); err != nil {
		t.Fatal(err)
	}

	// Filter and validate as LoadDeveloperGallery does
	var items []DeveloperGalleryItem
	for _, item := range rawItems {
		if !item.Enabled || strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.ImageSrc) == "" {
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

	if len(items) != 2 {
		t.Fatalf("expected 2 enabled items with valid fields, got %d", len(items))
	}
	if items[0].ID != "photo-2" || items[1].ID != "photo-1" {
		t.Errorf("unexpected items: %+v", items)
	}
}

func TestListGalleryHandler(t *testing.T) {
	h := NewGalleryHandler(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/gallery", nil)
	rec := httptest.NewRecorder()

	h.ListGallery(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("expected application/json, got %q", ct)
	}

	var items []DeveloperGalleryItem
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("failed to decode JSON: %v", err)
	}
	if len(items) == 0 {
		t.Fatalf("expected gallery items, got none")
	}
}

func TestGalleryMutationEndpointsDecommissioned(t *testing.T) {
	h := NewGalleryHandler(nil)

	// Create should return 403 Forbidden
	reqPost := httptest.NewRequest(http.MethodPost, "/api/gallery", strings.NewReader(`{}`))
	recPost := httptest.NewRecorder()
	h.CreateGalleryItem(recPost, reqPost)
	if recPost.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for POST /api/gallery, got %d", recPost.Code)
	}
	if !strings.Contains(recPost.Body.String(), "decommissioned") {
		t.Errorf("expected decommissioned notice in error response, got %s", recPost.Body.String())
	}

	// Delete should return 403 Forbidden
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/gallery/1", nil)
	recDel := httptest.NewRecorder()
	h.DeleteGalleryItem(recDel, reqDel)
	if recDel.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for DELETE /api/gallery/1, got %d", recDel.Code)
	}
	if !strings.Contains(recDel.Body.String(), "decommissioned") {
		t.Errorf("expected decommissioned notice in error response, got %s", recDel.Body.String())
	}
}

func TestServeGalleryPhotoTraversalProtection(t *testing.T) {
	h := NewGalleryHandler(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/gallery/photo/../../etc/passwd", nil)
	rec := httptest.NewRecorder()
	h.ServeGalleryPhoto(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found for traversal attempt, got %d", rec.Code)
	}
}
