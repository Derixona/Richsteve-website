package handlers

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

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

// uploadsURLPath, the URL prefix every upload stores on the account row, is
// declared in avatars.go -- the handler that answers it. Both files need it,
// and neither owns it exclusively: this one uses it to BUILD the stored value,
// that one to recognise it again.

// UploadsDir is the on-disk root that "/static/uploads/" URLs are served from.
//
// UPLOAD_ROOT overrides it. It is the LOCAL STORAGE fallback: it matters when
// Cloudinary is not configured, and it is what lets a deployment that prefers
// a mounted disk point uploads at a persistent volume instead of the ephemeral
// container filesystem. When it is unset the behaviour is byte-for-byte what it
// was before this file existed, which is what keeps local development and the
// existing tests unchanged.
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
// A configuration ERROR -- some but not all of the variables set -- is logged
// once and then treated as "not configured", so the application keeps serving
// from local disk instead of refusing to start. That is a deliberate choice:
// the safe failure for a misconfigured store is to keep working the way it did
// before, with a loud log line, rather than to take the school's site down.
// The log line names the missing variables and never their values.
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
	log.Printf("cloudinary: %v -- uploads will be stored on the local filesystem, "+
		"which is NOT durable on a host with an ephemeral disk", err)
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
