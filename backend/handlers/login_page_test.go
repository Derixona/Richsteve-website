package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// GET /login is a complete server-rendered page, with the form in the HTML.
func TestLoginPageIsServerRendered(t *testing.T) {
	pageHandler := &PageHandler{}
	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	rec := httptest.NewRecorder()

	pageHandler.LoginPage(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 OK for /login, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`<div id="root">`, `id="login-form"`, `name="identifier"`, `autocomplete="current-password"`, `href="/forgot-password"`, `<title>Login · Richsteve Academy</title>`} {
		if !strings.Contains(body, want) {
			t.Errorf("login page is missing %s", want)
		}
	}
	data := pageIsland(t, body)
	if data["Path"] != "/login" || data["Title"] != "Login" {
		t.Errorf("unexpected island: %v", data)
	}
	if strings.Contains(body, "failed to parse") {
		t.Errorf("login page reported a template failure: %s", body)
	}
}
