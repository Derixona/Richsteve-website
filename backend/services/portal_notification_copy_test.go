package services

import (
	"strings"
	"testing"
)

func TestResultNotificationCopyUsesRecipientRole(t *testing.T) {
	for _, tc := range []struct{ role, event, title, phrase string }{
		{"parent", "publish", "Results available", "Sample Child"},
		{"teacher", "return", "Corrections requested", "submit again"},
		{"teacher", "publish", "Your class results are published", "Editing remains locked"},
		{"teacher", "unpublish", "Your class results are offline", "Editing stays locked"},
		{"admin", "submit", "Results ready for review", "add Principal remarks"},
		{"staff", "submit", "Results ready for review", "publish when ready"},
	} {
		t.Run(tc.role+"/"+tc.event, func(t *testing.T) {
			title, message := ResultNotificationCopy(tc.role, tc.event, "JSS 1", "2026/2027", "First Term", "Sample Child")
			if title != tc.title || !strings.Contains(message, tc.phrase) {
				t.Fatal(title, message)
			}
			for _, scope := range []string{"JSS 1", "2026/2027", "First Term"} {
				if !strings.Contains(message, scope) {
					t.Fatalf("scope missing: %s", message)
				}
			}
			if tc.role == "parent" {
				for _, forbidden := range []string{"teacher", "editing", "Principal", "correction", "publish when"} {
					if strings.Contains(strings.ToLower(message), strings.ToLower(forbidden)) {
						t.Fatalf("staff instruction leaked: %s", message)
					}
				}
				if !strings.Contains(message, "Fee-clearance rules apply") {
					t.Fatal("fee gate omitted")
				}
			}
		})
	}
	title, message := ResultNotificationCopy("parent", "publish", "JSS 1", "2026/2027", "First Term", "")
	if title != "Results available" || !strings.Contains(message, "Your child") {
		t.Fatal("missing safe child fallback")
	}
}
