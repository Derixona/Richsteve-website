package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestCompileResultsRejectsMalformedScope covers the parameter parsing that
// used to be skipped. strconv.Atoi's error was discarded, so "class_id=abc"
// arrived at the service as class 0 and the handler answered 500 ("Could not
// check whether these results are complete") for what is a malformed request.
//
// The handler returns before touching the database or the result service in
// every case below, which is what lets this run against a bare handler.
func TestCompileResultsRejectsMalformedScope(t *testing.T) {
	cases := []struct {
		name  string
		query string
	}{
		{"all missing", ""},
		{"class missing", "session_id=1&term_id=1"},
		{"non-numeric class", "class_id=abc&session_id=1&term_id=1"},
		{"non-numeric session", "class_id=1&session_id=abc&term_id=1"},
		{"non-numeric term", "class_id=1&session_id=1&term_id=abc"},
		{"zero class", "class_id=0&session_id=1&term_id=1"},
		{"negative term", "class_id=1&session_id=1&term_id=-1"},
	}

	h := &ResultHandler{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/result/compile?"+tc.query, nil)
			rec := httptest.NewRecorder()

			h.CompileResults(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", ct)
			}
		})
	}
}
