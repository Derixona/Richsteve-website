package handlers

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// frontendFiles walks the templates and scripts that ship to the browser.
func frontendFiles(t *testing.T, exts ...string) []string {
	t.Helper()
	var found []string
	for _, root := range []string{"../frontend/templates", "../frontend/static/js"} {
		err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			for _, ext := range exts {
				if strings.HasSuffix(path, ext) {
					found = append(found, path)
					return nil
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
	if len(found) == 0 {
		t.Fatalf("no frontend files found -- the test is looking in the wrong place")
	}
	return found
}

// blockComment matches /* ... */ and <!-- ... --> regions across lines.
var blockComment = regexp.MustCompile(`(?s)/\*.*?\*/|<!--.*?-->`)

// stripComments blanks out comment text so prose that merely mentions
// alert()/confirm() (like notify.js's own header, which explains what it
// replaces) is not mistaken for a call. Comment lines are replaced by empty
// lines so reported line numbers stay accurate.
func stripComments(source string) string {
	source = blockComment.ReplaceAllStringFunc(source, func(match string) string {
		return strings.Repeat("\n", strings.Count(match, "\n"))
	})
	lines := strings.Split(source, "\n")
	for i, line := range lines {
		if idx := strings.Index(line, "//"); idx >= 0 {
			lines[i] = line[:idx]
		}
	}
	return strings.Join(lines, "\n")
}

// TestNoBrowserDialogs enforces the house rule that user feedback goes through
// the shared notify.js helpers (showToast / openModal / confirmAction) rather
// than the browser's own alert() and confirm() dialogs, which block the page
// and cannot be styled.
func TestNoBrowserDialogs(t *testing.T) {
	// Deliberately matches window.alert / window.confirm too, but not
	// identifiers that merely end in those words (confirmAction, alertBanner).
	banned := regexp.MustCompile(`(^|[^.\w])(window\.)?(alert|confirm)\s*\(`)

	for _, path := range frontendFiles(t, ".html", ".js") {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for i, line := range strings.Split(stripComments(string(content)), "\n") {
			// confirmAction is the sanctioned replacement, not a violation.
			cleaned := strings.ReplaceAll(line, "confirmAction", "")
			if banned.MatchString(cleaned) {
				t.Errorf("%s:%d uses a browser dialog; use showToast/openModal/confirmAction instead:\n\t%s",
					path, i+1, strings.TrimSpace(line))
			}
		}
	}
}

// TestNoStockFaceAsPlaceholder guards the profile rule that an account with no
// uploaded picture shows the neutral placeholder, never a photograph of a real
// person. proprietor.jpg is a real portrait used on the public site; it must
// not be reused as anyone's default avatar.
func TestNoStockFaceAsPlaceholder(t *testing.T) {
	for _, path := range frontendFiles(t, ".html", ".js") {
		// The public pages may legitimately show the proprietor's portrait.
		if strings.Contains(filepath.ToSlash(path), "/templates/public/") {
			continue
		}
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if strings.Contains(string(content), "proprietor.jpg") {
			t.Errorf("%s uses proprietor.jpg as a profile image; use "+
				"/static/assets/img/default-avatar.svg as the placeholder instead", path)
		}
	}
}

// TestDefaultAvatarAssetExists makes sure the placeholder every profile card
// and print sheet falls back to is actually on disk -- a missing file would
// render as a broken-image icon on every account without a photo.
func TestDefaultAvatarAssetExists(t *testing.T) {
	path := filepath.Join("..", "frontend", "static", "assets", "img", "default-avatar.svg")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("default avatar asset missing: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("default avatar asset is empty")
	}
	if defaultAvatar != "/static/assets/img/default-avatar.svg" {
		t.Fatalf("defaultAvatar constant %q does not point at the asset on disk", defaultAvatar)
	}
}

// TestSetupPhotoRolesHaveAnAvatarRoute is the regression test for a gap where
// the first-login setup card offered "Upload Profile Picture" to parents while
// no /parent/avatar route existed: avatarEndpoint resolved to null and the
// upload button did nothing at all, with no error shown.
//
// Every role the setup card maps to an endpoint must have that endpoint
// registered in main.go, so adding a role to the card without wiring its
// backend route fails here instead of silently in the browser.
func TestSetupPhotoRolesHaveAnAvatarRoute(t *testing.T) {
	layout, err := os.ReadFile(filepath.Join("..", "frontend", "templates", "dashboard-layout.html"))
	if err != nil {
		t.Fatalf("read dashboard layout: %v", err)
	}
	routes, err := os.ReadFile(filepath.Join("..", "main.go"))
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}

	// Pull every "/x/avatar" the setup card can POST to out of the template.
	endpoints := regexp.MustCompile(`"(/[a-z-]+/avatar)"`).FindAllStringSubmatch(string(layout), -1)
	if len(endpoints) == 0 {
		t.Fatal("no avatar endpoints found in the setup card -- has the markup changed?")
	}
	for _, match := range endpoints {
		endpoint := match[1]
		if !strings.Contains(string(routes), `"`+endpoint+`"`) {
			t.Errorf("dashboard-layout.html uploads to %s but main.go registers no such route; "+
				"the upload silently fails for that role", endpoint)
		}
	}
}
