package handlers

import (
	"html/template"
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
	for _, root := range []string{"../../frontend/templates", "../../frontend/static/js"} {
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

// storageRead matches a browser-storage read of an authentication value.
var storageRead = regexp.MustCompile(`localStorage\.getItem\(\s*["'](token|role)["']\s*\)`)

// TestAuthStorageReadsHaveASessionStorageFallback guards the invariant that
// makes the login page's "Keep me signed in" checkbox safe.
//
// That checkbox decides which store the token is written to: localStorage when
// ticked (survives closing the browser) and sessionStorage when not (discarded
// with the tab). The choice only works if every page that READS the token
// accepts either store. A page that reads localStorage alone does not merely
// lose the token after a restart -- it fails immediately for anyone who left
// the box unticked, because the value was never in localStorage to begin with.
//
// Twenty-six reads across ten templates had exactly that gap, which is why the
// checkbox had never been wired to anything. This test keeps it wired: each
// read must carry the "|| sessionStorage.getItem(...)" fallback on the same
// statement.
//
// It is deliberately a lint rather than a runtime test -- exercising it would
// need a browser, and the failure it prevents is a one-line omission that is
// invisible until someone untickes a checkbox.
func TestAuthStorageReadsHaveASessionStorageFallback(t *testing.T) {
	for _, path := range frontendFiles(t, ".html", ".js") {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}

		for i, line := range strings.Split(string(content), "\n") {
			if !storageRead.MatchString(line) {
				continue
			}
			if strings.Contains(line, "sessionStorage") {
				continue
			}
			t.Errorf("%s:%d reads the auth token from localStorage with no "+
				"sessionStorage fallback:\n\t%s\n"+
				"A user who leaves \"Keep me signed in\" unticked has their token in "+
				"sessionStorage only, so this read yields null and the request is "+
				"sent without a usable token.",
				path, i+1, strings.TrimSpace(line))
		}
	}
}

// TestTemplatesParse guards against shipping a template with a syntax error.
// html/template reports such an error at render time, which means a typo in a
// page's markup would otherwise surface only when someone opens that one page
// (and, in production, only as a generic "something went wrong" message).
// Parsing every template here turns that into a build-time failure instead.
//
// Parsing standalone is sufficient and is deliberately what this test does:
// parse errors are syntactic, and the per-page sets are assembled by render()
// at request time from these same files. Whether a template *executes* is
// covered separately by the page tests.
func TestTemplatesParse(t *testing.T) {
	for _, path := range frontendFiles(t, ".html") {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if _, err := template.New(filepath.Base(path)).Parse(string(content)); err != nil {
			t.Errorf("%s does not parse: %v", path, err)
		}
	}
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
//
// The expected path is DERIVED from the defaultAvatar constant rather than
// hard-coded, so swapping the placeholder cannot leave this test asserting a
// file the application no longer serves. What must hold either way is that
// whatever the app falls back to resolves to a real, non-empty file.
func TestDefaultAvatarAssetExists(t *testing.T) {
	const servedPrefix = "/static/assets/img/"

	if !strings.HasPrefix(defaultAvatar, servedPrefix) {
		t.Fatalf("defaultAvatar constant %q is not served from %s", defaultAvatar, servedPrefix)
	}
	filename := strings.TrimPrefix(defaultAvatar, servedPrefix)
	if filename == "" || strings.Contains(filename, "/") {
		t.Fatalf("defaultAvatar constant %q does not name a file directly under %s", defaultAvatar, servedPrefix)
	}

	path := filepath.Join(imgPrefixServedFrom(t), filename)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("default avatar asset missing at %s (served for %s): %v", path, defaultAvatar, err)
	}
	if info.Size() == 0 {
		t.Fatalf("default avatar asset %s is empty", path)
	}
}

// imgPrefixServedFrom works out which directory on disk answers requests for
// /static/assets/img/.
//
// This matters more than it looks. main.go registers that prefix against a
// DIFFERENT directory from the general /static/ handler, and because gorilla
// mux matches routes in registration order, the more specific prefix always
// wins. A file that exists under frontend/static/assets/img/ but not under
// the directory named here is therefore not merely served from the wrong
// place -- it is unreachable, because the request never falls through to the
// second route. Reading the directory out of main.go means these tests follow
// the route wherever it points, rather than hard-coding an answer that can
// drift out of date.
func imgPrefixServedFrom(t *testing.T) string {
	t.Helper()

	source, err := os.ReadFile(filepath.Join("..", "main.go"))
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}

	// The registration can be written inline or split across several lines, and
	// the directory can be a literal or a local variable declared above it --
	// main.go now names the two static roots (imgDir, staticDir) so both routes
	// read the same way and cannot drift apart. Both shapes are resolved here
	// rather than pinning one spelling, so tidying the route wiring does not
	// force an edit to this test.
	//
	// The window is bounded so the scan cannot run past this route and pick up
	// the general /static/ handler's directory instead.
	const windowSize = 300
	start := strings.Index(string(source), `PathPrefix("/static/assets/img/")`)
	if start < 0 {
		t.Fatalf("could not find the /static/assets/img/ route in main.go -- has the wiring changed?")
	}
	window := string(source)[start:]
	if len(window) > windowSize {
		window = window[:windowSize]
	}

	// Shape 1: http.Dir("../img/")
	servedDir := ""
	if literal := regexp.MustCompile(`http\.Dir\("([^"]+)"\)`).FindStringSubmatch(window); literal != nil {
		servedDir = literal[1]
	}

	// Shape 2: http.Dir(imgDir), with imgDir declared elsewhere in main.go.
	if servedDir == "" {
		identifier := regexp.MustCompile(`http\.Dir\(([A-Za-z_][A-Za-z0-9_]*)\)`).FindStringSubmatch(window)
		if identifier == nil {
			t.Fatalf("could not find the /static/assets/img/ route in main.go -- has the wiring changed?")
		}
		// Anchored to a declaration at the start of a line so a mention of the
		// same name inside a string or a call cannot be mistaken for it.
		declaration := regexp.MustCompile(
			`(?m)^\s*` + regexp.QuoteMeta(identifier[1]) + `\s*:=\s*"([^"]+)"`,
		).FindStringSubmatch(string(source))
		if declaration == nil {
			t.Fatalf("/static/assets/img/ is served from the variable %q, but main.go has no "+
				"`%s := \"...\"` declaration to resolve it to a directory", identifier[1], identifier[1])
		}
		servedDir = declaration[1]
	}

	// main.go's paths are relative to the server's working directory
	// (school-backend/); this test binary runs in handlers/, one level down.
	dir := filepath.Join("..", servedDir)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("/static/assets/img/ is served from %q (= %s from this test's working directory), "+
			"which is not a directory; every image under that prefix would 404", servedDir, dir)
	}
	return dir
}

