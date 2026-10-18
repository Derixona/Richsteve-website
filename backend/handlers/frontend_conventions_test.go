package handlers

import (
	"bytes"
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
		t.Error("admin registration panel posts to /student/register, which no longer exists")
	}

	// THE OBSOLETE ENDPOINT MUST STAY GONE, and this is the guard against it
	// creeping back. /student/register was the admin/staff manual-add-student
	// endpoint and its page; both were removed deliberately, because it created
	// an immediately-active account with an office-chosen password while the
	// public form creates a 'pending' one that the office must approve. Two
	// intake paths with different guarantees is the thing being prevented, so
	// the absence is asserted positively here rather than left to drift.
	//
	// The check used to run the other way -- it read add-student.html and
	// FAILED if that page stopped posting to the endpoint, with a message
	// inviting exactly this removal once the endpoint was genuinely unused. It
	// now fails if either half comes back without the other, which is what a
	// half-finished revert looks like.
	if _, err := os.Stat(filepath.Join("..", "..", "frontend", "templates", "admin-staff", "add-student.html")); err == nil {
		t.Error("the admin-staff add-student page is back; student accounts are created by the " +
			"public form at /register and approved by the office, and there is no second intake path")
	}

	routes, err := os.ReadFile(filepath.Join("..", "main.go"))
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	// Comments are stripped before the search, because main.go deliberately
	// NAMES the retired route in the note explaining why it went. Searching the
	// raw source would fail on that explanation, which would push the next
	// person to delete the explanation rather than keep the guarantee.
	// stripComments is the same helper the ALERT_/CONFIRM_ checks above use.
	if strings.Contains(stripComments(string(routes)), "/student/register") {
		t.Error("main.go registers /student/register again; the manual add-student workflow was " +
			"retired in favour of the public form plus office approval")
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

// ---------------------------------------------------------------------------
// The Paystack checkout, as the browser sees it
// ---------------------------------------------------------------------------

// studentPaymentPage is the page whose "Pay Now" button was the visible half of
// the payment defect. payment_initialize_test.go covers the server half.
var studentPaymentPage = filepath.Join("..", "..", "frontend", "templates", "student", "payment.html")

// paystackSecretMarkers are the strings that must never appear in anything the
// browser can fetch. The env var name is included alongside the key prefixes so
// that a template printing the variable -- or a script reading it out of a
// spilled config -- is caught even when no key value is present in the file.
var paystackSecretMarkers = []string{"PAYSTACK_SECRET_KEY", "sk_test_", "sk_live_"}

// assertNoPaystackSecret fails if content carries the Paystack secret key or
// anything shaped like it.
//
// The public key is deliberately not searched for: it is designed to be
// published, and the initialize response returns it on purpose.
func assertNoPaystackSecret(t *testing.T, path, content string) {
	t.Helper()
	for _, marker := range paystackSecretMarkers {
		if strings.Contains(content, marker) {
			t.Errorf("%s contains %q.\n"+
				"The Paystack secret key authorizes charges and reads transactions; it is "+
				"server-side only and must never reach HTML, JavaScript, browser storage, "+
				"an API response, a template or a log.", path, marker)
		}
	}
}

// TestPaymentPageOpensTheServerTransactionInPopupV2 is the client half of the
// payment regression.
//
// The page has now been through both failure modes of this integration, and
// what they had in common is what this test is written against: more than one
// Paystack transaction for a single click.
//
//   - It first used InlineJS V1 (PaystackPop.setup) against the reference the
//     SERVER had already initialized. Paystack refuses a reference it has
//     already been given -- "Duplicate Transaction Reference" -- so the
//     checkout never opened and Pay Now appeared to do nothing.
//   - It then followed the hosted checkout URL. That worked, but navigated the
//     student out of the portal.
//
// It now uses Popup V2's resumeTransaction, which opens the ONE transaction the
// server created. The assertions below are what hold it at one transaction: the
// V2 script and only V2, resumeTransaction and never newTransaction, no V1
// entry point, and the reference reaching the server rather than being believed
// here.
func TestPaymentPageOpensTheServerTransactionInPopupV2(t *testing.T) {
	source, err := os.ReadFile(studentPaymentPage)
	if err != nil {
		t.Fatalf("read the student payment page: %v", err)
	}
	code := stripComments(string(source))

	// Popup V2, and specifically V2.
	//
	// This one is checked against the RAW source, not the stripped copy, and
	// that is not an oversight: stripComments cuts every line at the first "//",
	// so "https://js.paystack.co/v2/inline.js" reaches an assertion as "https:".
	// Any URL check through it passes or fails for the wrong reason. The whole
	// tag is matched, so a URL merely mentioned in prose cannot satisfy it.
	if !strings.Contains(string(source), `<script src="https://js.paystack.co/v2/inline.js"></script>`) {
		t.Error("student/payment.html does not load Paystack Popup V2 " +
			"(<script src=\"https://js.paystack.co/v2/inline.js\"></script>), so the " +
			"checkout cannot open at all")
	}
	for _, banned := range []string{"v1/inline.js", "PaystackPop.setup", "openIframe"} {
		if strings.Contains(code, banned) {
			t.Errorf("student/payment.html uses %q, which is the superseded V1 flow: it "+
				"initializes a second transaction against a reference the server has "+
				"already used, which is what Paystack rejects as a duplicate", banned)
		}
	}

	// The server's transaction, resumed -- not a second one created here.
	//
	// newTransaction would price a transaction from this page, which is both a
	// second charge and an amount the browser gets to choose; and its reference
	// would exist only at Paystack, so the webhook would find no payment row of
	// ours to record it against and the student's balance would never move.
	if !strings.Contains(code, "resumeTransaction(") {
		t.Error("student/payment.html does not resume the server's transaction with " +
			"resumeTransaction(...), so the popup would have to create a transaction of " +
			"its own and nothing would be recorded against this school's payment rows")
	}
	if strings.Contains(code, "newTransaction(") {
		t.Error("student/payment.html calls newTransaction, which creates a SECOND Paystack " +
			"transaction for one click and takes the amount from the browser")
	}

	if !strings.Contains(code, "/payment/initialize") {
		t.Error("student/payment.html no longer calls /payment/initialize, so nothing " +
			"creates the transaction the student is being asked to pay")
	}

	// onSuccess is a hint, not evidence: the reference it yields has to reach
	// the server, which re-verifies it with Paystack before recording anything.
	if !strings.Contains(code, "/payment/verify") {
		t.Error("student/payment.html never sends the reference to /payment/verify, so a " +
			"payment Paystack accepted would never be recorded against the student")
	}

	// The popup opens on the access code the server was issued.
	if !strings.Contains(code, "attempt.access_code") {
		t.Error("student/payment.html does not open the popup with the access code the " +
			"server returned, so there is no server transaction for it to resume")
	}

	assertNoPaystackSecret(t, studentPaymentPage, string(source))
}

// TestNoFrontendFileCarriesThePaystackSecret sweeps everything under frontend/
// rather than the payment page alone, because the leak this guards against need
// not happen on the page that spends the key: a debug script, a source map or a
// stray config committed beside the templates would expose it just as
// effectively.
//
// Files are read as raw bytes with no comment stripping, since a key written
// into a comment is served to the browser exactly like any other text.
func TestNoFrontendFileCarriesThePaystackSecret(t *testing.T) {
	root := filepath.Join("..", "..", "frontend")

	scanned := 0
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		// Everything the browser fetches is markup, script, style or an image.
		// The cap keeps a large binary from being read for nothing; the markers
		// are ASCII, so a binary asset could not carry one and still be an asset.
		if info.Size() > 2<<20 {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		scanned++
		assertNoPaystackSecret(t, path, string(content))
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	if scanned == 0 {
		t.Fatal("no frontend files were scanned -- the test is looking in the wrong place")
	}
}

// ---------------------------------------------------------------------------
// Registration: no subject, and a photograph the admin dashboard actually asks for
// ---------------------------------------------------------------------------

// TestAdminRegistrationPanelHasNoSubjectField is the markup half of the teacher
// registration correction; teacher_registration_test.go covers the handler half.
//
// The panel used to require a subject, which asserted a one-teacher-one-subject
// relationship the data model does not have. A teacher's subjects are the
// (class, subject) rows in teacher_assignments, assigned later from the Teachers
// page once the timetable exists -- so the office could not register a teacher
// before deciding what they would teach.
//
// "Subject Teacher" is still an employee_role option and appears below, so the
// assertions name the field rather than searching the file for the word.
func TestAdminRegistrationPanelHasNoSubjectField(t *testing.T) {
	path := filepath.Join("..", "..", "frontend", "templates", "admin", "registration.html")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the admin registration panel: %v", err)
	}
	panel := string(source)

	// Without this the assertions below would pass on a page that had been
	// reduced to nothing, or repointed at another endpoint.
	teacherBranch := `endpoint = "/teacher/register";`
	if !strings.Contains(panel, teacherBranch) {
		t.Fatalf("the admin registration panel no longer posts to /teacher/register -- " +
			"has the panel been restructured?")
	}

	for _, field := range []string{`name="subject"`, `id="subject"`, `id="teacher-subject"`} {
		if strings.Contains(panel, field) {
			t.Errorf("the admin registration panel still has a %s input:\n\t%s\n"+
				"Registering a teacher must not demand a subject. A teacher's subjects are "+
				"assigned afterwards from the Teachers page, and one teacher may teach any "+
				"number of them.", field, field)
		}
	}

	// An input removed from the markup but still sent by the form would keep the
	// handler's optional field populated from nowhere, so the payload is checked
	// too rather than only the visible field.
	start := strings.Index(panel, teacherBranch)
	end := strings.Index(panel[start:], `} else if (category === "parent")`)
	if end < 0 {
		t.Fatalf("could not find the end of the teacher branch of the registration form " +
			"-- has the payload been restructured?")
	}
	if sent := panel[start : start+end]; strings.Contains(sent, "subject") {
		t.Errorf("the teacher branch of the registration form still sends a subject:\n%s", sent)
	}
}

// TestAdminDashboardShowsEachTeachersPhotograph is the regression for the avatar
// that never appeared.
//
// A teacher could upload a picture from their own settings page and it would
// never show on the admin dashboard, which rendered an empty
// <div class="attendance-avatar"></div> -- a plain gradient circle -- no matter
// what had been uploaded. The photograph was stored correctly the whole time;
// this one page never asked for it.
//
// Both halves are asserted, because either alone would leave the page broken: a
// template that renders .AvatarPath is blank unless the handler selects the
// column, and a handler that selects it changes nothing until the template uses
// it. The picture is reached through /static/uploads/, the application's own
// route, which resolves the stored path to its owner and checks the viewer's
// permission before serving a byte -- so there is deliberately no direct
// object-store URL anywhere in the page.
func TestAdminDashboardShowsEachTeachersPhotograph(t *testing.T) {
	templatePath := filepath.Join("..", "..", "frontend", "templates", "admin", "dashboard.html")
	source, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatalf("read the admin dashboard: %v", err)
	}
	dashboard := string(source)

	if !strings.Contains(dashboard, `class="attendance-avatar"`) {
		t.Fatalf("the admin dashboard has no attendance-avatar element -- has the teacher " +
			"roster been restructured?")
	}
	if !strings.Contains(dashboard, "{{ .AvatarPath }}") {
		t.Error("the admin dashboard never renders .AvatarPath, so no teacher's photograph " +
			"can appear there however it was uploaded")
	}
	if !strings.Contains(dashboard, defaultAvatar) {
		t.Errorf("the admin dashboard does not fall back to %s, so a teacher without a "+
			"photograph renders a broken image", defaultAvatar)
	}
	// A direct store URL would bypass the permission check the avatar route
	// performs, and authenticated Cloudinary assets are not publicly readable.
	if strings.Contains(dashboard, "res.cloudinary.com") {
		t.Error("the admin dashboard points at Cloudinary directly; the stored path must " +
			"be served through /static/uploads/, which authorizes the viewer first")
	}

	// The handler half: the roster row has to carry the column, or the template
	// renders the fallback for every teacher and the picture looks unchanged.
	handler := functionSource(t, "func (h *PageHandler) AdminDashboard(",
		"the admin dashboard is expected to list teachers and their photographs")
	if !strings.Contains(handler, "COALESCE(avatar_path, '')") {
		t.Error("the admin dashboard's teacher query does not select COALESCE(avatar_path, ''), " +
			"so .AvatarPath is empty for every teacher and the page shows the placeholder " +
			"even for teachers who have uploaded a picture")
	}
	if !strings.Contains(handler, "&teacher.AvatarPath") {
		t.Error("the admin dashboard's teacher query does not scan into AvatarPath, so the " +
			"selected column never reaches the template")
	}
}

