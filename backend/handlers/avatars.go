package handlers

import (
	"context"
	"database/sql"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"school-backend/middleware"
)

// Uploaded profile photographs used to be served by the generic static file
// route, which is mounted on the ROOT router ahead of every authenticated one
// (main.go). Anyone who knew or guessed a filename could fetch a student's
// photograph with no credentials at all, and the names are guessable by
// construction -- they carry the owner's ID and a Unix timestamp.
//
// AvatarHandler is the replacement. It is registered at /static/uploads/ on the
// root router, BEFORE the public /static/ mount, and answers only after
// resolving which account the requested file belongs to and checking that the
// caller may see that account's picture. The public file server additionally
// refuses the uploads subtree outright (helpers.NoUploadsServed), so the
// protection does not rest on the order those two routes happen to be
// registered in.
//
// THE OWNER COMES FROM THE DATABASE, NOT THE FILENAME. Parsing the name would
// make attacker-controlled text a second source of truth about authorization,
// and the upload code has changed the name's shape more than once:
// "teacher-1-1700000000.jpg" from a teacher's own upload versus
// "teacher_1_1700000000_name.jpg" from the admin's upload of the same picture.
// Matching the path stored on the account row also means a file is served only
// while it is some account's CURRENT avatar, so a photograph that has since
// been replaced stops being reachable at its old URL, and the upload handler then
// removes the replaced file.
type AvatarHandler struct {
	DB *sql.DB

	// UploadDir overrides uploadsDir. Tests point it at a temporary directory
	// so they exercise a real file on disk; the server leaves it empty.
	UploadDir string

	// Cloudinary overrides the process-wide Cloudinary service.
	//
	// It is an interface rather than the concrete service so that the proxy
	// path -- which is where an authorization bug would expose a photograph --
	// can be driven in a test without reaching the network. The server leaves
	// it nil and the package-wide service built from the environment is used.
	Cloudinary avatarObjectStore
}

// avatarObjectStore is the part of the Cloudinary service this handler needs.
//
// Narrow on purpose: serving a photograph requires fetching its bytes and
// nothing else, so the handler cannot upload, delete, or build a URL even by
// accident. The concrete *services.CloudinaryService satisfies it.
type avatarObjectStore interface {
	Open(ctx context.Context, publicID string) (io.ReadCloser, string, error)
}

// objectStore returns the Cloudinary store to read from, or nil when uploads
// are being kept on the local filesystem.
func (h *AvatarHandler) objectStore() avatarObjectStore {
	if h.Cloudinary != nil {
		return h.Cloudinary
	}
	if svc := cloudinaryForUploads(); svc != nil {
		return svc
	}
	return nil
}

const (
	// uploadsURLPath is the URL prefix every avatar upload stores on the
	// account row, and therefore the prefix this handler answers.
	uploadsURLPath = "/static/uploads/"
)

// uploadRoot is the directory the stored URLs are relative to.
//
// It comes from UploadsDir (upload_storage.go) rather than a literal here, so
// that the directory files are READ from is decided in the same place as the
// directory they are WRITTEN to -- and so production can point both at a
// persistent volume with UPLOAD_ROOT.
func (h *AvatarHandler) uploadRoot() string {
	if root := strings.TrimSpace(h.UploadDir); root != "" {
		return root
	}
	return UploadsDir()
}

// avatarOwner is the account a stored avatar path belongs to.
//
// Role is the TABLE the file was found in, with one deliberate exception: rows
// in admin_credentials -- the main admin and the admin staff -- are both
// reported as "admin", because that table is keyed by the account id
// ("admin" / "admin_staff") rather than by a per-role primary key. Code that
// needs to tell the two apart compares against the account id, which is what
// the self check below does.
type avatarOwner struct {
	Role string
	ID   string
}

