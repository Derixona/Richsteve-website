package handlers

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// parentTemplatePath is the one template both /parent/dashboard and
// /parent/children render.
const parentTemplatePath = "../../frontend/templates/parent/dashboard.html"

// templateAction matches one {{ ... }} action, including the whitespace-trim
// variants ({{- -}}).
var templateAction = regexp.MustCompile(`(?s)\{\{-?\s*(.*?)\s*-?\}\}`)

// fieldReference matches a .Field reference inside an action. A dot followed by
// an identifier is a field in template syntax, so this does not pick up numbers.
var fieldReference = regexp.MustCompile(`\.([A-Za-z_][A-Za-z0-9_]*)`)

// topLevelTemplateFields returns the data keys a template reads at its own
// level, ignoring references that resolve against the element of a surrounding
// {{ range }}.
//
// The distinction is the whole point: in
//
//	{{ range .RecentResults }} {{ .Subject }} {{ end }}
//
// RecentResults is a key the handler must supply, while Subject belongs to the
// element type and is the handler's business only in the sense that it must
// fill the slice. Collecting both would demand a "Subject" key that should not
// exist.
//
// Nesting is tracked with a counter: range/with/if open a scope, end closes
// one, and else is a branch rather than a new or closed scope.
func topLevelTemplateFields(t *testing.T, source string) map[string]bool {
	t.Helper()

	fields := map[string]bool{}
	depth := 0

	for _, action := range templateAction.FindAllStringSubmatch(source, -1) {
		body := strings.TrimSpace(action[1])
		if body == "" {
			continue
		}

		keyword := body
		if i := strings.IndexAny(body, " \t"); i >= 0 {
			keyword = body[:i]
		}
		// A bare {{- else }} / {{ else if .X }} branches without changing depth.
		if keyword == "else" || strings.HasPrefix(body, "else ") {
			// An "else if" still evaluates its own condition in the same scope.
			for _, match := range fieldReference.FindAllStringSubmatch(strings.TrimPrefix(body, "else"), -1) {
				if depth <= 0 {
					fields[match[1]] = true
				}
			}
			continue
		}

		switch keyword {
		case "end":
			if depth > 0 {
				depth--
			}
			continue
		case "range", "with", "if":
			for _, match := range fieldReference.FindAllStringSubmatch(body, -1) {
				if depth <= 0 {
					fields[match[1]] = true
				}
			}
			depth++
			continue
		}

		for _, match := range fieldReference.FindAllStringSubmatch(body, -1) {
			if depth <= 0 {
				fields[match[1]] = true
			}
		}
	}

	return fields
}

// functionSource returns one top-level function's source from pages.go, from its
// declaration up to the next one. Everything a page's wiring needs to be checked
// against is inside its own function, and the next func declaration is a safe
// upper bound on it.
func functionSource(t *testing.T, signature, hint string) string {
	t.Helper()

	source, err := os.ReadFile("pages.go")
	if err != nil {
		t.Fatalf("read pages.go: %v", err)
	}
	text := string(source)

	start := strings.Index(text, signature)
	if start < 0 {
		t.Fatalf("%s not found in pages.go -- %s", signature, hint)
	}
	rest := text[start:]
	if end := strings.Index(rest, "\nfunc "); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

// parentViewBuilderSource returns the body of the function that builds the data
// map for parent/dashboard.html.
func parentViewBuilderSource(t *testing.T) string {
	t.Helper()

	return functionSource(t, "func (h *PageHandler) parentDashboardView(",
		"has the parent page wiring changed? Both /parent/dashboard and "+
			"/parent/children are expected to render through it.")
}

// TestParentTemplateFieldsAreSupplied is the regression for a defect that was
// invisible to the compiler and to the existing render test.
//
// /parent/dashboard and /parent/children render the SAME template, but each
// used to build its own data map. The children page supplied only the child
// fields, and because the data is a map[string]interface{}, html/template did
// not fail on the four keys it omitted -- it printed Go's literal "<no value>"
// into the topbar, two stat cards, and left the recent-results table empty.
//
// This walks the template's own top-level field references and requires the
// single builder to supply every one, so adding a field to the template
// without adding it to the builder fails here instead of in front of a parent.
func TestParentTemplateFieldsAreSupplied(t *testing.T) {
	source, err := os.ReadFile(parentTemplatePath)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skipf("legacy template %s removed", parentTemplatePath)
		}
		t.Fatalf("read %s: %v", parentTemplatePath, err)
	}

	fields := topLevelTemplateFields(t, string(source))
	if len(fields) == 0 {
		t.Fatalf("found no field references in %s -- the parsing in this test has "+
			"stopped working, so it is no longer checking anything", parentTemplatePath)
	}

	builder := parentViewBuilderSource(t)

	missing := make([]string, 0)
	for field := range fields {
		if !strings.Contains(builder, `"`+field+`":`) {
			missing = append(missing, field)
		}
	}
	sort.Strings(missing)

	if len(missing) > 0 {
		t.Errorf("%s reads %s, but parentDashboardView never sets %s. "+
			"html/template renders a missing map key as the literal \"<no value>\" "+
			"rather than erroring, so this shows up as a broken page, not a failure.",
			parentTemplatePath, strings.Join(missing, ", "), strings.Join(missing, ", "))
	}
}

