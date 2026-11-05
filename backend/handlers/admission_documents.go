package handlers

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"context"

	"school-backend/middleware"
)

const admissionDocumentsSubdir = "documents"

// allowedDocumentTypes maps a file extension to the only sniffed content type its
// bytes may have. Both must agree (audit RSA-012).
var allowedDocumentTypes = map[string]string{
	".pdf":  "application/pdf",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
}

// validateAdmissionDocument checks the file's size, name and actual content, and
// leaves the reader at byte 0.
func validateAdmissionDocument(file multipart.File, header *multipart.FileHeader) error {
	if header.Size > maxAvatarUploadBytes {
		return errors.New("The academic result must be 5 MB or smaller.")
	}
	want, ok := allowedDocumentTypes[strings.ToLower(filepath.Ext(header.Filename))]
	if !ok {
		return errors.New("The academic result must be a PDF, JPG or PNG file.")
	}
	defer file.Seek(0, io.SeekStart) //nolint:errcheck
	head := make([]byte, 512)
	n, err := file.Read(head)
	if err != nil && err != io.EOF {
		return errors.New("The academic result could not be read. Please choose the file again.")
	}
	if n == 0 || http.DetectContentType(head[:n]) != want {
		return errors.New("The academic result does not look like the PDF or image its name says it is. Please choose the original file.")
	}
	return nil
}

// admissionDocumentStore is the part of the Cloudinary service document retrieval
// needs. The concrete *services.CloudinaryService satisfies it.
type admissionDocumentStore interface {
	OpenDocument(ctx context.Context, publicID string) (io.ReadCloser, string, error)
}

// AdmissionDocumentHandler lets the school office open an applicant's uploaded
// academic result. Documents are served by nothing else: /static/uploads looks
// up avatar owners only, so a document path matches nobody there.
type AdmissionDocumentHandler struct {
	DB *sql.DB

	// UploadDir and Store override the configured stores in tests.
	UploadDir string
	Store     admissionDocumentStore
}

func (h *AdmissionDocumentHandler) store() admissionDocumentStore {
	if h.Store != nil {
		return h.Store
	}
	if svc := cloudinaryForUploads(); svc != nil {
		return svc
	}
	return nil
}

// ServeDocument answers GET /registration/{id}/document for admin and admin staff.
//
// The bytes pass through this process, as with avatars: the browser never gets a
// Cloudinary URL, so nothing it could forward outlives the session that opened it.
func (h *AdmissionDocumentHandler) ServeDocument(w http.ResponseWriter, r *http.Request) {
	role, _ := middleware.RoleFromContext(r)
	if role != "admin" && role != "staff" {
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}
	userID, _ := middleware.UserIDFromContext(r)
	studentID, ok := parseStudentIDParam(w, r)
	if !ok {
		return
	}

	var stored string
	err := h.DB.QueryRowContext(r.Context(), `SELECT COALESCE(academic_result_path, '') FROM students WHERE id = $1`, studentID).Scan(&stored)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeJSONError(w, http.StatusNotFound, "No application found with that ID")
		return
	case err != nil:
		log.Printf("admission document: lookup for student %d failed: %v", studentID, err)
		writeJSONError(w, http.StatusServiceUnavailable, "The document could not be loaded")
		return
	case stored == "":
		writeJSONError(w, http.StatusNotFound, "This application has no academic result on file")
		return
	}
	if !strings.HasPrefix(path.Clean(stored), uploadsURLPath+admissionDocumentsSubdir+"/") {
		log.Printf("admission document: student %d holds an unexpected path", studentID)
		writeJSONError(w, http.StatusNotFound, "This application has no academic result on file")
		return
	}

	// An audit line for every opening of a child's academic record.
	log.Printf("admission document: %s %q opened the document of student %d", role, userID, studentID)

	w.Header().Set("Cache-Control", "private, no-store")
	if h.serveFromDisk(w, r, stored, studentID) {
		return
	}
	h.serveFromStore(w, r, stored, studentID)
}

func documentDisposition(studentID int, contentType string) string {
	ext := ".pdf"
	switch contentType {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	}
	return fmt.Sprintf(`inline; filename="academic-result-%d%s"`, studentID, ext)
}

func (h *AdmissionDocumentHandler) serveFromDisk(w http.ResponseWriter, r *http.Request, stored string, studentID int) bool {
	root := strings.TrimSpace(h.UploadDir)
	if root == "" {
		root = UploadsDir()
	}
	root = filepath.Clean(root)
	onDisk := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(path.Clean(stored), uploadsURLPath)))
	if !strings.HasPrefix(onDisk, root+string(filepath.Separator)) {
		return false
	}
	file, err := os.Open(onDisk)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		return false
	}

	// The content type comes from the bytes, never from the stored name, and
	// anything outside the allow-list is not relayed from this origin.
	head := make([]byte, 512)
	n, _ := file.Read(head)
	contentType := http.DetectContentType(head[:n])
	if !isAllowedDocumentType(contentType) {
		log.Printf("admission document: student %d's file has refused type %q", studentID, contentType)
		writeJSONError(w, http.StatusNotFound, "This document cannot be displayed")
		return true
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "The document could not be loaded")
		return true
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", documentDisposition(studentID, contentType))
	http.ServeContent(w, r, "", info.ModTime(), file)
	return true
}

func isAllowedDocumentType(contentType string) bool {
	for _, allowed := range allowedDocumentTypes {
		if contentType == allowed {
			return true
		}
	}
	return false
}

func (h *AdmissionDocumentHandler) serveFromStore(w http.ResponseWriter, r *http.Request, stored string, studentID int) {
	store := h.store()
	publicID, ok := CloudinaryPublicID(stored)
	if store == nil || !ok {
		log.Printf("admission document: student %d's file is not on this server and no object store is configured", studentID)
		writeJSONError(w, http.StatusNotFound, "The stored document could not be found")
		return
	}
	body, contentType, err := store.OpenDocument(r.Context(), publicID)
	if err != nil {
		log.Printf("admission document: fetching student %d's file failed: %v", studentID, err)
		writeJSONError(w, http.StatusNotFound, "The stored document could not be retrieved")
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", documentDisposition(studentID, contentType))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	if _, err := io.Copy(w, body); err != nil {
		log.Printf("admission document: streaming student %d's file failed: %v", studentID, err)
	}
}
