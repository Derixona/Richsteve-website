package main

import (
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
)

// mux takes the first route that matches, so a page route or a /{id} wildcard registered
// too early silently swallows an API: the page then gets the wrong answer forever.
func TestLiteralAPIRoutesAreNotShadowed(t *testing.T) {
	r := newRouter(nil)
	template := func(path, accept string) *mux.RouteMatch {
		req := httptest.NewRequest("GET", path, nil)
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		var match mux.RouteMatch
		if !r.Match(req, &match) {
			t.Fatalf("%s matched no route", path)
		}
		return &match
	}
	match := template("/student/my-attendance", "application/json")
	if got, _ := match.Route.GetPathTemplate(); got != "/student/my-attendance" {
		t.Errorf("/student/my-attendance is answered by route %q", got)
	}
	api := template("/teacher/my-class", "application/json").Route
	page := template("/teacher/my-class", "text/html").Route
	if api == page {
		t.Error("/teacher/my-class must answer a script and a page visit differently")
	}
}