// The score-entry sheet must label itself with the session the SERVER resolved.
//
// A teacher is pinned to the school's active academic session: the backend
// discards whatever session_id the page sends (effectiveResultSession,
// handlers/result.go) and writes the mark under the active session. The sheet's
// context label used to be built from the session dropdown instead, so a
// dropdown left on another year labelled the sheet with a year whose marks were
// not on it -- and the teacher's marks appeared to vanish on reload, because
// they had been saved under a session the page never named.
//
// The endpoint returns the resolved session and term in its response, so the
// page has what it needs to say which year it is showing. This checks that it
// uses it.
func TestScoreEntrySheetLabelsItselfWithTheSessionItIsShowing(t *testing.T) {
	templatePath := filepath.Join("..", "..", "frontend", "templates", "teacher", "score-entry.html")
	source, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatalf("read the teacher score-entry page: %v", err)
	}
	page := string(source)

	// The label is the only place the page states which session the marks below
	// belong to. If it is gone the rest of this test is meaningless.
	if !strings.Contains(page, "contextLabel.textContent") {
		t.Fatalf("the score-entry page no longer sets contextLabel, so it no longer tells the " +
			"teacher which session the sheet belongs to -- has the sheet been restructured?")
	}

	// The resolved values have to be preferred over the dropdowns. Both branches
	// are required: a page that read data.session but fell back to the dropdown
	// for the term would still mislabel half the context.
	if !strings.Contains(page, "data.session ||") {
		t.Error("the score-entry label does not prefer the session the server resolved " +
			"(data.session), so it can name a year whose marks are not on the sheet")
	}
	if !strings.Contains(page, "data.term ||") {
		t.Error("the score-entry label does not prefer the term the server resolved " +
			"(data.term), so it can name a term whose marks are not on the sheet")
	}
}

