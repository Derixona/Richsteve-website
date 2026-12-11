package handlers

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"school-backend/middleware"
)

func TestParentOverviewHasOneCompactWelcomeHeader(t *testing.T) {
	for _, name := range []string{"James John", "A long parent name with several family names"} {
		for _, children := range [][]childSummary{nil, {{ID: 11, FullName: "Sample Child", Class: "JSS 1", RegNumber: "DEMO-001"}}} {
			data := map[string]interface{}{"Title": "Overview", "UserName": name, "ProfileRoleLabel": "Parent", "Children": children, "CurrentSession": "2026/2027", "CurrentTerm": "First Term"}
			rec := httptest.NewRecorder()
			req := middleware.WithIdentity(httptest.NewRequest("GET", "/parent/dashboard", nil), "7", "parent")
			if !renderPortalPage(rec, req, data) || rec.Code != 200 {
				t.Fatal("parent overview failed", rec.Code)
			}
			body := rec.Body.String()
			headings := regexp.MustCompile(`<h1[^>]*>(.*?)</h1>`).FindAllStringSubmatch(body, -1)
			if len(headings) != 1 || headings[0][1] != "Welcome, "+name {
				t.Fatalf("duplicate/misplaced main heading: %v", headings)
			}
			for _, want := range []string{`class="parent-overview-label">Overview</span>`, `PARENT / WORKSPACE`, `YOUR CHILDREN AT A GLANCE`, `parent-header-description`, `First Term`} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %s", want)
				}
			}
		}
	}
}

func TestOtherParentViewsKeepTheirPageHeading(t *testing.T) {
	for path, want := range map[string]string{"/parent/dashboard?view=learning": "Children &amp; learning", "/parent/dashboard?view=payments": "Fees &amp; payments", "/parent/settings": "Account"} {
		rec := httptest.NewRecorder()
		req := middleware.WithIdentity(httptest.NewRequest("GET", path, nil), "7", "parent")
		if !renderPortalPage(rec, req, map[string]interface{}{"Title": "Account", "ProfileRoleLabel": "Parent"}) || rec.Code != 200 {
			t.Fatal(path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "<h1>"+want+"</h1>") || strings.Contains(rec.Body.String(), "parent-overview-header") {
			t.Fatal("non-overview heading changed", path)
		}
	}
}