// ServeAvatar answers GET/HEAD /static/uploads/{path}.
//
// Order of operations, which is also the order of disclosure:
//
//	identity   -> 401 before any lookup, so an anonymous caller costs no query
//	ownership  -> 404 if no account currently holds this file as its avatar
//	authorize  -> 403 if the caller may not see that account's picture
//	file       -> 404 if the row exists but the file does not
//
// Authorization precedes the file check on purpose: a caller who is not allowed
// to see the picture learns nothing about whether the file is there.
func (h *AvatarHandler) ServeAvatar(w http.ResponseWriter, r *http.Request) {
	// The route is wrapped in AuthMiddleWare, so an unauthenticated request
	// normally never reaches here. The check stays because this handler is the
	// only thing standing between a file and the internet, and it should be
	// safe to mount even if that wiring changes.
	userID, ok := middleware.UserIDFromContext(r)
	if !ok || userID == "" {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	storedPath, ok := avatarStoredPath(r.URL.Path)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "Avatar not found")
		return
	}

	owner, err := h.findAvatarOwner(storedPath)
	if err == sql.ErrNoRows {
		// No account holds this file as its avatar: a replaced photograph, a
		// stray file, or a made-up name all land here, and all look the same.
		writeJSONError(w, http.StatusNotFound, "Avatar not found")
		return
	}
	if err != nil {
		log.Printf("avatar: could not resolve the owner of %q: %v", storedPath, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not load the profile picture")
		return
	}

	allowed, err := h.mayViewAvatar(r, owner)
	if err != nil {
		log.Printf("avatar: could not check %s %s against the %s avatar %q: %v",
			roleFromRequest(r), userID, owner.Role, storedPath, err)
		writeJSONError(w, http.StatusInternalServerError, "Could not load the profile picture")
		return
	}
	if !allowed {
		// Logged because this is the line the vulnerability was about: a
		// request for somebody else's photograph. Neither the status nor the
		// message distinguishes "not yours" from "not there" any further than
		// the rest of the API already does; what makes the two cases above
		// different is that they were reached at all.
		log.Printf("avatar: %s %q denied access to the %s avatar %q",
			roleFromRequest(r), userID, owner.Role, storedPath)
		writeJSONError(w, http.StatusForbidden, "Forbidden")
		return
	}

	h.serveAvatarFile(w, r, storedPath)
}

// avatarStoredPath turns a request path into the value stored on the account
// row, or reports false when the request does not name an uploaded avatar.
//
// The leading slash is put back and the result cleaned, so "/static/uploads//x"
// and "/static/uploads/./x" name the same file as the stored path does, while
// "/static/uploads/../../etc/passwd" cleans to something outside the prefix and
// is refused here. Even if it were not, it would then have to match a row in
// the database before anything was opened.
func avatarStoredPath(requestPath string) (string, bool) {
	clean := path.Clean("/" + strings.TrimSpace(requestPath))
	if !strings.HasPrefix(clean, uploadsURLPath) {
		return "", false
	}
	rest := strings.TrimPrefix(clean, uploadsURLPath)
	if rest == "" || rest == "." {
		return "", false
	}
	return clean, true
}

// findAvatarOwner resolves a stored avatar path to the account holding it.
//
// One query rather than four, because the tables that can carry an avatar have
// nothing else in common and the request only needs the first match. The
// comparison is exact: the stored value is always the one the upload handlers
// wrote, and avatarStoredPath has already normalised the request into that same
// shape.
func (h *AvatarHandler) findAvatarOwner(storedPath string) (avatarOwner, error) {
	var owner avatarOwner
	err := h.DB.QueryRow(`
		SELECT owner_role, owner_id FROM (
			SELECT 'student' AS owner_role, id::text AS owner_id FROM students           WHERE avatar_path = $1
			UNION ALL
			SELECT 'teacher',              id::text           FROM teachers           WHERE avatar_path = $1
			UNION ALL
			SELECT 'parent',               id::text           FROM parents            WHERE avatar_path = $1
			UNION ALL
			SELECT 'admin',                account_id         FROM admin_credentials  WHERE avatar_path = $1
		) owners
		LIMIT 1
	`, storedPath).Scan(&owner.Role, &owner.ID)
	if err != nil {
		return avatarOwner{}, err
	}
	return owner, nil
}

