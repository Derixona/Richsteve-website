package helpers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// staticTree builds a small on-disk tree to serve:
//
//	root/photos/          <- a directory with no index.html (the dangerous case)
//	root/photos/child.jpg
//	root/docs/index.html  <- a directory WITH an index.html (must keep working)
//	root/logo.png         <- a plain file
//
// and returns a handler wired exactly the way main.go wires the /static/
// prefix, so the test exercises the same StripPrefix -> guard -> FileServer
// composition the server actually runs.
func staticTree(t *testing.T) http.Handler {
	t.Helper()

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "photos"), 0o755); err != nil {
		t.Fatalf("create photos dir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatalf("create docs dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "photos", "child.jpg"), []byte("jpeg-bytes"), 0o644); err != nil {
		t.Fatalf("write child.jpg: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "index.html"), []byte("<p>docs index</p>"), 0o644); err != nil {
		t.Fatalf("write docs/index.html: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "logo.png"), []byte("png-bytes"), 0o644); err != nil {
		t.Fatalf("write logo.png: %v", err)
	}

	return http.StripPrefix("/static/", NoDirectoryListing(root)(http.FileServer(http.Dir(root))))
}

func get(t *testing.T, handler http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

// TestNoDirectoryListingRefusesBareDirectories is the regression for the
// exposure this guard exists to close: /static/uploads/avatars/ was mounted on
// the unauthenticated root router, so a listing there published the filename of
// every student photograph on the system to anyone who asked.
func TestNoDirectoryListingRefusesBareDirectories(t *testing.T) {
	handler := staticTree(t)

	// Both the "/dir/" and "/dir" spellings must be refused. FileServer would
	// otherwise redirect the second to the first and then list it.
	for _, target := range []string{
		"/static/photos/",
		"/static/photos",
		"/static/",
		"/static",
	} {
		rec := get(t, handler, target)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404; a directory listing must not be "+
				"served to an anonymous caller (body: %.120q)", target, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "child.jpg") {
			t.Errorf("GET %s leaked a filename from the directory contents", target)
		}
	}
}

// TestNoDirectoryListingStillServesFiles is the other half of the contract:
// the guard must remove the listing fallback and nothing else.
func TestNoDirectoryListingStillServesFiles(t *testing.T) {
	handler := staticTree(t)

	cases := []struct {
		name       string
		target     string
		wantBody   string
		wantStatus int
	}{
		{name: "file at the root", target: "/static/logo.png", wantBody: "png-bytes", wantStatus: http.StatusOK},
		{name: "file inside a listed directory", target: "/static/photos/child.jpg", wantBody: "jpeg-bytes", wantStatus: http.StatusOK},
		{name: "directory that has an index.html", target: "/static/docs/", wantBody: "docs index", wantStatus: http.StatusOK},
		{name: "missing file is still a 404", target: "/static/nope.png", wantStatus: http.StatusNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := get(t, handler, tc.target)
			if rec.Code != tc.wantStatus {
				t.Fatalf("GET %s = %d, want %d (body: %.120q)",
					tc.target, rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantBody != "" && !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Errorf("GET %s body = %.120q, want it to contain %q",
					tc.target, rec.Body.String(), tc.wantBody)
			}
		})
	}
}

// TestNoDirectoryListingResistsTraversal pins the path handling. The guard
// stats a file built from the request path, so a path that escaped the root
// would make it inspect -- and potentially permit -- a directory elsewhere on
// disk. Cleaning the rooted copy is what prevents that.
func TestNoDirectoryListingResistsTraversal(t *testing.T) {
	handler := staticTree(t)

	rec := get(t, handler, "/static/../photos/")
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /static/../photos/ = %d, want 404; a traversal path must not "+
			"turn a refused directory into a served one", rec.Code)
	}
}
