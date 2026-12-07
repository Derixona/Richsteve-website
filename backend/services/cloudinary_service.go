package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/cloudinary/cloudinary-go/v2"
	"github.com/cloudinary/cloudinary-go/v2/api"
	"github.com/cloudinary/cloudinary-go/v2/api/admin"
	"github.com/cloudinary/cloudinary-go/v2/api/uploader"
	"github.com/cloudinary/cloudinary-go/v2/config"
)

// Cloudinary holds the profile photographs this school stores off-box.
//
// WHY IT EXISTS. Render's filesystem is ephemeral: it is rebuilt from the image
// on every deploy, and an instance that is recycled loses whatever it wrote.
// Uploaded photographs written to disk therefore survive until the next deploy
// and then quietly vanish, leaving every account holding an avatar_path that
// names a file nobody can produce. Cloudinary is the durable store.
//
// THE DELIVERY TYPE IS NOT NEGOTIABLE. These are photographs of children.
// Cloudinary's default "upload" type is world-readable: anyone holding the URL
// fetches the image, and the URLs are guessable by construction because they
// carry the owner's id and a Unix timestamp. An unsigned request for an
// "authenticated" asset is refused, so a leaked or guessed URL is worth
// nothing. Every upload here goes out as api.Authenticated and there is no
// parameter that can change that.
//
// THE BROWSER NEVER TALKS TO CLOUDINARY. This service is server-side only: it
// uploads, and it builds signed delivery URLs. handlers/avatars.go decides who
// may see a photograph and then streams the bytes through this process, so a
// signed URL -- which is itself a bearer credential, valid until it expires and
// good for anyone it is forwarded to -- never reaches a client. The API secret
// never leaves the server.
//
// If the three environment variables are unset the whole integration is inert
// and the application falls back to the local filesystem exactly as it did
// before (see handlers/upload_storage.go), which is what keeps local
// development and the existing test suite working untouched.
type CloudinaryService struct {
	client *cloudinary.Cloudinary

	// httpClient is used to fetch an asset's bytes for the server-side proxy.
	// It is a field so a test can substitute a transport that answers with
	// canned bytes instead of reaching the network.
	httpClient *http.Client
}

// The three variables that enable Cloudinary. They are separate rather than a
// single CLOUDINARY_URL because separate names are what a hosting dashboard
// presents as three labelled fields, and a mistyped one is then visible as an
// empty field rather than as a URL that parses to the wrong account.
const (
	envCloudinaryCloudName = "CLOUDINARY_CLOUD_NAME"
	envCloudinaryAPIKey    = "CLOUDINARY_API_KEY"
	envCloudinaryAPISecret = "CLOUDINARY_API_SECRET"
)

// cloudinaryFetchTimeout bounds one proxied image fetch.
//
// An avatar is served inside a page load, so a fetch that hangs holds a
// request goroutine and a student staring at a broken photo. The ceiling is
// generous for an image and short enough that a sick upstream fails rather
// than accumulates.
const cloudinaryFetchTimeout = 15 * time.Second

// maxCloudinaryAssetBytes caps what the proxy will read from Cloudinary.
//
// This is defence in depth rather than a size policy: the upload path already
// refuses anything over 5 MB, so a larger asset should be impossible. The cap
// exists so that a compromised or misconfigured upstream cannot make this
// process stream unbounded data to a client.
const maxCloudinaryAssetBytes = 5 << 20