// mayViewAvatar applies the permission model the application already has,
// expressed as routes and pages rather than invented here. Each branch names
// the pages that depend on it.
//
// The rules are a strict subset of what was reachable while these files were
// public, and every one of them is a permission the interface already relies
// on: no caller gains access to a picture they could not already see on a page
// they can open, and no page loses a picture it was showing.
func (h *AvatarHandler) mayViewAvatar(r *http.Request, owner avatarOwner) (bool, error) {
	role := roleFromRequest(r)
	userID, _ := middleware.UserIDFromContext(r)

	// Your own picture, always. For the three per-role tables the role has to
	// match as well as the id, because students, teachers and parents have
	// separate id sequences and the same number names an account in each -- the
	// collision that handlers/auth.go documents at length. For admin_credentials
	// the account id is the key and is already unique across the two accounts
	// ("admin", "admin_staff"), so the id alone settles it.
	if userID == owner.ID && (owner.Role == "admin" || role == owner.Role) {
		return true, nil
	}

	switch role {
	case "admin":
		// The main admin runs the school: every student, teacher and parent
		// list, the registration queue, the result-review workspace, and both
		// settings pages.
		return true, nil

	case "staff":
		// Admin staff hold the same student, teacher and parent lists as the
		// admin (/student/all, /teacher/all, /parent/all, /registration/pending)
		// and the same result workspace (/result/class-overview,
		// /result/student-result). They do NOT hold /admin/settings, so the
		// main admin's own picture is not theirs to fetch.
		return owner.Role == "student" || owner.Role == "teacher" || owner.Role == "parent", nil

	case "teacher":
		// A teacher sees their own picture (above) and the students they teach.
		// teacher/score-entry.html renders an avatar on every roster row, and
		// that roster comes from /result/students-for-class, which is scoped to
		// one class and subject the teacher is assigned to.
		if owner.Role != "student" {
			return false, nil
		}
		return h.teacherTeachesStudent(r, owner.ID)

	case "parent":
		// A parent sees their own picture (above) and their linked children.
		// student/result.html draws the child selector from the same
		// parent_children links, and /result/child-results checks them too.
		if owner.Role != "student" {
			return false, nil
		}
		return h.parentLinkedToStudent(userID, owner.ID)
	}

	// A student reaching another student's picture, and any role not listed
	// above, end here.
	return false, nil
}

// roleFromRequest is the role the verified token carries, with the admin-staff
// spelling folded onto the role the application uses.
//
// handlers/auth.go mints the admin-staff token with role "staff" (both the
// env-configured account and the "admin_staff" username end up there), which is
// what middleware.RequireRole normalises everything to as well. The unnormalised
// spelling is accepted anyway so a token minted by an older build cannot fall
// through to the default deny and lose its own account access.
func roleFromRequest(r *http.Request) string {
	role, _ := middleware.RoleFromContext(r)
	if role == "admin_staff" {
		return "staff"
	}
	return role
}

// teacherTeachesStudent reports whether this teacher is assigned to a class the
// student is currently in.
//
// The assignment table is keyed by class_id while the student row carries the
// class name, so the two are joined on the name -- the same join the roster
// query makes, which is what keeps this check answering exactly the question
// "would this student appear on one of my score sheets".
//
// teacherIDFromRequest is reused rather than re-derived so that "this session
// is a teacher" means here what it already means on the score-entry paths.
func (h *AvatarHandler) teacherTeachesStudent(r *http.Request, studentID string) (bool, error) {
	teacherID, ok := teacherIDFromRequest(h.DB, r)
	if !ok {
		return false, nil
	}
	studentIDInt, err := strconv.Atoi(strings.TrimSpace(studentID))
	if err != nil || studentIDInt <= 0 {
		return false, nil
	}

	var teaches bool
	err = h.DB.QueryRow(`
		SELECT EXISTS(
			SELECT 1
			FROM students s
			JOIN classes c ON c.name = s.class
			JOIN teacher_assignments ta ON ta.class_id = c.id
			WHERE s.id = $1 AND ta.teacher_id = $2
		)
	`, studentIDInt, teacherID).Scan(&teaches)
	if err != nil {
		return false, err
	}
	return teaches, nil
}

// parentLinkedToStudent reports whether the parent_children table links these
// two accounts.
//
// It is deliberately the link alone, and not the child's is_active flag that
// some child queries also filter on: the link is the relationship that grants
// access, and a parent who has been linked to a student keeps being that
// student's parent while their row is inactive. Gating the picture on a second
// condition would be a permission decision, and this fix does not make one.
func (h *AvatarHandler) parentLinkedToStudent(userID, studentID string) (bool, error) {
	parentIDInt, err := strconv.Atoi(strings.TrimSpace(userID))
	if err != nil || parentIDInt <= 0 {
		return false, nil
	}
	studentIDInt, err := strconv.Atoi(strings.TrimSpace(studentID))
	if err != nil || studentIDInt <= 0 {
		return false, nil
	}

	var linked bool
	err = h.DB.QueryRow(
		"SELECT EXISTS(SELECT 1 FROM parent_children WHERE parent_id = $1 AND student_id = $2 AND verification_status = 'verified')",
		parentIDInt, studentIDInt,
	).Scan(&linked)
	if err != nil {
		return false, err
	}
	return linked, nil
}

