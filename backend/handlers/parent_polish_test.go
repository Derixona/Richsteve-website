package handlers

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSchoolMapUsesExistingPinAndKeepsDirectionsFallback(t *testing.T) {
	w := httptest.NewRecorder()
	renderPublicPage(w, httptest.NewRequest("GET", "/contact", nil), nil)
	body := w.Body.String()
	for _, want := range []string{`title="Map showing Richsteve Academy in Utonkon"`, `src="https://www.google.com/maps?q=6.9556966,8.0428597&amp;z=17&amp;output=embed"`, `loading="lazy"`, `https://maps.app.goo.gl/nqs42eWhcjiyyMsu9`, `If the map does not load`} {
		if !strings.Contains(body, want) {
			t.Errorf("school map missing %q", want)
		}
	}
	if strings.Contains(body, "maps/api/") || strings.Contains(body, "AIza") {
		t.Fatal("map must not require an embedded API credential")
	}
}