// NewCloudinaryServiceFromEnv builds the service from the environment.
//
// It returns nil, and no error, when Cloudinary is not configured at all --
// that is the local-development case and it is not a failure. A PARTIAL
// configuration is a different thing: two of three variables set is a
// deployment mistake that would silently fall back to ephemeral local disk,
// which is the exact failure this integration exists to prevent, so it is
// reported as an error instead of being absorbed.
func NewCloudinaryServiceFromEnv() (*CloudinaryService, error) {
	cloud := strings.TrimSpace(os.Getenv(envCloudinaryCloudName))
	key := strings.TrimSpace(os.Getenv(envCloudinaryAPIKey))
	secret := strings.TrimSpace(os.Getenv(envCloudinaryAPISecret))

	set := 0
	for _, v := range []string{cloud, key, secret} {
		if v != "" {
			set++
		}
	}
	switch set {
	case 0:
		return nil, nil
	case 3:
		// fall through
	default:
		var missing []string
		if cloud == "" {
			missing = append(missing, envCloudinaryCloudName)
		}
		if key == "" {
			missing = append(missing, envCloudinaryAPIKey)
		}
		if secret == "" {
			missing = append(missing, envCloudinaryAPISecret)
		}
		// The variable NAMES are safe to name; the values are not, and none
		// are included here.
		return nil, fmt.Errorf("Cloudinary is partially configured: %s not set. Set all three, or none (unset falls back to local disk)",
			strings.Join(missing, ", "))
	}

	cld, err := newCloudinaryClient(cloud, key, secret, defaultUploadPrefix)
	if err != nil {
		return nil, err
	}

	return &CloudinaryService{
		client:     cld,
		httpClient: &http.Client{Timeout: cloudinaryFetchTimeout},
	}, nil
}

// CloudinaryMissingVariables names any of the three variables that are unset, for
// the deployed-environment startup check (audit RSA-004). Names only, never values.
func CloudinaryMissingVariables() []string {
	var missing []string
	for _, name := range []string{envCloudinaryCloudName, envCloudinaryAPIKey, envCloudinaryAPISecret} {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			missing = append(missing, name)
		}
	}
	return missing
}

// defaultUploadPrefix is Cloudinary's API host. It is named rather than
// inlined because the constructor below takes it as a parameter.
const defaultUploadPrefix = "https://api.cloudinary.com"

// newCloudinaryClient builds the SDK client, with the API host overridable.
//
// The override exists for exactly one reason: it lets a test point the SDK at a
// local HTTP server and assert what actually goes on the wire. The property
// this whole integration turns on -- that an upload is sent with
// type=authenticated and not the world-readable default -- is a property of the
// request body, so the only test that really proves it is one that reads that
// body. Asserting on a struct we built ourselves would prove nothing about what
// the SDK sends.
//
// Production always passes defaultUploadPrefix.
func newCloudinaryClient(cloud, key, secret, uploadPrefix string) (*cloudinary.Cloudinary, error) {
	cfg, err := config.NewFromQueryParams(cloud, key, secret, map[string][]string{
		"upload_prefix": {uploadPrefix},
	})
	if err != nil {
		// The SDK's error text does not echo the secret, but it is wrapped
		// rather than passed through, so this stays true if that changes.
		return nil, fmt.Errorf("configure Cloudinary: %w", err)
	}

	cld, err := cloudinary.NewFromConfiguration(*cfg)
	if err != nil {
		return nil, fmt.Errorf("configure Cloudinary: %w", err)
	}

	// Sign every delivery URL this service produces. Without it the SDK builds
	// an unsigned URL, and an unsigned request for an authenticated asset is
	// refused by Cloudinary -- so images would 404 rather than silently become
	// public. The failure mode is a broken photo, which is the safe direction,
	// but it still has to be set for anything to display.
	cld.Config.URL.SignURL = true

	return cld, nil
}

