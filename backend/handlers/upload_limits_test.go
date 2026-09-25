package handlers

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// bodyCapturingHandler stands in for a real upload handler: it applies the cap
// and then drains the body, recording how much it managed to read and whether
// reading failed.
//
// Draining is the point. ParseMultipartForm also reads the body to completion,
// which is what made the oversized upload write to disk before anyone checked
// it; a test that only inspected a header would not reproduce that.
type bodyCapturingHandler struct {
	read int64
	err  error
}

func (h *bodyCapturingHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	capAvatarUploadBody(w, r)
	h.read, h.err = io.Copy(io.Discard, r.Body)
	w.WriteHeader(http.StatusOK)
}

func postBody(t *testing.T, body io.Reader) (*bodyCapturingHandler, *httptest.ResponseRecorder) {
	t.Helper()
	handler := &bodyCapturingHandler{}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/student/avatar", body))
	return handler, rec
}

// TestCapAvatarUploadBodyAllowsAnUploadWithinTheLimit is the half of the
// contract that protects the feature: a legitimate 5 MB photo plus form fields
// must still get through untouched.
func TestCapAvatarUploadBodyAllowsAnUploadWithinTheLimit(t *testing.T) {
	body := strings.NewReader(strings.Repeat("a", maxAvatarUploadBodyBytes))

	handler, rec := postBody(t, body)

	if handler.err != nil {
		t.Fatalf("a body of exactly the limit was rejected: %v", handler.err)
	}
	if handler.read != int64(maxAvatarUploadBodyBytes) {
		t.Errorf("read %d bytes, want all %d", handler.read, maxAvatarUploadBodyBytes)
	}
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

// TestCapAvatarUploadBodyRejectsOversizedBodies is the regression.
//
// Before this cap the upload handlers passed 5 MB to ParseMultipartForm, which
// is only the in-memory buffering threshold. A larger body was not rejected --
// Go spooled the whole thing to temporary files in os.TempDir() and kept
// reading until the sender stopped. One authenticated student could therefore
// fill the disk with a single request, and the per-file Size check that
// followed could not help because it ran only after the spooling finished.
func TestCapAvatarUploadBodyRejectsOversizedBodies(t *testing.T) {
	oversized := maxAvatarUploadBodyBytes + 1
	body := strings.NewReader(strings.Repeat("a", oversized))

	handler, _ := postBody(t, body)

	if handler.err == nil {
		t.Fatalf("a %d-byte body was accepted, but the cap is %d: the request "+
			"must be refused at the socket, not spooled to disk",
			oversized, maxAvatarUploadBodyBytes)
	}

	// http.MaxBytesReader returns *http.MaxBytesError; anything else would mean
	// the body failed for an unrelated reason and the test was passing by luck.
	var maxBytesErr *http.MaxBytesError
	if !errors.As(handler.err, &maxBytesErr) {
		t.Fatalf("body read failed with %v (%T), want *http.MaxBytesError", handler.err, handler.err)
	}
	if maxBytesErr.Limit != maxAvatarUploadBodyBytes {
		t.Errorf("cap = %d, want %d", maxBytesErr.Limit, maxAvatarUploadBodyBytes)
	}
}

// TestAvatarUploadCeilingIsConsistent guards the relationship between the two
// constants. The per-file check compares against maxAvatarUploadBytes while the
// body cap allows a little more for the surrounding form fields; if the body
// cap ever dropped to or below the per-file ceiling, an upload of exactly the
// advertised maximum would be refused at the socket and the "5 MB" message
// would be untrue.
func TestAvatarUploadCeilingIsConsistent(t *testing.T) {
	if maxAvatarUploadBodyBytes <= maxAvatarUploadBytes {
		t.Fatalf("body cap %d must exceed the per-file ceiling %d, or a maximum-size "+
			"avatar cannot be uploaded at all", maxAvatarUploadBodyBytes, maxAvatarUploadBytes)
	}
	if maxAvatarUploadBytes != 5<<20 {
		t.Errorf("maxAvatarUploadBytes = %d, want 5 MB; the error messages shown to "+
			"users say \"5 MB or smaller\"", maxAvatarUploadBytes)
	}
}