// serveAvatarFile sends the avatar, from whichever store holds it.
//
// TWO STORES, ONE ORDER. A file is looked for on the local disk first and, only
// if it is not there, in Cloudinary. The order matters and is not arbitrary:
//
//   - Local first keeps every existing behaviour identical. Local development
//     has no Cloudinary configured, so the disk is the only store; the
//     photographs already committed to the repository keep being served from
//     where they have always been.
//   - A deployment with Cloudinary writes NEW uploads there and never to disk,
//     so a new photograph is simply absent locally and falls through. The two
//     stores cannot disagree about the same file, because every upload is named
//     with a Unix timestamp and therefore has exactly one name in one store.
//
// AUTHORIZATION HAS ALREADY HAPPENED. This function is reached only after
// findAvatarOwner resolved the file to an account and mayViewAvatar approved
// the caller, so nothing here re-decides who may look. What it must not do is
// become a second, weaker way to reach a file -- which is why the disk path is
// rebuilt from the stored value rather than the URL and re-checked to be inside
// the upload root below.
//
// http.ServeContent is used instead of http.FileServer or http.ServeFile
// because it handles the conditional and ranged requests the browser sends for
// an image without also being willing to serve directories or to redirect on
// paths it does not like.
func (h *AvatarHandler) serveAvatarFile(w http.ResponseWriter, r *http.Request, storedPath string) {
	root := filepath.Clean(h.uploadRoot())
	onDisk := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(storedPath, uploadsURLPath)))

	// The stored path came from the database and matched a row, so an escape is
	// already impossible; this makes it impossible twice over.
	if onDisk == root || !strings.HasPrefix(onDisk, root+string(filepath.Separator)) {
		h.serveAvatarFromObjectStore(w, r, storedPath)
		return
	}

	file, err := os.Open(onDisk)
	if err != nil {
		// Not on disk. Either this deployment stores uploads in Cloudinary, or
		// the row names a file that has gone -- replaced without the row being
		// updated, or removed outside the application. Both are answered the
		// same way, and only the first can succeed.
		h.serveAvatarFromObjectStore(w, r, storedPath)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || info.IsDir() {
		h.serveAvatarFromObjectStore(w, r, storedPath)
		return
	}

	// The picture belongs to one account, so no shared cache may keep a copy
	// that could be handed to a different caller. The browser may still cache
	// its own copy, and Last-Modified (set by ServeContent) keeps that cheap.
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, filepath.Base(onDisk), info.ModTime(), file)
}

// serveAvatarFromObjectStore streams an avatar held in Cloudinary.
//
// The bytes are fetched by THIS process using a signed delivery URL built from
// the API secret, and relayed to the caller. The signed URL is a bearer
// credential -- anyone holding it can fetch the photograph until it expires --
// so it is never written to a response, never logged, and never reaches the
// browser. The client sees only the image.
//
// Everything that could not be served is a 404, matching what a missing file on
// disk produces. Nothing here distinguishes "no such asset" from "the store is
// unreachable", because the caller has already been told they may see this
// picture and has no use for the difference.
func (h *AvatarHandler) serveAvatarFromObjectStore(w http.ResponseWriter, r *http.Request, storedPath string) {
	store := h.objectStore()
	if store == nil {
		writeJSONError(w, http.StatusNotFound, "Avatar not found")
		return
	}

	publicID, ok := CloudinaryPublicID(storedPath)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "Avatar not found")
		return
	}

	body, contentType, err := store.Open(r.Context(), publicID)
	if err != nil {
		// Logged because this is an operational failure an operator has to be
		// able to see -- a bad signing configuration or an unset secret looks
		// exactly like this. The error text carries the public id and a status,
		// never the signature or the secret.
		log.Printf("avatar: could not fetch %q from object storage: %v", publicID, err)
		writeJSONError(w, http.StatusNotFound, "Avatar not found")
		return
	}
	defer body.Close()

	w.Header().Set("Content-Type", contentType)
	// Same reasoning as the disk path: one account owns this picture, so no
	// shared cache may hold a copy for a different caller.
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)

	if _, err := io.Copy(w, body); err != nil {
		// The status line is already sent, so this cannot become an error
		// response. It is worth a log line all the same: a truncated image is
		// otherwise indistinguishable from a client that went away.
		log.Printf("avatar: streaming %q to the client failed: %v", publicID, err)
	}
}
