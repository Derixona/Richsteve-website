package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"school-backend/helpers"
	"school-backend/services"
)

// This file is the single place that decides WHERE uploaded files live, and
// the single place that decides WHAT URL is stored for them.
//
// Before it existed the same directory literal was written out at seven call
// sites across five files, so the read path and the write path could drift
// apart -- and they did: two of those sites were missed when production
// storage became configurable, which would have let a teacher's photograph
// upload successfully, return a URL, and then never display.
//
// THE URL CONTRACT DOES NOT CHANGE. Every upload still stores a
// "/static/uploads/..." path on the account row, and AvatarHandler still
// resolves that path back to an account before serving a byte. Templates keep
// rendering the stored value unchanged. What changes here is only the BACKING
// STORE: Cloudinary when it is configured, the local filesystem otherwise.

// defaultUploadsDir is where uploads live when Cloudinary is not configured,
// relative to the process working directory (the backend/ directory -- see the
// Render start command, which must run from there so that this and
// ../frontend/templates both resolve).
const defaultUploadsDir = "../frontend/static/uploads"

// uploadCleanupTimeout bounds a best-effort removal of a stored file.
const uploadCleanupTimeout = 15 * time.Second

// uploadsURLPath, the URL prefix every upload stores on the account row, is
// declared in avatars.go -- the handler that answers it. Both files need it,
// and neither owns it exclusively: this one uses it to BUILD the stored value,
// that one to recognise it again.

// UploadsDir is the on-disk root that "/static/uploads/" URLs are served from.
//
// UPLOAD_ROOT overrides it for LOCAL DEVELOPMENT (pointing the fallback at a
// scratch directory, as the tests do). It is NOT a production storage option:
// StoreUpload refuses to write to local disk in a deployed environment even
// when UPLOAD_ROOT is set, because a container filesystem -- mounted volume
// or not -- is the school's to configure and verify, whereas Cloudinary is
// the durable store this code guarantees. Production therefore requires
// Cloudinary (all three variables), and the startup validation enforces it.
// When UPLOAD_ROOT is unset the behaviour is byte-for-byte what it was before
// this file existed, which is what keeps local development and the existing
// tests unchanged.
//
// A relative UPLOAD_ROOT is resolved against the working directory, so an
// absolute path is what production should use.
func UploadsDir() string {
	if root := strings.TrimSpace(os.Getenv("UPLOAD_ROOT")); root != "" {
		return filepath.Clean(root)
	}
	return defaultUploadsDir
}

// uploadSubdir is the directory an upload handler writes into, e.g.
// uploadSubdir("avatars"). Handlers keep their existing per-kind subdirectory
// layout (avatars/, teachers/, parents/) so that the URLs already stored on
// existing account rows keep resolving to the same files.
func uploadSubdir(name string) string {
	return filepath.Join(UploadsDir(), name)
}

// ---------------------------------------------------------------------------
// Cloudinary
// ---------------------------------------------------------------------------

var (
	cloudinaryOnce    sync.Once
	cloudinaryService *services.CloudinaryService
	cloudinaryErr     error
)

// cloudinaryForUploads returns the process-wide Cloudinary service, or nil when
// Cloudinary is not configured.
//
// It is built once, lazily, on first use rather than at startup so that a
// deployment without Cloudinary (local development, and any test that does not
// set the variables) never constructs an SDK client at all.
//
// Partial configuration is logged once. Uploads fail rather than silently
// writing files to an ephemeral local disk. With no Cloudinary settings,
// local storage remains available for development or a persistent volume.
func cloudinaryForUploads() *services.CloudinaryService {
	cloudinaryOnce.Do(func() {
		svc, err := services.NewCloudinaryServiceFromEnv()
		if err != nil {
			cloudinaryErr = err
			logCloudinaryConfigError(err)
			return
		}
		cloudinaryService = svc
	})
	return cloudinaryService
}

// CloudinaryEnabled reports whether uploaded files are being stored in
// Cloudinary rather than on the local filesystem.
func CloudinaryEnabled() bool {
	return cloudinaryForUploads() != nil
}

// logCloudinaryConfigError records a partial Cloudinary configuration.
//
// It is a separate function so that the one place holding the error detail is
// also visibly the one place that must not put it in a response. The error
// text names variables, never values, but keeping the two apart means a future
// edit to the message cannot leak by accident either.
func logCloudinaryConfigError(err error) {
	if err == nil {
		return
	}
	log.Printf("cloudinary: %v -- uploads are unavailable until configuration is corrected", err)
}

// CloudinaryPublicID turns a stored "/static/uploads/..." path into the
// Cloudinary public id for the same asset.
//
// The extension is stripped, and that is the whole subtlety of this function.
// Cloudinary splits "avatars/1.jpg" into public id "avatars/1" plus format
// "jpg", but the SDK signs the string it is handed. Pass the extension to both
// and they disagree about the asset's identity -- so the upload succeeds, the
// delivery is signed over a name that does not exist, Cloudinary refuses the
// signature, and the photograph is broken in a way that looks like a signing
// bug rather than a naming one. Stripping here is what makes the two sides
// agree by construction.
//
// It reports false for anything that is not an uploaded-avatar path, which is
// what keeps it from being handed a value it was never meant to see.
func CloudinaryPublicID(storedPath string) (string, bool) {
	clean := path.Clean("/" + strings.TrimSpace(storedPath))
	if !strings.HasPrefix(clean, uploadsURLPath) {
		return "", false
	}
	rest := strings.TrimPrefix(clean, uploadsURLPath)
	if rest == "" || rest == "." {
		return "", false
	}
	if ext := path.Ext(rest); ext != "" {
		rest = strings.TrimSuffix(rest, ext)
	}
	if rest == "" || rest == "." {
		return "", false
	}
	return rest, true
}