// The Grade cell must stay a table cell.
//
// A <td> given any display other than table-cell leaves the table's layout: it
// stops being sized and aligned with the CA, Exam, Total and Remark cells beside
// it, and the row's background rules stop reaching it -- `.result-table tbody
// tr:nth-child(even) td` outranks a two-class selector on the cell, so the badge
// held its own grey on odd rows and lost it to the stripe on even ones. The
// grade is a value computed from the two scores either side of it, so it has to
// sit in the row like they do.
//
// The badge therefore belongs on a span inside the cell, which is what these
// assertions pin: no rule targeting the cell may set a display, the badge rule
// must exist, the template must render the span, and the live update must write
// to the span rather than replacing it with a text node.
func TestScoreEntryGradeCellStaysATableCell(t *testing.T) {
	cssPath := filepath.Join("..", "..", "frontend", "static", "assets", "css", "dashboard.css")
	source, err := os.ReadFile(cssPath)
	if err != nil {
		t.Fatalf("read the dashboard stylesheet: %v", err)
	}
	// Comments are stripped first: they sit between rules, so a stray brace or
	// the word "display" inside one would otherwise be read as part of a rule.
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(source), "")

	rule := regexp.MustCompile(`(?s)([^{}]+)\{([^{}]*)\}`)
	sawGradeCell := false
	sawBadge := false
	sawBadgeDisplay := false

	for _, match := range rule.FindAllStringSubmatch(css, -1) {
		selector := strings.TrimSpace(match[1])
		body := match[2]

		// An at-rule's prelude is not a selector; its inner rules are matched on
		// their own, so it is skipped rather than misread.
		if strings.HasPrefix(selector, "@") {
			continue
		}

		switch {
		case strings.Contains(selector, ".result-live-grade"):
			sawGradeCell = true
			if strings.Contains(body, "display:") {
				t.Errorf("a rule targeting the grade CELL sets a display:\n"+
					"  %s { %s }\n\n"+
					"That takes the <td> out of the table's layout, so the grade stops lining up "+
					"with the CA, Exam, Total and Remark cells and the row's background rules "+
					"stop reaching it. Put the badge on the inner .result-grade-badge span and "+
					"leave the cell a cell.", selector, strings.TrimSpace(body))
			}
		case strings.Contains(selector, ".result-grade-badge"):
			sawBadge = true
			// Only the base rule needs a display; a modifier such as :empty is
			// allowed to carry nothing but the property it overrides.
			if strings.Contains(body, "display:") {
				sawBadgeDisplay = true
			}
		}
	}

	if !sawGradeCell {
		t.Fatal("no stylesheet rule targets .result-live-grade, so the grade cell is unstyled " +
			"and this test would pass vacuously")
	}
	if !sawBadge {
		t.Fatal("no stylesheet rule targets .result-grade-badge, so the badge has no styling " +
			"at all")
	}
	if !sawBadgeDisplay {
		t.Error("no rule targeting .result-grade-badge sets a display, so the badge cannot " +
			"centre its text inside its own box")
	}

	templatePath := filepath.Join("..", "..", "frontend", "templates", "teacher", "score-entry.html")
	pageSource, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatalf("read the score-entry page: %v", err)
	}
	page := string(pageSource)

	// The cell must render the span, on the same line as the cell itself.
	cellLine := ""
	for _, line := range strings.Split(page, "\n") {
		if strings.Contains(line, `class="result-live-grade"`) {
			cellLine = line
			break
		}
	}
	if cellLine == "" {
		t.Fatal("the score-entry page has no grade cell, so this test would pass vacuously")
	}
	if !strings.Contains(cellLine, `class="result-grade-badge"`) {
		t.Error("the grade cell does not render a .result-grade-badge span, so the badge " +
			"styling has nothing to apply to and the cell is styled directly")
	}
	if !strings.Contains(cellLine, "<span") {
		t.Error("the grade cell contains no <span>, so the badge cannot be styled separately " +
			"from the cell")
	}

	// And the live update has to write INTO the span. Writing to the cell would
	// replace the span with a plain text node, and the badge would disappear the
	// moment a score was typed.
	if !strings.Contains(page, ".result-live-grade .result-grade-badge") {
		t.Error("the live grade update does not target .result-live-grade .result-grade-badge, " +
			"so typing a score replaces the badge with a text node and the grade loses its " +
			"styling")
	}
}

