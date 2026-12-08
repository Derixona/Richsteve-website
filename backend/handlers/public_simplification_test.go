package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestHomeKeepsDedicatedContentOffLandingPage(t *testing.T) {
	_, body := renderHome(t, func(mock sqlmock.Sqlmock) {
		expectClasses(mock, "JSS 1")
		expectWindow(mock, 3, "2027/2028", true)
	})
	for _, removed := range []string{`id="academics"`, `id="admissions"`, `id="contact"`, "A considered path through every stage.", "Your next chapter starts here.", "Learning, close to home.", "A place to learn. A future to shape.", `>Home</a>`} {
		if strings.Contains(body, removed) {
			t.Errorf("home still contains %q", removed)
		}
	}
	for _, kept := range []string{`class="brand" href="/"`, `href="/academics"`, `href="/admissions"`, `href="/contact"`, "Small beginnings."} {
		if !strings.Contains(body, kept) {
			t.Errorf("home missing %q", kept)
		}
	}
	if dir := os.Getenv("PUBLIC_PREVIEW_DIR"); dir != "" {
		if err := os.WriteFile(dir+"/home.html", []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoginIsCenteredWithoutPromotionalColumn(t *testing.T) {
	t.Chdir("..")
	recorder := httptest.NewRecorder()
	(&PageHandler{}).LoginPage(recorder, httptest.NewRequest(http.MethodGet, "/login", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("login status %d", recorder.Code)
	}
	body := recorder.Body.String()
	for _, kept := range []string{"auth-login-centered", `id="login-form"`, `name="identifier"`, `name="password"`, `href="/forgot-password"`} {
		if !strings.Contains(body, kept) {
			t.Errorf("login missing %q", kept)
		}
	}
	for _, removed := range []string{"auth-left-col", "auth-slideshow-container", "auth-hero-heading", `>Home</a>`} {
		if strings.Contains(body, removed) {
			t.Errorf("login still contains %q", removed)
		}
	}
	if dir := os.Getenv("PUBLIC_PREVIEW_DIR"); dir != "" {
		if err := os.WriteFile(dir+"/login.html", []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDedicatedPublicPagesRetainTheirContent(t *testing.T) {
	for _, file := range []string{"academics.html", "admissions.html", "contact.html"} {
		b, err := os.ReadFile("../../frontend/templates/pages/public/" + file)
		if err != nil || len(b) < 100 {
			t.Errorf("dedicated page %s unavailable: %v", file, err)
		}
	}
}
