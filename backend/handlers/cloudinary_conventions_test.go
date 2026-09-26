package handlers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestBrowserNeverTalksToCloudinaryDirectly is the delivery-side counterpart to
// the wire test in services/cloudinary_service_test.go.
//
// That test proves a photograph is STORED as an authenticated asset. This one
// proves the browser is never given the means to fetch it directly.
//
// Delivery of an authenticated asset needs a SIGNED url, and that url is a
// bearer credential: it is valid until it expires and it works for whoever
// holds it, including anyone it is forwarded to, logged, or pasted into a
// screenshot. Cloudinary's own documentation is explicit that authenticated
// assets are not a substitute for authorization -- the signature proves the URL
// was minted by someone holding the API secret, not that the person clicking it
// is allowed to see the photograph.
//
// So the signature never leaves this process. handlers/avatars.go decides who
// may see a photograph and then streams the bytes through the application's own
// origin, which means every avatar in this application is fetched from a
// same-origin URL and the browser has no Cloudinary credential at all.
//
// That property is invisible in the Go source -- it is a property of what is
// absent from the templates and scripts -- so it is asserted here by absence.
// A template that grew a `res.cloudinary.com` src, or a script that learned to
// sign a URL client-side, would break it silently and look like a performance
// improvement.
func TestBrowserNeverTalksToCloudinaryDirectly(t *testing.T) {
	// The whole frontend is walked rather than the two directories
	// frontendFiles covers, because a Cloudinary reference is just as damaging
	// in a stylesheet (a background-image url()) as in a template.
	root := "../../frontend"
	var checked int

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".html", ".js", ".css":
		default:
			return nil
		}

		source, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		checked++

		// Matching the bare word catches every form at once: the CDN host
		// (res.cloudinary.com), the SDK, and the CLOUDINARY_* configuration
		// variable names. None of them belongs in anything that ships to a
		// browser, and naming any of them is how the direct path would start.
		lower := strings.ToLower(string(source))
		if idx := strings.Index(lower, "cloudinary"); idx >= 0 {
			t.Errorf("%s:%d mentions Cloudinary.\n"+
				"The browser must never hold a Cloudinary URL or credential: a "+
				"signed URL is a bearer credential that works for anyone it "+
				"reaches, and a public one would expose the photograph outright. "+
				"Avatars are served from this application's own origin by "+
				"handlers/avatars.go, which authorizes the caller first and then "+
				"streams the bytes.",
				path, 1+strings.Count(lower[:idx], "\n"))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	if checked == 0 {
		t.Fatalf("no .html/.js/.css files were found under %s -- this test is "+
			"looking in the wrong place and would pass vacuously", root)
	}
}