// TestPayNowButtonIsWiredToTheFunctionThatStartsThePayment.
//
// The button is assembled as a string and wired through an inline onclick, so
// nothing in Go -- and nothing in the browser's own parsing -- connects the two
// halves of the action. If the attribute named a function the page never
// defines, or named it with different capitalisation, the click would do
// precisely nothing: no request, no error, no navigation. That is the same
// symptom this page has already produced twice for two unrelated reasons, and
// it is the one cause of it that leaves no trace anywhere to debug from.
//
// So the wiring itself is asserted: the button calls the handler, and the page
// defines the handler before the fee table that carries the button is built.
func TestPayNowButtonIsWiredToTheFunctionThatStartsThePayment(t *testing.T) {
	source, err := os.ReadFile(studentPaymentPage)
	if err != nil {
		t.Fatalf("read the student payment page: %v", err)
	}
	code := stripComments(string(source))

	const handlerName = "window.__payFee"

	defined := strings.Index(code, handlerName+" = async function")
	if defined < 0 {
		t.Fatalf("student/payment.html no longer defines %s, so the button it renders "+
			"has nothing to call and Pay Now does nothing at all", handlerName)
	}

	called := strings.Index(code, "onclick='"+handlerName+"(")
	if called < 0 {
		t.Errorf("student/payment.html no longer wires its Pay Now button to %s by name. "+
			"The button renders and the handler exists, but no click reaches it", handlerName)
	}

	// The fee type is what the server needs to price the payment, and it has to
	// reach the handler as a quoted VALUE -- a bare property name would send the
	// string "undefined" -- through jsArg, which is what makes it survive both
	// the HTML attribute and the JavaScript parser. See
	// TestPayNowOnclickIsACompleteJavaScriptExpression for why that matters.
	if !strings.Contains(code, "jsArg(fee.fee_type)") {
		t.Errorf("student/payment.html no longer passes the fee type through jsArg to %s, "+
			"so the click cannot safely say which fee it is for", "window.__payFee")
	}

	// The handler must be defined before loadFees() runs, because loadFees is
	// what writes the button into the page. A handler defined after it would
	// still be a global by the time a human clicked -- but asserting the order
	// costs nothing and catches a reordering that moved the definition into a
	// branch the fee table is not built on.
	built := strings.LastIndex(code, "loadFees();")
	if built >= 0 && defined > built {
		t.Errorf("student/payment.html defines %s after the call that builds the fee "+
			"table, so the button it renders is wired to nothing at the moment it "+
			"is written into the page", handlerName)
	}
}

