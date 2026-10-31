package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"sync"
)

type RoyaltyData struct {
	AcademicSession string `json:"academic_session"`
	MrName          string `json:"mr_name"`
	MrPhoto         string `json:"mr_photo"`
	MissName        string `json:"miss_name"`
	MissPhoto        string `json:"miss_photo"`
	JointPhoto      string `json:"joint_photo"`
	IsPublished     bool   `json:"is_published"`
	CoronationDate  string `json:"coronation_date,omitempty"`
	Description     string `json:"description,omitempty"`
}

type RoyaltyHandler struct {
	DB *sql.DB
	mu sync.RWMutex
	// In-memory fallback if migration 028 is pending authorization
	fallback RoyaltyData
}

func NewRoyaltyHandler(db *sql.DB) *RoyaltyHandler {
	return &RoyaltyHandler{
		DB: db,
		fallback: RoyaltyData{
			AcademicSession: "2026/2027",
			MrName:          "",
			MrPhoto:         "sudent_Pratical1.jpeg",
			MissName:        "",
			MissPhoto:       "sudent_Pratical5.jpeg",
			JointPhoto:      "sudent_Pratical3.jpeg",
			IsPublished:     false,
			Description:     "Annual Mr. & Miss Richsteve Academy Leadership and Ambassadorship Pageant.",
		},
	}
}

// GetCurrentRoyalty returns the currently published royalty showcase or fallback.
func (h *RoyaltyHandler) GetCurrentRoyalty(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// Check if table exists in DB
	var tableExists bool
	err := h.DB.QueryRow(`
		SELECT EXISTS (
			SELECT FROM information_schema.tables 
			WHERE table_schema = 'public' AND table_name = 'school_royalty'
		)
	`).Scan(&tableExists)

	if err == nil && tableExists {
		var rd RoyaltyData
		var coronation sql.NullString
		var desc sql.NullString
		rowErr := h.DB.QueryRow(`
			SELECT academic_session, mr_name, mr_photo, miss_name, miss_photo, joint_photo, is_published, coronation_date, description
			FROM school_royalty
			WHERE is_published = TRUE
			ORDER BY id DESC
			LIMIT 1
		`).Scan(&rd.AcademicSession, &rd.MrName, &rd.MrPhoto, &rd.MissName, &rd.MissPhoto, &rd.JointPhoto, &rd.IsPublished, &coronation, &desc)

		if rowErr == nil {
			if coronation.Valid {
				rd.CoronationDate = coronation.String
			}
			if desc.Valid {
				rd.Description = desc.String
			}
			_ = json.NewEncoder(w).Encode(rd)
			return
		}
	}

	// Graceful fallback if table is pending or no published record exists
	h.mu.RLock()
	data := h.fallback
	h.mu.RUnlock()

	_ = json.NewEncoder(w).Encode(data)
}

// PublishRoyalty allows authorized admin to update or publish the royalty showcase.
func (h *RoyaltyHandler) PublishRoyalty(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var req RoyaltyData
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}

	if req.AcademicSession == "" {
		req.AcademicSession = "2026/2027"
	}

	// Check if table exists in DB
	var tableExists bool
	_ = h.DB.QueryRow(`
		SELECT EXISTS (
			SELECT FROM information_schema.tables 
			WHERE table_schema = 'public' AND table_name = 'school_royalty'
		)
	`).Scan(&tableExists)

	if tableExists {
		_, err := h.DB.Exec(`
			INSERT INTO school_royalty 
			  (academic_session, mr_name, mr_photo, miss_name, miss_photo, joint_photo, is_published, description, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		`, req.AcademicSession, req.MrName, req.MrPhoto, req.MissName, req.MissPhoto, req.JointPhoto, req.IsPublished, req.Description)

		if err != nil {
			log.Printf("school_royalty insert error: %v", err)
		}
	}

	// Always update in-memory fallback
	h.mu.Lock()
	h.fallback = req
	h.mu.Unlock()

	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":  "success",
		"message": "Royalty showcase updated successfully",
		"data":    req,
	})
}
