package handlers

import (
	"fmt"
	"net/http/httptest"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"school-backend/middleware"
)

func TestEveryPortalSidebarIsAlphabetical(t *testing.T) {
	for _, tc := range []struct{ role, prefix string }{
		{"admin", "admin"}, {"staff", "admin-staff"}, {"teacher", "teacher"}, {"student", "student"}, {"parent", "parent"},
	} {
		t.Run(tc.role, func(t *testing.T) {
			original := append([][2]string(nil), portalMenus[tc.role]...)
			items := buildPortalMenu(tc.role, tc.prefix, "/"+tc.prefix+"/dashboard", "", "7", 12)
			var labels []string
			var dashboards, feedback int
			expected := map[string]string{}
			for _, entry := range original {
				expected[entry[0]] = "/" + tc.prefix + "/" + entry[1]
			}
			if tc.role == "staff" {
				expected["Royalty Showcase"] = "/admin-staff/royalty"
				expected["School Gallery"] = "/admin-staff/gallery"
			}
			if len(items) != len(expected) {
				t.Fatalf("got %d items want %d", len(items), len(expected))
			}
			for _, item := range items {
				labels = append(labels, strings.ToLower(item.Label))
				if href, ok := expected[item.Label]; !ok || item.Href != href {
					t.Errorf("link changed: %+v", item)
				}
				if item.Label == "Dashboard" && item.Current {
					dashboards++
				}
				if item.Label == "Visitor Feedback" {
					feedback++
					if fmt.Sprint(item.Badge) != "12" {
						t.Errorf("badge lost: %+v", item)
					}
				}
			}
			if !sort.StringsAreSorted(labels) {
				t.Fatalf("menu not alphabetical: %v", labels)
			}
			if dashboards != 1 {
				t.Fatalf("dashboard current indicator lost: %+v", items)
			}
			if tc.role == "admin" && feedback != 1 {
				t.Fatal("admin feedback item missing")
			}
			if !reflect.DeepEqual(original, portalMenus[tc.role]) {
				t.Fatal("request mutated shared menu")
			}
			// The HTML order itself must be sorted (not merely moved visually by CSS),
			// so keyboard navigation and mobile drawer order follow the same sequence.
			rec := httptest.NewRecorder()
			req := middleware.WithIdentity(httptest.NewRequest("GET", "/"+tc.prefix+"/dashboard", nil), "7", tc.role)
			renderPortalPage(rec, req, map[string]interface{}{"Title": "Dashboard", "NewFeedbackCount": 12})
			nav := regexp.MustCompile(`(?s)<nav id="portal-navigation"[^>]*>(.*?)</nav>`).FindStringSubmatch(rec.Body.String())
			if len(nav) != 2 {
				t.Fatalf("navigation missing: %s", rec.Body.String())
			}
			links := regexp.MustCompile(`<a [^>]*>([^<]+)`).FindAllStringSubmatch(nav[1], -1)
			if len(links) != len(items) {
				t.Fatalf("rendered %d links want %d", len(links), len(items))
			}
			for i, link := range links {
				if strings.TrimSpace(link[1]) != items[i].Label {
					t.Errorf("HTML item %d = %q want %q", i, link[1], items[i].Label)
				}
			}
			if strings.Contains(nav[1], "Logout") {
				t.Fatal("logout should remain separate from navigation")
			}
		})
	}
}

func TestSortedTeacherMenuPreservesQueryViewAndBadgeIndependence(t *testing.T) {
	items := buildPortalMenu("teacher", "teacher", "/teacher/dashboard", "attendance", "7", 0)
	for _, item := range items {
		if item.Label == "Attendance" && (!item.Current || item.Href != "/teacher/dashboard?view=attendance") {
			t.Fatalf("attendance navigation changed: %+v", item)
		}
	}
	for _, badge := range []interface{}{nil, 0, 999} {
		items := buildPortalMenu("admin", "admin", "/admin/feedback", "", "7", badge)
		var labels []string
		for _, item := range items {
			labels = append(labels, item.Label)
			if item.Label == "Visitor Feedback" && !item.Current {
				t.Fatal("feedback current indicator lost")
			}
		}
		if !sort.StringsAreSorted(labels) {
			t.Fatalf("badge %v changed ordering: %v", badge, labels)
		}
	}
}