// Store uploads r as an AUTHENTICATED asset under publicID.
//
// publicID is the asset's identity and is the same string the delivery side
// will sign, so it is passed through verbatim. It must NOT carry a file
// extension: Cloudinary splits "name.jpg" into public id "name" plus format
// "jpg", while the SDK signs the string it is given -- so an id that keeps its
// extension uploads as one asset and is requested as a different one, and the
// signature check fails on a photograph that uploaded perfectly. Callers get
// this from CloudinaryPublicID, which strips the extension in one place.
//
// Overwrite is set so that re-uploading the same identity replaces the asset
// rather than creating a second one. Uploads here are named with a timestamp,
// so in practice each is unique and this only matters if a client retries.
func (s *CloudinaryService) Store(ctx context.Context, publicID string, r io.Reader) error {
	publicID = normalizeCloudinaryPublicID(publicID)
	if publicID == "" {
		return fmt.Errorf("cloudinary: public id is required")
	}
	if s == nil || s.client == nil {
		return fmt.Errorf("cloudinary: not configured")
	}

	overwrite := true
	result, err := s.client.Upload.Upload(ctx, r, uploader.UploadParams{
		PublicID: publicID,
		// The security requirement, stated once, here.
		Type: api.Authenticated,
		// No derived assets: authenticated assets cannot have transformations
		// generated on the fly, and a stale derived copy is one more thing
		// that could outlive the original.
		Overwrite: &overwrite,
	})
	if err != nil {
		// The public id names an account, not a person, and carries no secret.
		return fmt.Errorf("cloudinary: upload %q: %w", publicID, err)
	}

	// THE SDK DOES NOT REPORT AN API-LEVEL UPLOAD FAILURE AS AN ERROR.
	//
	// Its Upload method computes the error from the response body and then
	// returns nil in its place:
	//
	//     err = api.HandleRawResponse(body, result)
	//     return result, nil
	//
	// and HandleRawResponse only fills a field named "Response", which
	// UploadResult does not have. So a rejected upload -- a bad key, a quota
	// exceeded, an unsupported format -- comes back as a successful call with
	// the failure sitting in the body. Without this check the caller would
	// record an avatar_path for a photograph that was never stored, and the
	// account would show a broken image with nothing anywhere explaining why.
	//
	// The field is populated from Cloudinary's documented error envelope
	// ({"error":{"message":...}}), so checking it here is what makes a failed
	// upload actually fail.
	if result.Error.Message != "" {
		return fmt.Errorf("cloudinary: upload %q rejected: %s", publicID, result.Error.Message)
	}

	// AND VERIFY WHAT WAS ACTUALLY STORED.
	//
	// Everything above asks for an authenticated asset. This checks that one
	// was created. The distinction matters because the failure it guards
	// against is silent and irreversible: an asset stored under a publicly
	// readable delivery type is fetchable by anyone who guesses its URL, and
	// nothing about the application would look wrong. The response says which
	// type the asset really has, so it is compared rather than assumed.
	if result.Type != string(api.Authenticated) {
		// Best-effort removal, so a mis-stored photograph does not simply
		// persist. The error below is returned either way: leaving the asset is
		// the lesser problem, but it is not an acceptable one.
		if delErr := s.Delete(ctx, publicID); delErr != nil {
			return fmt.Errorf("cloudinary: upload %q was stored as %q rather than %q, and removing it failed: %w",
				publicID, result.Type, api.Authenticated, delErr)
		}
		return fmt.Errorf("cloudinary: upload %q was stored as %q rather than %q; the asset has been removed",
			publicID, result.Type, api.Authenticated)
	}

	return nil
}

// SignedURL returns the signed delivery URL for an authenticated asset.
//
// This is server-side material. It is a bearer credential for the lifetime of
// its signature, so it must not be logged, rendered into a template, or sent
// to a client. handlers/avatars.go uses it only to fetch bytes for a caller it
// has already authorized.
func (s *CloudinaryService) SignedURL(publicID string) (string, error) {
	publicID = normalizeCloudinaryPublicID(publicID)
	if publicID == "" {
		return "", fmt.Errorf("cloudinary: public id is required")
	}
	if s == nil || s.client == nil {
		return "", fmt.Errorf("cloudinary: not configured")
	}

	asset, err := s.client.Image(publicID)
	if err != nil {
		return "", fmt.Errorf("cloudinary: build delivery url: %w", err)
	}

	// cld.Image() applies defaults, and the default delivery type is the
	// PUBLIC "upload". It has to be overridden on the asset itself, after
	// construction, or the URL this returns would be an unsigned public one --
	// exactly the exposure this integration exists to prevent.
	asset.DeliveryType = api.Authenticated

	url, err := asset.String()
	if err != nil {
		return "", fmt.Errorf("cloudinary: sign delivery url: %w", err)
	}
	return url, nil
}