// TestPayNowOnclickIsACompleteJavaScriptExpression is the regression for the
// bug that made Pay Now do nothing, and it is worth stating the mechanism
// exactly, because the symptom pointed at the wrong thing entirely.
//
// The button was assembled as a string:
//
//	onclick="window.__payFee(" + JSON.stringify(fee_type) + ")"
//
// A DOUBLE-quoted HTML attribute whose argument is a DOUBLE-quoted JSON string.
// An HTML parser ends an attribute value at the next matching quote, so it read
// the handler as the bare text `window.__payFee(` and treated the rest as stray
// markup. What the DOM held was:
//
//	onclick="window.__payFee("
//
// which is not a call but an unterminated one. Chrome reported "Uncaught
// SyntaxError: Unexpected end of input" on the page and the click did nothing.
//
// THE REASON THIS TOOK SO LONG TO FIND. Everything the error message invites you
// to check was healthy. typeof PaystackPop was "function",
// typeof window.__payFee was "function", resumeTransaction existed, and the
// button was present. The handler was complete and correct; it was never
// invoked, because the attribute carrying it was truncated by the HTML parser
// before JavaScript ever saw it. So this test asserts the two things that were
// actually wrong and that no amount of console inspection would reveal: which
// quote delimits the attribute, and which characters the argument is escaped
// for.
//
// This is verified against a real HTML parser and a real JS parser (node) for
// the shaped cases below, not merely reasoned about.
func TestPayNowOnclickIsACompleteJavaScriptExpression(t *testing.T) {
	source, err := os.ReadFile(studentPaymentPage)
	if err != nil {
		t.Fatalf("read the student payment page: %v", err)
	}
	code := stripComments(string(source))

	// The malformed form itself. This exact substring is what the browser
	// received, and its presence means the attribute is double-quoted while the
	// argument it contains is too.
	if strings.Contains(code, `onclick="window.__payFee(`) {
		t.Errorf("student/payment.html builds the Pay Now attribute as a DOUBLE-quoted " +
			"HTML attribute holding a DOUBLE-quoted JavaScript argument. The HTML parser " +
			"ends the attribute at the first quote of the argument, so the handler the " +
			"browser holds is the unterminated text `window.__payFee(` -- a SyntaxError, " +
			"and a Pay Now button that does nothing.")
	}

	// The particular argument this was lost to. JSON.stringify escapes what
	// matters inside JavaScript source and nothing that matters inside an HTML
	// attribute: an apostrophe in a fee type passes straight through and ends a
	// single-quoted attribute early. It must therefore not be spliced in raw.
	if strings.Contains(code, "+ JSON.stringify(fee.fee_type) +") {
		t.Errorf("student/payment.html splices JSON.stringify(fee.fee_type) directly into " +
			"the onclick attribute. JSON.stringify does not escape ' or &, either of which " +
			"would break out of the attribute -- one fee type named \"Teacher's Levy\" is " +
			"enough. Use jsArg, which escapes both.")
	}

	// The corrected form: a single-quoted attribute, so the double-quoted JSON
	// argument cannot terminate it.
	if !strings.Contains(code, "onclick='window.__payFee(") {
		t.Errorf("student/payment.html does not build the Pay Now attribute with a " +
			"SINGLE-quoted onclick, which is what keeps a double-quoted JavaScript " +
			"argument from ending it early")
	}

	// ...and the escaping that makes that safe for any fee type.
	if !strings.Contains(code, "jsArg(fee.fee_type)") {
		t.Errorf("student/payment.html does not escape the fee type for the attribute " +
			"context it is written into")
	}

	// jsArg must escape BOTH characters that end an attribute value early. & is
	// escaped first, because escaping ' first would leave the apostrophe's own
	// ampersand to be double-escaped into &#amp;#39;.
	jsArgStart := strings.Index(code, "function jsArg(")
	if jsArgStart < 0 {
		t.Fatalf("student/payment.html no longer defines jsArg, so nothing escapes the " +
			"fee type before it is written into the onclick attribute")
	}
	jsArgBody := code[jsArgStart:]
	if end := strings.Index(jsArgBody, "\n    }"); end > 0 {
		jsArgBody = jsArgBody[:end]
	}
	for _, escape := range []string{`replace(/&/g, "&amp;")`, `replace(/'/g, "&#39;")`} {
		if !strings.Contains(jsArgBody, escape) {
			t.Errorf("jsArg does not contain %s, so a fee type containing that character "+
				"would end the onclick attribute early and produce exactly the "+
				"SyntaxError this test guards against:\n%s", escape, jsArgBody)
		}
	}
	if strings.Index(jsArgBody, `replace(/&/g,`) > strings.Index(jsArgBody, `replace(/'/g,`) {
		t.Errorf("jsArg escapes the apostrophe before the ampersand, which double-escapes "+
			"the apostrophe's entity into &#amp;#39; and sends the literal text "+
			"\"&#39;\" as part of the fee type:\n%s", jsArgBody)
	}
}

