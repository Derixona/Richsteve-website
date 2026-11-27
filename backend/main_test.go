package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"school-backend/helpers"

	"github.com/gorilla/mux"
)

// These tests cover the half of the avatar fix that no handler test can see:
// WHICH route answers a request for an uploaded file.
//
// Uploads live inside the directory the public static route serves, and both
// prefixes are registered on the root router, where gorilla/mux matches in
// registration order. Before this change the only route claiming
// /static/uploads/ was the file server, so the answer to "who may read this
// photograph" was "anyone who asks". The fix registers a route that checks
// permissions ahead of it. Whether that actually took effect depends on
// matching order, and matching order is not visible in either route -- so it is
// tested by driving requests through the real router.
//
// newRouter takes the database as an argument so these tests can build the
// application's actual route table. nil is enough: every request below is
// answered before a handler queries anything.

// anUploadedAvatar returns the URL of an avatar file that exists in the
// repository, so the tests below ask for a file that is really there rather
// than for a name that would 404 whatever the routing did.
//
// Uploads are runtime data and frontend/static/uploads/ is gitignored, so a
// checkout that has never had an avatar uploaded -- a fresh clone, CI, this
// machine after the uploads directory was cleaned -- has nothing here to
// request. That used to fail two tests that have nothing to do with uploads
// existing, which made a broken suite look like a broken feature.
//
// The file is therefore created when it is missing, and removed again when the
// test that asked for it finishes. Nothing about the assertions changes: they
// still request a real file at a real path and still prove which route answers,
// which is the only thing they were ever measuring. Only the file's provenance
// is different, and creating it is what makes the test independent of whatever
// someone happened to have uploaded.
func anUploadedAvatar(t *testing.T) (urlPath, onDisk string) {
	t.Helper()

	matches, err := filepath.Glob(filepath.Join("..", "frontend", "static", "uploads", "*", "*"))
	if err != nil {
		t.Fatalf("look for an uploaded avatar: %v", err)
	}
	for _, match := range matches {
		if info, err := os.Stat(match); err != nil || info.IsDir() || strings.Contains(filepath.Base(match), " ") {
			continue
		}
		// The uploads directory sits inside the directory /static/ serves, so
		// the URL is the path below "frontend/static".
		url, err := filepath.Rel(filepath.Join("..", "frontend", "static"), match)
		if err != nil {
			t.Fatalf("relativise %s: %v", match, err)
		}
		return "/static/" + filepath.ToSlash(url), match
	}

	// Nothing uploaded. Write one rather than skip: these tests exist to prove a
	// route refuses an unauthenticated request for a real file, and a skipped
	// test proves neither that the route protects uploads nor that it would
	// still be found if it stopped.
	dir := filepath.Join("..", "frontend", "static", "uploads", "avatars")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create the uploads directory for the fixture (%s): %v", dir, err)
	}
	onDisk = filepath.Join(dir, "test-fixture-avatar.jpg")
	if err := os.WriteFile(onDisk, []byte("fixture avatar bytes"), 0o644); err != nil {
		t.Fatalf("write the avatar fixture (%s): %v", onDisk, err)
	}
	t.Cleanup(func() {
		if err := os.Remove(onDisk); err != nil && !os.IsNotExist(err) {
			t.Errorf("remove the avatar fixture %s: %v", onDisk, err)
		}
	})

	return "/static/uploads/avatars/test-fixture-avatar.jpg", onDisk
}

// TestUploadedAvatarsAreNotServedByThePublicStaticRoute is the vulnerability,
// stated as a request.
//
// The status is what makes this decisive: 401 can only come from the route that
// checks permissions. The public file server would have answered 200 with the
// photograph before this change, and 404 for a missing file after it -- neither
// of which is 401. So this asserts which route claimed the URL, not merely that
// something refused it.
func TestUploadedAvatarsAreNotServedByThePublicStaticRoute(t *testing.T) {
	urlPath, onDisk := anUploadedAvatar(t)

	if _, err := os.Stat(onDisk); err != nil {
		t.Fatalf("the avatar these tests request is not on disk (%s): %v", onDisk, err)
	}

	r := newRouter(nil)

	req := httptest.NewRequest(http.MethodGet, urlPath, nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("an unauthenticated request for %s was answered %d, want %d.\n"+
			"A 200 means the public static route is serving uploaded photographs again.\n"+
			"A 404 means the URL is being claimed by something that never checks "+
			"permissions, so the file is not protected, only unlisted.",
			onDisk, rec.Code, http.StatusUnauthorized)
	}
	if body, err := os.ReadFile(onDisk); err == nil && len(body) > 0 && strings.Contains(rec.Body.String(), string(body)) {
		t.Errorf("the refusal carried the file itself")
	}
}