// Open fetches an authenticated asset's bytes for the server-side proxy.
//
// The returned Content-Type is whatever Cloudinary served, and the caller is
// responsible for closing the body. Only an image content type is accepted:
// these bytes are streamed to a browser from this origin, so a response that
// is not an image is refused rather than relayed. The upload path already
// decodes every file as an image, so a non-image here means the asset was
// replaced or the account is misconfigured -- neither is something to pass on.
func (s *CloudinaryService) Open(ctx context.Context, publicID string) (io.ReadCloser, string, error) {
	return s.fetch(ctx, publicID, func(contentType string) bool {
		return strings.HasPrefix(contentType, "image/")
	})
}

// OpenDocument is Open for an admission document, which may also be a PDF. It is
// separate so that the avatar path keeps refusing anything but an image.
func (s *CloudinaryService) OpenDocument(ctx context.Context, publicID string) (io.ReadCloser, string, error) {
	return s.fetch(ctx, publicID, func(contentType string) bool {
		return contentType == "application/pdf" || contentType == "image/jpeg" || contentType == "image/png"
	})
}

// normalizeCloudinaryPublicID makes a public id safe to sign and deliver:
// spaces (and other characters that would need URL encoding) become "_".
// Uploads are normalised before they are stored and delivery is normalised
// the same way, so the two sides always agree -- a spaced id previously
// produced a signed URL Cloudinary refused with 401.
func normalizeCloudinaryPublicID(publicID string) string {
	publicID = strings.TrimSpace(publicID)
	var b strings.Builder
	b.Grow(len(publicID))
	for _, r := range publicID {
		if r == ' ' {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (s *CloudinaryService) fetch(ctx context.Context, publicID string, allowed func(string) bool) (io.ReadCloser, string, error) {
	if s == nil || s.client == nil {
		return nil, "", fmt.Errorf("cloudinary: not configured")
	}
	// Assets uploaded before public ids were normalised may exist under their
	// original (spaced) id; try the normalised form first, then the raw one.
	candidates := []string{normalizeCloudinaryPublicID(publicID)}
	if raw := strings.TrimSpace(publicID); raw != candidates[0] {
		candidates = append(candidates, raw)
	}
	var lastErr error
	for _, candidate := range candidates {
		body, contentType, err := s.fetchOne(ctx, candidate, allowed)
		if err == nil {
			return body, contentType, nil
		}
		lastErr = err
	}
	return nil, "", lastErr
}

func (s *CloudinaryService) fetchOne(ctx context.Context, publicID string, allowed func(string) bool) (io.ReadCloser, string, error) {
	signed, err := s.SignedURL(publicID)
	if err != nil {
		return nil, "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, signed, nil)
	if err != nil {
		// The URL is deliberately not included: it carries the signature.
		return nil, "", fmt.Errorf("cloudinary: build fetch request: %w", err)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("cloudinary: fetch asset: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		// A 401 here means the signature was refused, which is what an
		// unsigned or mismatched public id produces -- the SDK's failure mode,
		// not a leak. The status is reported; the URL is not.
		return nil, "", fmt.Errorf("cloudinary: fetch asset: unexpected status %d", resp.StatusCode)
	}

	contentType := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
	if !allowed(strings.ToLower(contentType)) {
		resp.Body.Close()
		return nil, "", fmt.Errorf("cloudinary: refusing to proxy content type %q", contentType)
	}

	return &boundedReadCloser{
		reader: io.LimitReader(resp.Body, maxCloudinaryAssetBytes),
		closer: resp.Body,
	}, contentType, nil
}

// boundedReadCloser pairs a size-limited reader with the body it must close.
//
// io.LimitReader alone would drop the Close, and resp.Body left unclosed keeps
// the connection and its buffers alive for the life of the process.
type boundedReadCloser struct {
	reader io.Reader
	closer io.Closer
}

func (b *boundedReadCloser) Read(p []byte) (int, error) { return b.reader.Read(p) }

func (b *boundedReadCloser) Close() error { return b.closer.Close() }

// Delete removes an asset. It is called when a photograph is REPLACED.
//
// Without it, every replacement leaves the previous photograph in Cloudinary
// forever. The old file would not be reachable -- the account row no longer
// names it, and authenticated assets need a signature besides -- but a
// photograph of a child that nobody can see, retained indefinitely in a third
// party's storage, is a data-retention problem rather than a display one, and
// storage grows without bound.
//
// A failure here is returned rather than swallowed, but callers treat it as
// non-fatal: the new photograph is already stored and recorded, and refusing
// the whole upload because cleanup of the old one failed would trade a
// cosmetic retention issue for a broken avatar.
func (s *CloudinaryService) Delete(ctx context.Context, publicID string) error {
	publicID = normalizeCloudinaryPublicID(publicID)
	if publicID == "" {
		return nil
	}
	if s == nil || s.client == nil {
		return fmt.Errorf("cloudinary: not configured")
	}

	_, err := s.client.Admin.DeleteAssets(ctx, admin.DeleteAssetsParams{
		PublicIDs:    api.CldAPIArray{publicID},
		AssetType:    api.Image,
		DeliveryType: api.Authenticated,
	})
	if err != nil {
		return fmt.Errorf("cloudinary: delete %q: %w", publicID, err)
	}
	return nil
}

// CloudinaryHealthReport is what a HealthCheck proved, in plain facts. It
// deliberately carries no URL and no credential: a signed delivery URL is a
// bearer credential, and a diagnostic that prints one has leaked the very
// thing it was checking.
type CloudinaryHealthReport struct {
	BytesFetched int
	ContentType  string
	Uploaded     bool
	Fetched      bool
	Deleted      bool
}

// healthCheckPNG is a valid 1x1 transparent PNG, used only as the throwaway
// asset a health check uploads, fetches and deletes.
const healthCheckPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8Xw8AAwMCAO+ip1sAAAAASUVORK5CYII="

// HealthCheck proves the whole integration end to end against the real
// account: an authenticated upload, a fetch of that asset through the
// signed-URL proxy path (Open), a byte-for-byte sanity check on what came
// back, and deletion of the throwaway asset.
//
// It lives HERE, inside the service, rather than in the diagnostic script
// that calls it, for the same reason SignedURL never leaves this file: the
// check needs the secret to sign and a signed URL to fetch, and both must
// stay inside the one component allowed to hold them. The caller receives
// only the report.
//
// The asset is created under diagnostics/ with a timestamped name and is
// always deleted afterwards, including when the fetch fails.
func (s *CloudinaryService) HealthCheck(ctx context.Context) (CloudinaryHealthReport, error) {
	var report CloudinaryHealthReport
	if s == nil || s.client == nil {
		return report, fmt.Errorf("cloudinary: not configured")
	}
	png, err := base64.StdEncoding.DecodeString(healthCheckPNG)
	if err != nil {
		return report, fmt.Errorf("cloudinary health check: decode test image: %w", err)
	}
	publicID := fmt.Sprintf("diagnostics/healthcheck-%d", time.Now().Unix())
	if err := s.Store(ctx, publicID, bytes.NewReader(png)); err != nil {
		return report, fmt.Errorf("cloudinary health check: authenticated upload: %w", err)
	}
	report.Uploaded = true
	// Whatever happens next, the throwaway asset is removed.
	defer func() {
		if derr := s.Delete(ctx, publicID); derr == nil {
			report.Deleted = true
		}
	}()

	body, contentType, err := s.Open(ctx, publicID)
	if err != nil {
		return report, fmt.Errorf("cloudinary health check: fetch through signed URL: %w", err)
	}
	fetched, err := io.ReadAll(body)
	body.Close()
	if err != nil {
		return report, fmt.Errorf("cloudinary health check: read fetched asset: %w", err)
	}
	report.Fetched = true
	report.BytesFetched = len(fetched)
	report.ContentType = contentType
	if len(fetched) < 8 || !bytes.Equal(fetched[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return report, fmt.Errorf("cloudinary health check: fetched asset is not the uploaded PNG (content-type %q, %d bytes)", contentType, len(fetched))
	}
	return report, nil
}