// TestStaticImageReferencesResolve is the regression test for a bug where
// /static/assets/img/default-avatar.svg -- the fallback baked into eleven
// templates and notify.js -- lived in a directory the /static/assets/img/
// route does not serve. Every profile card, class list and printed result
// sheet without a photo therefore rendered a broken-image icon.
//
// It asserts the general rule rather than that one file: every image the
// browser is told to load from /static/assets/img/ must exist in the
// directory that prefix is actually served from.
func TestStaticImageReferencesResolve(t *testing.T) {
	servedFrom := imgPrefixServedFrom(t)

	// Deliberately only matches a literal filename directly after the prefix,
	// so a dynamically built URL (an uploaded avatar, say) is not mistaken for
	// a shipped static asset.
	reference := regexp.MustCompile(`/static/assets/img/([A-Za-z0-9._-]+)`)

	seen := map[string]string{} // filename -> first file that references it
	for _, path := range frontendFiles(t, ".html", ".js") {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for _, match := range reference.FindAllStringSubmatch(string(content), -1) {
			if _, ok := seen[match[1]]; !ok {
				seen[match[1]] = path
			}
		}
	}
	if len(seen) == 0 {
		t.Fatal("no /static/assets/img/ references found -- has the markup changed?")
	}

	for filename, firstSeen := range seen {
		info, err := os.Stat(filepath.Join(servedFrom, filename))
		if err != nil {
			t.Errorf("%s references /static/assets/img/%s but it is not in %s, the directory that "+
				"prefix is served from -- the browser gets a 404", firstSeen, filename, servedFrom)
			continue
		}
		if info.Size() == 0 {
			t.Errorf("/static/assets/img/%s (first referenced by %s) is empty", filename, firstSeen)
		}
	}
}