// ---------------------------------------------------------------------------
// The storage decision
// ---------------------------------------------------------------------------

// ErrDurableStorageUnavailable is the refusal to write an upload anywhere that
// would not survive a restart.
var ErrDurableStorageUnavailable = errors.New("upload: durable storage is not configured")

// StoreUpload writes an uploaded file and returns the "/static/uploads/..."
// path to record on the account row.
//
// It is the ONE write path for uploads. Whether the bytes land in Cloudinary or
// on the local disk is decided here, so a handler cannot accidentally write to
// one store while the read path looks in the other -- which is exactly the bug
// that two hand-written call sites produced.
//
// subdir is the per-kind directory ("avatars", "teachers", "parents") and
// filename the already-sanitised, already-unique name for this upload. The
// caller stays responsible for validating the file itself (size, extension,
// sniffed type, decodability); this function only decides where it goes.
func StoreUpload(ctx context.Context, subdir, filename string, r io.Reader) (string, error) {
	subdir = strings.Trim(strings.TrimSpace(subdir), "/")
	filename = strings.TrimSpace(filename)
	if subdir == "" || filename == "" {
		return "", fmt.Errorf("upload: subdirectory and filename are required")
	}

	storedPath := uploadsURLPath + subdir + "/" + filename

	if svc := cloudinaryForUploads(); svc != nil {
		publicID, ok := CloudinaryPublicID(storedPath)
		if !ok {
			return "", fmt.Errorf("upload: %q is not a usable storage path", storedPath)
		}
		if err := svc.Store(ctx, publicID, r); err != nil {
			return "", err
		}
		return storedPath, nil
	}
	if cloudinaryErr != nil {
		return "", fmt.Errorf("upload storage is misconfigured; contact the school office")
	}
	// Local disk is for an explicitly local environment only. On a deployed
	// service it would report success and then lose the file at the next restart
	// (audit RSA-004), so the upload is refused instead.
	if !helpers.IsLocalEnvironment() {
		return "", ErrDurableStorageUnavailable
	}

	dir := uploadSubdir(subdir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("upload: prepare %s: %w", subdir, err)
	}

	dst, err := os.Create(filepath.Join(dir, filename))
	if err != nil {
		return "", fmt.Errorf("upload: create %s: %w", filename, err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, r); err != nil {
		// A partial file left on disk would be served as a corrupt image, so
		// it is removed rather than left behind under a name the database is
		// about to start pointing at.
		os.Remove(filepath.Join(dir, filename))
		return "", fmt.Errorf("upload: write %s: %w", filename, err)
	}

	return storedPath, nil
}

// DeleteUpload removes a stored upload from whichever store holds it. A file
// that is already gone is not an error.
func DeleteUpload(ctx context.Context, storedPath string) error {
	publicID, ok := CloudinaryPublicID(storedPath)
	if !ok {
		return fmt.Errorf("upload: %q is not a stored upload path", storedPath)
	}
	if svc := cloudinaryForUploads(); svc != nil {
		return svc.Delete(ctx, publicID)
	}
	root := filepath.Clean(UploadsDir())
	onDisk := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(path.Clean(storedPath), uploadsURLPath)))
	if !strings.HasPrefix(onDisk, root+string(filepath.Separator)) {
		return fmt.Errorf("upload: %q is outside the upload root", storedPath)
	}
	if err := os.Remove(onDisk); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// deleteUploadQuietly is cleanup that must not change the outcome of the request
// it runs in. It runs detached from the request's context, because the commonest
// reason to clean up is that the request has just failed.
func deleteUploadQuietly(ctx context.Context, storedPath string) {
	if strings.TrimSpace(storedPath) == "" {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), uploadCleanupTimeout)
	defer cancel()
	if err := DeleteUpload(cleanupCtx, storedPath); err != nil {
		log.Printf("upload: could not remove %q: %v", storedPath, err)
	}
}

// uploadToken is the unguessable part of a stored file name. Names that carry an
// id and a timestamp can be enumerated; this cannot.
func uploadToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// storePublicImage handles an administrator's upload of a photograph that will
// be shown publicly once something published names it. It writes its own error
// response and reports false on failure.
func storePublicImage(w http.ResponseWriter, r *http.Request, subdir, prefix string) (string, bool) {
	capAvatarUploadBody(w, r)
	if err := r.ParseMultipartForm(maxAvatarUploadBytes); err != nil {
		if isBodyTooLarge(err) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "The photograph must be 5 MB or smaller")
			return "", false
		}
		writeJSONError(w, http.StatusBadRequest, "Invalid upload")
		return "", false
	}
	file, header, err := r.FormFile("photo")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Choose a photograph to upload")
		return "", false
	}
	defer file.Close()
	if header.Size > maxAvatarUploadBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "The photograph must be 5 MB or smaller")
		return "", false
	}
	if err := validateAvatarFile(file, header.Filename); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return "", false
	}
	token, err := uploadToken()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "The photograph could not be saved")
		return "", false
	}
	filename := fmt.Sprintf("%s_%s%s", prefix, token, strings.ToLower(filepath.Ext(header.Filename)))
	stored, err := StoreUpload(r.Context(), subdir, filename, file)
	if err != nil {
		log.Printf("upload: storing a %s photograph failed: %v", subdir, err)
		writeJSONError(w, http.StatusServiceUnavailable, "The photograph could not be saved. Nothing was changed; please try again.")
		return "", false
	}
	return stored, true
}