// TestTheUploadsPrefixIsClaimedEvenForFilesThatDoNotExist checks the route
// matches on the prefix rather than on the file, so a guess at a filename that
// is not there is answered the same way as one that is -- an unauthenticated
// caller cannot use the difference to learn which avatars exist.
func TestTheUploadsPrefixIsClaimedEvenForFilesThatDoNotExist(t *testing.T) {
	r := newRouter(nil)

	req := httptest.NewRequest(http.MethodGet, "/static/uploads/avatars/nothing-here-1700000000.jpg", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("an unauthenticated request for a missing avatar was answered %d, want %d",
			rec.Code, http.StatusUnauthorized)
	}
}

// TestUploadedAvatarsAreAlsoRefusedByTheFileServerItself covers the guard that
// does not depend on registration order.
//
// The router below is built with the public static mount and WITHOUT the avatar
// route -- the wiring as it would look if someone later moved or removed that
// registration. The uploads subtree must still not be servable, because the
// protection should survive that mistake rather than depend on it not happening.
func TestUploadedAvatarsAreAlsoRefusedByTheFileServerItself(t *testing.T) {
	urlPath, onDisk := anUploadedAvatar(t)

	staticDir := "../frontend/static/"
	r := mux.NewRouter()
	r.PathPrefix("/static/").Handler(http.StripPrefix("/static/",
		helpers.NoUploadsServed("uploads")(
			helpers.NoDirectoryListing(staticDir)(http.FileServer(http.Dir(staticDir))))))

	req := httptest.NewRequest(http.MethodGet, urlPath, nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code == http.StatusOK {
		t.Fatalf("without the avatar route, the public file server served %s (%d) -- the "+
			"protection is resting on registration order alone", onDisk, rec.Code)
	}

	// And the directory itself, which is what used to hand out every filename.
	dirReq := httptest.NewRequest(http.MethodGet, "/static/uploads/avatars/", nil)
	dirRec := httptest.NewRecorder()
	r.ServeHTTP(dirRec, dirReq)
	if dirRec.Code == http.StatusOK {
		t.Errorf("GET /static/uploads/avatars/ was answered 200 without the avatar route")
	}
}

// TestPublicStaticAssetsAreStillServed is the other side of the guard: the
// uploads subtree is refused, and everything else under /static/ behaves as it
// did. Without this, a guard that 404'd the whole prefix would pass every test
// above while breaking every stylesheet in the application.
func TestPublicStaticAssetsAreStillServed(t *testing.T) {
	r := newRouter(nil)

	for _, asset := range []string{
		"/static/js/public.js",
		"/static/css/styles.css",
		"/static/assets/img/default-avatar.svg",
		"/static/assets/img/Rcculogo.png",
		"/static/assets/img/student_background.jpg",
	} {
		t.Run(asset, func(t *testing.T) {
			onDisk := filepath.Join("..", "frontend", "static", filepath.FromSlash(strings.TrimPrefix(asset, "/static/")))
			if _, err := os.Stat(onDisk); err != nil {
				// Not a skip: this test only means anything against a file that
				// is really there, and quietly dropping the case would leave the
				// guard in main.go unmeasured from this side.
				t.Fatalf("%s is not in the tree (%v), so this test cannot tell whether the "+
					"public static route still serves it -- point it at a real asset", asset, err)
			}

			req := httptest.NewRequest(http.MethodGet, asset, nil)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("the public asset %s was answered %d, want %d -- the uploads guard "+
					"is refusing more than uploads", asset, rec.Code, http.StatusOK)
			}
		})
	}
}

// TestCanonicalOriginEnvironmentIsolation verifies that canonical origin redirect
// is strictly applied in production and completely disabled in non-production environments.
func TestCanonicalOriginEnvironmentIsolation(t *testing.T) {
	cases := []struct {
		env     string
		baseURL string
		want    string
	}{
		{helpers.EnvProduction, "https://richsteveschool.com.ng", "https://richsteveschool.com.ng"},
		{helpers.EnvProduction, "https://richsteveschool.com.ng/", "https://richsteveschool.com.ng"},
		{helpers.EnvDevelopment, "http://localhost:8080", ""},
		{helpers.EnvTest, "http://localhost:8080", ""},
		{helpers.EnvStaging, "https://staging.richsteveschool.com.ng", ""},
		{"unknown", "https://richsteveschool.com.ng", ""},
		{"", "https://richsteveschool.com.ng", ""},
	}

	for _, c := range cases {
		t.Run("env_"+c.env, func(t *testing.T) {
			t.Setenv("APP_ENV", c.env)
			t.Setenv("APP_BASE_URL", c.baseURL)
			if got := canonicalOrigin(); got != c.want {
				t.Errorf("canonicalOrigin() with APP_ENV=%q, APP_BASE_URL=%q = %q, want %q", c.env, c.baseURL, got, c.want)
			}
		})
	}
}
