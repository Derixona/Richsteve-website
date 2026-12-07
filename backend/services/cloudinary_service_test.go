package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The tests in this file defend one property above all others: that a
// photograph of a child is uploaded as an AUTHENTICATED asset and not as
// Cloudinary's default, world-readable "upload" type. Everything else here is
// secondary to that, because getting it wrong does not break the application --
// it silently publishes the photograph to anyone who can guess its URL, and the
// URLs are guessable by construction.

// newTestService points a real SDK client at a local server, so a test can read
// the actual request the SDK produces rather than trusting a struct this
// package built.
func newTestService(t *testing.T, api http.Handler) *CloudinaryService {
	t.Helper()

	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)

	cld, err := newCloudinaryClient("test-cloud", "test-key", "test-secret", srv.URL)
	if err != nil {
		t.Fatalf("build client: %v", err)
	}

	return &CloudinaryService{client: cld, httpClient: srv.Client()}
}

// TestStoreUploadsAsAuthenticatedAssetOnTheWire is the central test of this
// integration. It reads the multipart body the SDK actually sends and requires
// that it carries the authenticated delivery type.
//
// If this test is ever "fixed" by changing the expected value to "upload", the
// fix is wrong: upload is publicly readable, and these are photographs of
// students. The correct response to a failure here is to restore the
// authenticated type in the service, not to relax this expectation.
func TestStoreUploadsAsAuthenticatedAssetOnTheWire(t *testing.T) {
	var gotType string
	var gotPublicID string

	svc := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("could not parse the upload request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		gotType = r.FormValue("type")
		gotPublicID = r.FormValue("public_id")

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"public_id":"ok","type":"authenticated","secure_url":"https://example.invalid/x"}`))
	}))

	err := svc.Store(context.Background(), "avatars/student_7_1789768244", strings.NewReader("jpeg-bytes"))
	if err != nil {
		t.Fatalf("Store returned an error: %v", err)
	}

	if gotType != "authenticated" {
		t.Errorf("upload was sent with type=%q, want %q.\n"+
			"An asset uploaded as anything else -- and \"upload\", the Cloudinary "+
			"default, most of all -- is served to anyone who requests its URL. "+
			"These are photographs of students, so this is the one thing in this "+
			"package that must not be relaxed.", gotType, "authenticated")
	}

	if gotPublicID != "avatars/student_7_1789768244" {
		t.Errorf("upload was sent with public_id=%q, want %q",
			gotPublicID, "avatars/student_7_1789768244")
	}
}

// TestStoreRefusesAnEmptyPublicID guards the naming contract: an empty id would
// upload under a generated name that nothing can ever address again.
func TestStoreRefusesAnEmptyPublicID(t *testing.T) {
	svc := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("an upload was attempted for an empty public id")
	}))

	if err := svc.Store(context.Background(), "   ", strings.NewReader("x")); err == nil {
		t.Fatal("Store accepted an empty public id")
	}
}

// TestSignedURLIsSignedAndAuthenticated checks the delivery side of the same
// contract: the URL must address the authenticated type and must carry a
// signature. An unsigned URL would be refused by Cloudinary (a broken image),
// and a URL addressing the "upload" type would be a public one.
func TestSignedURLIsSignedAndAuthenticated(t *testing.T) {
	svc := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	got, err := svc.SignedURL("avatars/student_1_1789259492")
	if err != nil {
		t.Fatalf("SignedURL returned an error: %v", err)
	}

	if !strings.Contains(got, "/image/authenticated/") {
		t.Errorf("signed URL does not address the authenticated delivery type: %q", got)
	}
	if !strings.Contains(got, "/s--") || !strings.Contains(got, "--/") {
		t.Errorf("signed URL carries no signature component: %q", got)
	}
	if !strings.Contains(got, "avatars/student_1_1789259492") {
		t.Errorf("signed URL does not name the public id: %q", got)
	}
	// The secret must never appear in a URL. It is what the signature is
	// computed FROM, so a URL containing it would hand over the means to mint
	// signatures for every other asset.
	if strings.Contains(got, "test-secret") {
		t.Errorf("the API secret appears in the delivery URL: %q", got)
	}
}

// TestSignedURLSignatureIsStable verifies the signature is deterministic for a
// given asset, which is what makes the upload/delivery naming contract
// observable: if these two disagreed, every photograph would fail to load.
func TestSignedURLSignatureIsStable(t *testing.T) {
	svc := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	first, err := svc.SignedURL("avatars/x")
	if err != nil {
		t.Fatalf("SignedURL: %v", err)
	}
	second, err := svc.SignedURL("avatars/x")
	if err != nil {
		t.Fatalf("SignedURL: %v", err)
	}
	if first != second {
		t.Errorf("signing the same asset twice produced different URLs:\n %q\n %q", first, second)
	}
}

// TestOpenRefusesANonImageResponse covers the proxy boundary. These bytes are
// relayed to a browser from the application's own origin, so a response that is
// not an image is refused rather than passed on.
func TestOpenRefusesANonImageResponse(t *testing.T) {
	svc := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	svc.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/html"}},
			Body:       io.NopCloser(strings.NewReader("<html>not an image</html>")),
		}, nil
	})}

	if _, _, err := svc.Open(context.Background(), "avatars/x"); err == nil {
		t.Fatal("Open accepted a text/html response")
	}
}

// TestOpenReturnsTheImageBytes is the successful proxy path.
func TestOpenReturnsTheImageBytes(t *testing.T) {
	svc := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	const payload = "fake-jpeg-bytes"
	svc.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		// The request must be the SIGNED url, which is the only thing
		// Cloudinary will answer.
		if !strings.Contains(r.URL.Path, "/image/authenticated/") {
			t.Errorf("Open requested an unsigned or non-authenticated URL: %q", r.URL.Path)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"image/jpeg; charset=binary"}},
			Body:       io.NopCloser(strings.NewReader(payload)),
		}, nil
	})}

	body, contentType, err := svc.Open(context.Background(), "avatars/x")
	if err != nil {
		t.Fatalf("Open returned an error: %v", err)
	}
	defer body.Close()

	if contentType != "image/jpeg" {
		t.Errorf("content type = %q, want %q (parameters should be stripped)", contentType, "image/jpeg")
	}

	got, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(got) != payload {
		t.Errorf("body = %q, want %q", string(got), payload)
	}
}

// TestOpenRejectsARefusedSignature covers the case that matters operationally:
// Cloudinary refuses the signature. That must surface as an error -- a 404 to
// the caller -- and never as a fallback to an unsigned URL.
func TestOpenRejectsARefusedSignature(t *testing.T) {
	svc := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	svc.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusUnauthorized,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	})}

	if _, _, err := svc.Open(context.Background(), "avatars/x"); err == nil {
		t.Fatal("Open accepted a 401 from Cloudinary instead of failing")
	}
}

// ---------------------------------------------------------------------------
// Configuration
// ---------------------------------------------------------------------------

// TestServiceIsNilWhenUnconfigured is what keeps local development working: no
// Cloudinary variables means no Cloudinary, and the caller falls back to disk.
func TestServiceIsNilWhenUnconfigured(t *testing.T) {
	t.Setenv(envCloudinaryCloudName, "")
	t.Setenv(envCloudinaryAPIKey, "")
	t.Setenv(envCloudinaryAPISecret, "")

	svc, err := NewCloudinaryServiceFromEnv()
	if err != nil {
		t.Fatalf("an unconfigured Cloudinary should not be an error: %v", err)
	}
	if svc != nil {
		t.Fatal("an unconfigured Cloudinary should produce no service")
	}
}

// TestPartialConfigurationIsAnError is the deployment-mistake guard. Two of
// three variables set would otherwise fall back to ephemeral local disk, which
// is the exact failure Cloudinary was introduced to fix -- so it is reported
// loudly instead of being absorbed.
func TestPartialConfigurationIsAnError(t *testing.T) {
	t.Setenv(envCloudinaryCloudName, "test-cloud")
	t.Setenv(envCloudinaryAPIKey, "test-key")
	t.Setenv(envCloudinaryAPISecret, "")

	svc, err := NewCloudinaryServiceFromEnv()
	if err == nil {
		t.Fatal("a partially configured Cloudinary should be an error")
	}
	if svc != nil {
		t.Fatal("a partially configured Cloudinary should produce no service")
	}
	// The message must name the missing variable so an operator can act on it,
	// and must not contain any of the values that ARE set.
	if !strings.Contains(err.Error(), envCloudinaryAPISecret) {
		t.Errorf("the error does not name the missing variable: %v", err)
	}
	if strings.Contains(err.Error(), "test-key") || strings.Contains(err.Error(), "test-cloud") {
		t.Errorf("the error leaks a configured value: %v", err)
	}
}

// TestFullConfigurationBuildsAService confirms the happy path constructs.
func TestFullConfigurationBuildsAService(t *testing.T) {
	t.Setenv(envCloudinaryCloudName, "test-cloud")
	t.Setenv(envCloudinaryAPIKey, "test-key")
	t.Setenv(envCloudinaryAPISecret, "test-secret")

	svc, err := NewCloudinaryServiceFromEnv()
	if err != nil {
		t.Fatalf("NewCloudinaryServiceFromEnv: %v", err)
	}
	if svc == nil {
		t.Fatal("a fully configured Cloudinary produced no service")
	}
	if !svc.client.Config.URL.SignURL {
		t.Error("SignURL is not enabled, so delivery URLs would be unsigned and every " +
			"authenticated asset would be refused by Cloudinary")
	}
}

// TestDeleteWithNoAssetIsANoOp keeps the cleanup path safe to call with an
// empty previous path, which is what an account with no photograph has.
func TestDeleteWithNoAssetIsANoOp(t *testing.T) {
	svc := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("a delete request was sent for an empty public id")
	}))

	if err := svc.Delete(context.Background(), ""); err != nil {
		t.Fatalf("Delete with an empty id should be a no-op, got: %v", err)
	}
}

// roundTripFunc adapts a function to http.RoundTripper so a test can answer a
// request without a server.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestUploadErrorResponseIsHandled covers a defect in the SDK that would
// otherwise be silently absorbed.
//
// cloudinary-go's Upload computes the API error from the response body and then
// returns nil in its place, so a rejected upload looks like a successful one.
// This asserts that Store notices anyway: without it, a handler would record an
// avatar_path for a photograph that was never stored.
func TestUploadErrorResponseIsHandled(t *testing.T) {
	svc := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{"message": "Invalid credentials"},
		})
	}))

	err := svc.Store(context.Background(), "avatars/x", bytes.NewReader([]byte("x")))
	if err == nil {
		t.Fatal("Store reported success for an upload the API rejected.\n" +
			"The SDK returns a nil error here, so this check is the only thing " +
			"standing between a failed upload and a database row pointing at a " +
			"photograph that does not exist.")
	}
	if !strings.Contains(err.Error(), "Invalid credentials") {
		t.Errorf("the API's message was not surfaced: %v", err)
	}
}

// TestStoreRejectsAnAssetStoredWithTheWrongDeliveryType is the runtime half of
// the authenticated-only requirement.
//
// Asking for an authenticated asset is not the same as getting one. If
// Cloudinary ever answers with a different type -- a changed account default, a
// preset that overrides the parameter, a future SDK regression -- the asset
// would be publicly readable while the application looked entirely healthy.
// Store therefore compares what was stored against what was asked for, and
// removes the asset when they disagree.
func TestStoreRejectsAnAssetStoredWithTheWrongDeliveryType(t *testing.T) {
	var deleted bool

	svc := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		// The Admin API deletes with the DELETE method against
		// /resources/image/authenticated -- the path does not contain the word
		// "delete", so the method is what identifies it.
		if r.Method == http.MethodDelete {
			deleted = true
			_, _ = w.Write([]byte(`{"deleted":{"avatars/x":"deleted"}}`))
			return
		}

		// An upload that claims to have stored a PUBLIC asset.
		_, _ = w.Write([]byte(`{"public_id":"avatars/x","type":"upload","secure_url":"https://example.invalid/x"}`))
	}))

	err := svc.Store(context.Background(), "avatars/x", strings.NewReader("jpeg-bytes"))
	if err == nil {
		t.Fatal("Store accepted an asset stored with type \"upload\".\n" +
			"That type is world-readable, so these photographs would be public " +
			"to anyone holding the URL.")
	}
	if !strings.Contains(err.Error(), "upload") || !strings.Contains(err.Error(), "authenticated") {
		t.Errorf("the error does not explain the mismatch: %v", err)
	}
	if !deleted {
		t.Error("the mis-stored asset was left in place rather than removed")
	}
}

func TestCloudinaryMissingVariablesNamesOnlyWhatIsUnset(t *testing.T) {
	t.Setenv(envCloudinaryCloudName, "cloud")
	t.Setenv(envCloudinaryAPIKey, "")
	t.Setenv(envCloudinaryAPISecret, "")
	got := CloudinaryMissingVariables()
	if len(got) != 2 || got[0] != envCloudinaryAPIKey || got[1] != envCloudinaryAPISecret {
		t.Fatalf("got %v", got)
	}
	t.Setenv(envCloudinaryAPIKey, "k")
	t.Setenv(envCloudinaryAPISecret, "s")
	if got := CloudinaryMissingVariables(); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func documentTestService(t *testing.T, status int, contentType, body string) *CloudinaryService {
	t.Helper()
	svc := newTestService(t, http.NotFoundHandler())
	svc.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		header := http.Header{}
		header.Set("Content-Type", contentType)
		return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	return svc
}

// A PDF is delivered on the document path only. The avatar path still refuses it, so a
// document cannot be served through the route that has weaker access rules.
func TestOpenDocumentDeliversAPDFAndOpenStillRefusesIt(t *testing.T) {
	svc := documentTestService(t, http.StatusOK, "application/pdf", "%PDF-1.4")
	body, contentType, err := svc.OpenDocument(context.Background(), "documents/r")
	if err != nil {
		t.Fatalf("OpenDocument: %v", err)
	}
	defer body.Close()
	if contentType != "application/pdf" {
		t.Fatalf("content type %q", contentType)
	}
	if _, _, err := svc.Open(context.Background(), "documents/r"); err == nil {
		t.Fatal("Open relayed a PDF")
	}
}

func TestOpenDocumentRefusesAnythingElse(t *testing.T) {
	for _, contentType := range []string{"text/html", "image/svg+xml", "application/octet-stream", ""} {
		svc := documentTestService(t, http.StatusOK, contentType, "x")
		if _, _, err := svc.OpenDocument(context.Background(), "documents/r"); err == nil {
			t.Errorf("relayed %q from this origin", contentType)
		}
	}
}

// The account-level PDF restriction shows up as a 401. It must be an error naming the
// status, with no URL in it, since the URL carries the signature.
func TestARestrictedPDFIsAClearErrorWithoutTheSignedURL(t *testing.T) {
	svc := documentTestService(t, http.StatusUnauthorized, "text/html", "denied")
	_, _, err := svc.OpenDocument(context.Background(), "documents/r")
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "http") || strings.Contains(err.Error(), "s--") {
		t.Fatalf("the error exposes the URL: %v", err)
	}
}

func TestAnUnreachableStoreIsAnError(t *testing.T) {
	svc := newTestService(t, http.NotFoundHandler())
	svc.httpClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("network down")
	})}
	if _, _, err := svc.OpenDocument(context.Background(), "documents/r"); err == nil {
		t.Fatal("no error when Cloudinary is unreachable")
	}
}

// TestHealthCheckRefusesAnUnconfiguredService pins the diagnostic's failure
// mode: with no client there is nothing to check, and the answer is an error
// naming that fact -- never a panic, and never a silent pass.
func TestHealthCheckRefusesAnUnconfiguredService(t *testing.T) {
	var svc *CloudinaryService
	if _, err := svc.HealthCheck(context.Background()); err == nil {
		t.Fatal("HealthCheck on a nil service reported success")
	}
	if _, err := (&CloudinaryService{}).HealthCheck(context.Background()); err == nil {
		t.Fatal("HealthCheck on a client-less service reported success")
	}
}