// TestAdminRegistrationPanelIsTeacherAndParentOnly encodes the split between
// the two ways an account can be created:
//
//	PUBLIC  -- students register themselves at /register
//	ADMIN   -- the Registration panel creates teachers and parents only
//
// A student reappearing in the admin panel would mean two student-intake paths
// that can drift apart, which is exactly what the split is meant to prevent.
func TestAdminRegistrationPanelIsTeacherAndParentOnly(t *testing.T) {
	panel, err := os.ReadFile(filepath.Join("..", "..", "frontend", "templates", "admin", "registration.html"))
	if err != nil {
		t.Fatalf("read admin registration panel: %v", err)
	}
	panelSource := string(panel)

	if !strings.Contains(panelSource, `value="teacher"`) || !strings.Contains(panelSource, `value="parent"`) {
		t.Error("admin registration panel no longer offers the teacher and parent categories")
	}
	if strings.Contains(panelSource, `value="student"`) {
		t.Error("admin registration panel offers a Student category again; students must " +
			"self-register at /register so there is one intake path, not two")
	}
	if strings.Contains(panelSource, "/student/register") {
		t.Error("admin registration panel posts to /student/register; that endpoint belongs to " +
			"the admin-staff add-student page, not this panel")
	}

	// The endpoint must stay alive regardless: the admin-staff page still uses
	// it, and the public form is a separate handler on its own route.
	staffPage, err := os.ReadFile(filepath.Join("..", "..", "frontend", "templates", "admin-staff", "add-student.html"))
	if err != nil {
		t.Fatalf("read admin-staff add-student page: %v", err)
	}
	if !strings.Contains(string(staffPage), "/student/register") {
		t.Error("admin-staff add-student page no longer posts to /student/register -- if that " +
			"endpoint really is unused, remove it from main.go deliberately rather than by drift")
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
	layout, err := os.ReadFile(filepath.Join("..", "..", "frontend", "templates", "dashboard-layout.html"))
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

// TestPublicHomeLayoutIsNotPinnedInline is the regression test for a responsive
// bug that reading the stylesheet could never have revealed.
//
// The proprietor/about section is a two-column grid on desktop and is meant to
// become a single column on a phone. page.css has carried that collapse at
// @media (max-width: 900px) the whole time, and it never once applied: the same
// grid-template-columns was ALSO written as a style attribute on the element in
// home.html, and an inline declaration outranks every stylesheet rule short of
// !important. The breakpoint was dead code for the one element it named.
//
// At 375px that left the portrait and the welcome address side by side at
// roughly 155px per column, with .about-img's height:100% stretching the
// photograph into a cropped vertical strip.
//
// The rule asserted here is deliberately general rather than about that one
// section: a layout property a media query has to be able to change cannot live
// in a style attribute, wherever on the page it appears.
func TestPublicHomeLayoutIsNotPinnedInline(t *testing.T) {
	path := filepath.Join("..", "..", "frontend", "templates", "public", "home.html")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	// The properties the home page's phone breakpoints exist to change.
	layoutProperties := []string{"grid-template-columns", "flex-direction", "display"}

	inline := regexp.MustCompile(`style\s*=\s*"([^"]*)"`)
	for _, match := range inline.FindAllStringSubmatch(string(source), -1) {
		for _, property := range layoutProperties {
			if strings.Contains(match[1], property) {
				t.Errorf("%s pins %q in a style attribute:\n\tstyle=%q\n"+
					"An inline declaration outranks every stylesheet rule, so the media "+
					"query meant to change this property at phone width can never apply. "+
					"Move it into the stylesheet beside the rule it belongs to.",
					path, property, match[1])
			}
		}
	}
}

// TestPublicHomeHeroHeadingIsSizedForPhones covers the page's one genuine
// horizontal overflow.
//
// .hero-text h1 is clamp(2.5rem, 4vw, 4rem). The 4vw middle term only reaches
// the 2.5rem floor at a 1000px viewport, so every phone got the floor: 40px.
// At 40px the unbreakable word "Comprehensive" is about 330px wide, while the
// hero's 24px side padding plus .container's 32px gutter leave only 295px of a
// 375px viewport -- so the headline ran through the gutters, and was clipped
// outright below about 330px.
//
// The fix sizes the heading from the viewport at phone width. This asserts only
// that such a rule EXISTS, and that it is viewport-relative rather than another
// fixed size: pinning the exact numbers here would make a later tuning pass
// fail for no reason, while the absence of the rule is exactly the bug.
func TestPublicHomeHeroHeadingIsSizedForPhones(t *testing.T) {
	const phoneTier = "@media (max-width: 480px)"

	source, err := os.ReadFile(filepath.Join("..", "..", "frontend", "static", "assets", "css", "media.css"))
	if err != nil {
		t.Fatalf("read media.css: %v", err)
	}

	start := strings.Index(string(source), phoneTier)
	if start < 0 {
		t.Fatalf("media.css has no %s tier, so the hero heading falls back to the "+
			"40px floor that overflows every phone viewport", phoneTier)
	}

	tier := string(source)[start:]
	rule := regexp.MustCompile(`(?s)\.hero-text h1\s*\{([^}]*)\}`).FindStringSubmatch(tier)
	if rule == nil {
		t.Fatalf("the %s tier of media.css does not size .hero-text h1, so the heading "+
			"keeps the base rule's 40px floor and overflows the hero at 320-410px", phoneTier)
	}
	if !strings.Contains(rule[1], "vw") {
		t.Errorf(".hero-text h1 is sized with %q at phone width, which is another fixed "+
			"size rather than one that tracks the viewport -- the overflow this tier "+
			"exists to remove will come back at the narrowest phones", strings.TrimSpace(rule[1]))
	}
}
