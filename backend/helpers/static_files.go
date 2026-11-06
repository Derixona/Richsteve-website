package helpers

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// NoDirectoryListing wraps an http.FileServer so that a request naming a
// directory is answered with 404 instead of a generated index page.
//
// WHY THIS IS NEEDED. Go's http.FileServer falls back to rendering an HTML
// listing of a directory whenever that directory has no index.html. The
// /static/ prefix is mounted on the ROOT router, ahead of the authenticated
// subrouter (main.go), so it is reachable with no credentials at all. That
// combination meant an anonymous GET /static/uploads/avatars/ returned the
// filename of every student, teacher and parent avatar on the system --
// photographs of minors, with no access control and no way to tell who had
// listed them.
//
// The names are also guessable without the listing (they are built as
// "<owner>_<unix-seconds>_<original>"), so the listing was an accelerant
// rather than the only way in. The listing is no longer the last line of
// defence either: uploads are now served by handlers/avatars.go, which resolves
// the file to its owning account and checks the caller, and NoUploadsServed
// below keeps this file server from ever answering under that subtree again.
//
// A directory that DOES contain an index.html keeps its normal behaviour, so
// this only removes the listing fallback and not any intended page.
//
// root is the directory the wrapped FileServer was given; the request path
// passed in must already be relative to it (i.e. apply StripPrefix first).
func NoDirectoryListing(root string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if dirHasNoIndex(root, r.URL.Path) {
				http.NotFound(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// NoUploadsServed wraps an http.FileServer so that it refuses everything under
// uploadsPath, whatever else it is asked for.
//
// WHY THIS IS NEEDED, AND WHY IT IS NOT REDUNDANT. Uploaded profile
// photographs are not public. handlers/avatars.go answers /static/uploads/ only
// after resolving the file to its owning account and checking that the caller
// may see that account's picture, and it is registered on the root router ahead
// of the /static/ mount that would otherwise answer the same URLs. That
// ordering is what makes an avatar request reach the checking handler at all --
// gorilla/mux matches in registration order.
//
// Ordering is also exactly the kind of thing a later edit reorders without
// noticing, and reordering those two lines silently restores public access to
// every student's photograph. So this guard does not depend on ordering: it is
// applied to the PUBLIC static handler, which then refuses the uploads subtree
// no matter which routes exist, were moved, or were removed.
//
// The two work together. The router sends avatar requests to the handler that
// checks; this makes the file server incapable of serving them even if it is
// reached with one.
//
// Everything else under the same root is untouched, so the public assets
// (/static/assets/...) keep working exactly as before.
//
// uploadsPath is matched against the request path as the wrapped handler sees
// it, i.e. after StripPrefix.
func NoUploadsServed(uploadsPath string) func(http.Handler) http.Handler {
	prefix := "/" + strings.Trim(strings.TrimSpace(uploadsPath), "/")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Cleaned on a rooted copy first, so "//uploads/x", "/uploads/./x"
			// and "/uploads/a/../x" are all recognised as the same subtree
			// rather than slipping past a plain prefix comparison.
			clean := path.Clean("/" + r.URL.Path)
			if clean == prefix || strings.HasPrefix(clean, prefix+"/") {
				http.NotFound(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// dirHasNoIndex reports whether the request path resolves to a directory that
// has no index.html to serve.
//
// It returns false -- meaning "let the FileServer handle it" -- for anything
// it cannot positively identify as a bare directory, so a file request, a
// missing path, or a permission error all keep their existing behaviour rather
// than being turned into a 404 here.
func dirHasNoIndex(root, requestPath string) bool {
	// path.Clean on a rooted copy collapses "." and ".." segments, so an
	// encoded traversal cannot walk out of root and make this check inspect
	// (and allow) a directory somewhere else on disk.
	clean := path.Clean("/" + requestPath)
	onDisk := filepath.Join(root, filepath.FromSlash(clean))

	info, err := os.Stat(onDisk)
	if err != nil || !info.IsDir() {
		return false
	}

	index, err := os.Stat(filepath.Join(onDisk, "index.html"))
	return err != nil || index.IsDir()
}

// RevalidateCode makes browsers ask before reusing a stylesheet or script. Those files
// keep the same names between deploys, so without this a browser could pair a new page
// with an old script. A file that has not changed still costs only a 304.
func RevalidateCode(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "js/") || strings.HasPrefix(r.URL.Path, "css/") {
			w.Header().Set("Cache-Control", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}