// dashboardPageTemplates returns the templates that render inside the shared
// dashboard shell -- everything that defines a "content" block for
// dashboard-layout.html. The public pages are not in this set: they use
// layout.html and are checked separately.
func dashboardPageTemplates(t *testing.T) []string {
	t.Helper()
	var found []string
	for _, dir := range []string{"admin", "admin-staff", "parent", "student", "teacher"} {
		entries, err := os.ReadDir(filepath.Join("../../frontend/templates", dir))
		if err != nil {
			t.Fatalf("read templates/%s: %v", dir, err)
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".html") {
				found = append(found, filepath.Join("../../frontend/templates", dir, entry.Name()))
			}
		}
	}
	if len(found) < 20 {
		t.Fatalf("only %d dashboard templates found -- the test is looking in the wrong place", len(found))
	}
	return found
}

// TestEveryDashboardPageHasOneH1AndAFocusableMain guards the heading and
// landmark shape of every page the shared shell renders.
//
// Each dashboard page writes its own name into the topbar, and that name used
// to be a <div>: the heading outline of a dashboard page started at the <h2>
// inside the page intro, so the page you were looking at was missing from the
// headings list a screen-reader user navigates by. It is the page's <h1> now,
// and there must be exactly one.
//
// The id on <main> is the skip link's destination in dashboard-layout.html,
// and tabindex="-1" is what lets the browser move focus to it at all, so the
// two are asserted together rather than as two facts that can drift apart.
func TestEveryDashboardPageHasOneH1AndAFocusableMain(t *testing.T) {
	for _, path := range dashboardPageTemplates(t) {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		html := string(content)
		name := filepath.Base(path)

		if got := strings.Count(html, "<h1 "); got != 1 {
			t.Errorf("%s renders %d <h1> elements; a dashboard page has exactly one, the "+
				"page name in its topbar", name, got)
		}
		if !strings.Contains(html, `<h1 class="topbar-title">`) {
			t.Errorf("%s does not render its topbar title as an <h1>, so the page has no "+
				"heading of its own", name)
		}
		if strings.Contains(html, `<div class="topbar-title">`) {
			t.Errorf("%s still renders its topbar title as a <div>", name)
		}
		if !strings.Contains(html, `<main class="main-content" id="main-content" tabindex="-1">`) {
			t.Errorf("%s does not carry the shell's main landmark: the skip link in "+
				"dashboard-layout.html points at #main-content and cannot move focus into "+
				"the page without it", name)
		}
	}
}

