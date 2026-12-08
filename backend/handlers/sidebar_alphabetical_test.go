package handlers

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"school-backend/middleware"
)

// Task-based order intentionally supersedes the former alphabetical sidebar.
func TestEveryPortalSidebarHasFiveBusinessDestinations(t *testing.T) {
	for role, groups := range portalNavigation {
		prefix := role
		if role == "staff" {
			prefix = "admin-staff"
		}
		t.Run(role, func(t *testing.T) {
			items := buildPortalMenu(role, prefix, "/"+prefix+"/dashboard", "", "7", 12)
			if len(items) != 5 || len(groups) != 5 {
				t.Fatalf("expected five items, got %v", items)
			}
			if items[0].Label != "Overview" || !items[0].Current {
				t.Fatal("overview must be first and active")
			}
			current := 0
			for i, item := range items {
				if item.Label != groups[i].Label {
					t.Fatal("business order changed")
				}
				if item.Current {
					current++
				}
				if item.Badge != nil && !(role == "admin" && item.Label == "School office") {
					t.Fatal("feedback badge leaked")
				}
				u, _ := url.Parse(item.Href)
				if portalRoutes[u.Path] != role {
					t.Fatalf("invalid or cross-role destination: %s", item.Href)
				}
				for _, tool := range groups[i].Tools {
					u, _ := url.Parse("/" + prefix + "/" + tool[1])
					if portalRoutes[u.Path] != role {
						t.Fatalf("invalid tool: %s", u)
					}
				}
			}
			if current != 1 {
				t.Fatal("expected one active item")
			}
			rec := httptest.NewRecorder()
			req := middleware.WithIdentity(httptest.NewRequest("GET", "/"+prefix+"/dashboard", nil), "7", role)
			renderPortalPage(rec, req, map[string]interface{}{"Title": "Dashboard"})
			nav := regexp.MustCompile(`(?s)<nav id="portal-navigation"[^>]*>(.*?)</nav>`).FindStringSubmatch(rec.Body.String())
			if len(nav) != 2 || strings.Count(nav[1], "<a ") != 5 {
				t.Fatalf("expected five rendered main links: %s", rec.Body.String())
			}
		})
	}
}
func TestGroupedNavigationKeepsExistingFeaturesReachable(t *testing.T) {
	for path, role := range portalRoutes {
		prefix := role
		if role == "staff" {
			prefix = "admin-staff"
		}
		if group := activeNavigationGroup(role, prefix, path, ""); group == nil {
			t.Errorf("ungrouped feature %s", path)
		}
	}
	for _, tc := range []struct{ role, prefix, path, view, label string }{
		{"teacher", "teacher", "/teacher/dashboard", "attendance", "Classroom"},
		{"teacher", "teacher", "/teacher/score-entry", "", "Results"},
		{"admin", "admin", "/admin/feedback", "", "School office"},
		{"parent", "parent", "/parent/result", "", "Children & learning"},
		{"parent", "parent", "/parent/dashboard", "payments", "Fees & payments"},
	} {
		items := buildPortalMenu(tc.role, tc.prefix, tc.path, tc.view, "7", 999)
		count := 0
		for _, item := range items {
			if item.Current {
				count++
				if item.Label != tc.label {
					t.Fatalf("wrong active group: %+v", item)
				}
			}
		}
		if count != 1 {
			t.Fatalf("expected one active group for %+v", tc)
		}
	}
	items := buildPortalMenu("admin", "admin", "/admin/feedback", "", "7", 999)
	if fmt.Sprint(items[4].Badge) != "999" {
		t.Fatal("feedback badge lost")
	}
}
func TestNavigationHubsAndParentContext(t *testing.T) {
	for role, groups := range portalNavigation {
		prefix := role
		if role == "staff" {
			prefix = "admin-staff"
		}
		for _, g := range groups {
			u, _ := url.Parse("/" + prefix + "/" + g.Target)
			rec := httptest.NewRecorder()
			req := middleware.WithIdentity(httptest.NewRequest("GET", u.String(), nil), "7", role)
			renderPortalPage(rec, req, map[string]interface{}{"Title": "Dashboard"})
			if rec.Code != 200 {
				t.Fatalf("%s: %d %s", u, rec.Code, rec.Body.String())
			}
			if role != "teacher" && navigationHub(role, u.Query().Get("view")) && !strings.Contains(rec.Body.String(), "business-tool-card") {
				t.Fatalf("hub missing for %s", u)
			}
		}
	}
	for _, view := range []string{"", "learning", "payments"} {
		rec := httptest.NewRecorder()
		req := middleware.WithIdentity(httptest.NewRequest("GET", "/parent/dashboard?view="+view+"&child_id=42", nil), "7", "parent")
		renderPortalPage(rec, req, map[string]interface{}{"Title": "Parent", "SelectedChildID": 42, "Children": []childSummary{{ID: 42, FullName: "Ada", Class: "Primary 1"}}, "ChildName": "Ada"})
		body := rec.Body.String()
		if strings.Contains(body, "data-parent-payments") != (view == "payments") {
			t.Errorf("payments must load only in payments view: %s", view)
		}
		if strings.Contains(body, "data-child-attendance") != (view == "learning") {
			t.Errorf("full attendance must load only in learning view: %s", view)
		}
		if strings.Contains(body, "data-parent-attendance-summary") != (view == "") {
			t.Errorf("summary must load only on overview: %s", view)
		}
		if !strings.Contains(body, "child_id=42") {
			t.Fatal("child context missing")
		}
	}
}

func TestParentOverviewEmptyAndUnavailableStates(t *testing.T) {
	for _, hasChild := range []bool{false, true} {
		data := map[string]interface{}{"Title": "Overview", "FeeStatus": "NOT_AVAILABLE", "PaymentStatus": "Not available"}
		if hasChild {
			data["Children"] = []childSummary{{ID: 42, FullName: "Sample child", Class: "JSS 1"}}
			data["SelectedChildID"] = 42
			data["ChildName"] = "Sample child"
		}
		rec := httptest.NewRecorder()
		req := middleware.WithIdentity(httptest.NewRequest("GET", "/parent/dashboard", nil), "7", "parent")
		renderPortalPage(rec, req, data)
		body := rec.Body.String()
		if rec.Code != 200 {
			t.Fatalf("failed empty/unavailable rendering: %d", rec.Code)
		}
		if hasChild {
			if !strings.Contains(body, ">Unavailable</p>") {
				t.Fatal("unavailable balance must not look paid")
			}
			if strings.Contains(body, "data-parent-payments") || strings.Contains(body, "official-result-sheet") {
				t.Fatal("overview must not mount payment tools or result details")
			}
		} else if !strings.Contains(body, "No children have been linked yet") || strings.Contains(body, "data-parent-attendance-summary") {
			t.Fatal("incorrect empty family state")
		}
	}
}