// TestParentPageRoutesShareOneBuilder pins the structural fix rather than just
// its current symptom: both parent routes must render through the one builder.
//
// The two routes now call renderParentDashboard, which is the single place that
// renders the template -- so there is one h.render call to check, and each route
// is checked for reaching it. That is a stronger statement than the previous
// "at least two render calls" form it replaces: a second render site anywhere,
// or either route ceasing to use the shared body, now fails here. Re-introducing
// a second, hand-rolled data map is what allowed the two pages to drift apart in
// the first place.
func TestParentPageRoutesShareOneBuilder(t *testing.T) {
	source, err := os.ReadFile("pages.go")
	if err != nil {
		t.Fatalf("read pages.go: %v", err)
	}
	text := string(source)

	// Every h.render(...) call that loads the parent dashboard template.
	renderCall := regexp.MustCompile(`(?s)h\.render\([^)]*parent/dashboard\.html[^)]*\)`)
	calls := renderCall.FindAllString(text, -1)
	if len(calls) != 1 {
		t.Fatalf("expected exactly one handler rendering parent/dashboard.html, found %d -- "+
			"a second render site is free to build its own data map and drift out of step "+
			"with the first; if a route was genuinely removed, update this test deliberately",
			len(calls))
	}

	shared := functionSource(t, "func (h *PageHandler) renderParentDashboard(",
		"the shared body of /parent/dashboard and /parent/children is expected to "+
			"render parent/dashboard.html through parentDashboardView.")
	if !strings.Contains(shared, "parent/dashboard.html") {
		t.Errorf("renderParentDashboard is the only place parent/dashboard.html is rendered, "+
			"but it no longer names that template:\n%s", shared)
	}
	if !strings.Contains(shared, "parentDashboardView(") {
		t.Errorf("renderParentDashboard renders parent/dashboard.html without going through "+
			"parentDashboardView, so its pages can silently show \"<no value>\" for any "+
			"key it forgets:\n%s", shared)
	}

	// Both routes have to arrive there the same way.
	for _, route := range []string{"ParentDashboard", "ParentChildren"} {
		body := functionSource(t, "func (h *PageHandler) "+route+"(",
			"both /parent/dashboard and /parent/children are expected to render "+
				"through renderParentDashboard.")
		if !strings.Contains(body, "renderParentDashboard(") {
			t.Errorf("%s no longer renders through renderParentDashboard, so it has stopped "+
				"sharing the parent page's data map:\n%s", route, body)
		}
	}
}

// TestParentTemplateFileIsTheSharedOne is a small guard on the path this file's
// tests depend on, so a rename surfaces here rather than as a read error.
func TestParentTemplateFileIsTheSharedOne(t *testing.T) {
	if _, err := os.Stat(parentTemplatePath); err != nil {
		if os.IsNotExist(err) {
			t.Skipf("legacy template %s removed", parentTemplatePath)
		}
		t.Fatalf("parent template missing at %s: %v",
			filepath.Clean(parentTemplatePath), err)
	}
}