// TestDashboardShellSkipLinkPrecedesTheSidebar checks the shell's own way past
// the navigation.
//
// The sidebar puts fourteen-odd links ahead of the content in the tab order on
// every page, so the shell opens with a skip link. It is only worth having if
// it is the first thing in the tab order -- a skip link rendered after the
// navigation skips nothing -- and it has to point at an element that exists.
func TestDashboardShellSkipLinkPrecedesTheSidebar(t *testing.T) {
	tmpl, err := template.ParseFiles(
		"../../frontend/templates/dashboard-layout.html",
		"../../frontend/templates/admin/dashboard.html",
	)
	if err != nil {
		t.Fatalf("failed to parse dashboard-layout templates: %v", err)
	}
	var out bytes.Buffer
	data := map[string]interface{}{"Title": "Dashboard", "Role": "admin", "UserName": "Admin"}
	if err := tmpl.ExecuteTemplate(&out, "dashboard-layout", data); err != nil {
		t.Fatalf("ExecuteTemplate failed: %v", err)
	}
	html := out.String()

	link := `<a class="skip-link" href="#main-content">Skip to main content</a>`
	linkAt := strings.Index(html, link)
	if linkAt < 0 {
		t.Fatalf("the dashboard shell renders no skip link; every page puts the whole " +
			"sidebar ahead of its content in the tab order")
	}
	asideAt := strings.Index(html, `<aside class="sidebar"`)
	if asideAt < 0 {
		t.Fatalf("the rendered shell has no sidebar, so this test is not checking what it thinks")
	}
	if linkAt > asideAt {
		t.Errorf("the skip link is rendered after the sidebar, so tabbing reaches the " +
			"navigation first and the link skips nothing")
	}
	if !strings.Contains(html, `id="main-content"`) {
		t.Errorf("the skip link points at #main-content, which no element in the rendered " +
			"page carries")
	}
}

// TestSidebarMarksTheCurrentPageForScreenReaders checks the other half of the
// sidebar's current-page marker. dashboard.js adds .active (a colour) to the
// link matching the current path; aria-current is the part of that a screen
// reader can announce, and one without the other is either invisible or
// silent.
func TestSidebarMarksTheCurrentPageForScreenReaders(t *testing.T) {
	content, err := os.ReadFile("../../frontend/static/js/dashboard.js")
	if err != nil {
		t.Fatalf("read dashboard.js: %v", err)
	}
	code := stripComments(string(content))
	// The exact set, not the word: the same file also calls removeAttribute
	// with the same attribute name, so a substring check for "aria-current"
	// passes even when nothing ever sets it.
	if !strings.Contains(code, "setAttribute('aria-current', 'page')") {
		t.Errorf("dashboard.js marks the current sidebar link with a class only; add " +
			"aria-current='page' so the current page is announced, not just coloured")
	}
	if !strings.Contains(code, "classList.add('active')") {
		t.Errorf("dashboard.js no longer adds .active to the current sidebar link, so the " +
			"navigation shows nothing for the page you are on")
	}
}

// TestStudentResultChartIsBuiltFromTheRowsTheTableShows holds the result page's
// score-profile chart to the two things that make it honest.
//
// It must draw the rows the page already has -- one request, one set of
// figures, one source of truth -- rather than fetching anything of its own; a
// chart fed by a second query can disagree with the table beside it, and then
// neither is trustworthy. And because the table is the accessible copy of those
// figures, the figure must be aria-hidden and must start hidden: a decorative
// duplicate that a screen reader announces reads the whole term out twice.
func TestStudentResultChartIsBuiltFromTheRowsTheTableShows(t *testing.T) {
	source, err := os.ReadFile("../../frontend/templates/student/result.html")
	if err != nil {
		t.Fatalf("read result.html: %v", err)
	}
	page := string(source)

	if !strings.Contains(page, `<figure class="score-chart" id="scoreChart" hidden aria-hidden="true">`) {
		t.Errorf("the score chart is not rendered as a hidden, aria-hidden figure; the table " +
			"is the accessible copy of its figures, so the chart must not be announced as well")
	}

	if !strings.Contains(page, "renderScoreChart(termGroups);") {
		t.Errorf("renderResults does not call renderScoreChart with the term groups it has " +
			"already grouped, so the chart and the table are no longer drawing the same rows")
	}

	start := strings.Index(page, "function renderScoreChart(")
	if start < 0 {
		t.Fatalf("result.html has no renderScoreChart function")
	}
	end := strings.Index(page[start:], "\n    }")
	if end < 0 {
		t.Fatalf("could not find the end of renderScoreChart")
	}
	body := stripComments(page[start : start+end])

	if strings.Contains(body, "fetch(") {
		t.Errorf("renderScoreChart issues its own request; it must plot the rows the table " +
			"already holds, or the two can show different figures for the same term")
	}
	if !strings.Contains(body, "row.total_score") {
		t.Errorf("renderScoreChart does not read the total_score the table's Total column " +
			"shows, so the bars are not the numbers beside them")
	}
	if !strings.Contains(body, "scoreChart.hidden = true") {
		t.Errorf("the chart is not hidden when there are no rows; an empty chart reads as a " +
			"term with no results rather than as a term not yet published")
	}
	if !strings.Contains(body, "scoreChart.hidden = false") {
		t.Errorf("the chart is never shown, so it stays hidden however many rows arrive")
	}
}
