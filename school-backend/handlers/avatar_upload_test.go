package handlers

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"testing"
)

// samplePNG returns the bytes of a small, genuinely valid PNG.
func samplePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := 0; x < 8; x++ {
		for y := 0; y < 8; y++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 30), G: uint8(y * 30), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode sample png: %v", err)
	}
	return buf.Bytes()
}

// fakeUpload adapts a byte slice to the multipart.File interface so the
// validator can be exercised without building a whole HTTP request.
type fakeUpload struct{ *bytes.Reader }

func (fakeUpload) Close() error { return nil }

func newFakeUpload(data []byte) multipart.File {
	return fakeUpload{bytes.NewReader(data)}
}

// TestValidateAvatarFileRewinds is the regression test for a corrupted-upload
// bug: validateAvatarFile sniffs 512 bytes and then decodes the image header,
// which advances the reader. Every caller streams the same file to disk with
// io.Copy straight afterwards, so if the reader is not rewound the saved file
// is missing its header and will not open as an image.
func TestValidateAvatarFileRewinds(t *testing.T) {
	original := samplePNG(t)
	file := newFakeUpload(original)

	if err := validateAvatarFile(file, "passport.png"); err != nil {
		t.Fatalf("valid png rejected: %v", err)
	}

	// This mirrors exactly what the handlers do after validating.
	saved, err := io.ReadAll(file)
	if err != nil {
		t.Fatalf("read after validate: %v", err)
	}

	if len(saved) != len(original) {
		t.Fatalf("saved file is truncated: got %d bytes, want %d", len(saved), len(original))
	}
	if !bytes.Equal(saved, original) {
		t.Fatal("saved bytes differ from the uploaded bytes")
	}
	if _, _, err := image.Decode(bytes.NewReader(saved)); err != nil {
		t.Fatalf("saved file is not a decodable image: %v", err)
	}
}

func TestValidateAvatarFileRejections(t *testing.T) {
	valid := samplePNG(t)

	cases := []struct {
		name     string
		filename string
		data     []byte
	}{
		{"unsupported extension", "passport.svg", valid},
		{"executable renamed as an image", "passport.png", []byte("MZ\x90\x00\x03not an image at all")},
		{"empty file", "passport.png", nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateAvatarFile(newFakeUpload(tc.data), tc.filename); err == nil {
				t.Fatal("expected the upload to be rejected, but it was accepted")
			}
		})
	}
}

// TestEnvPasswordHashPrefersPlain documents the admin credential lookup order:
// the plain environment variable wins, and the base64 form is the fallback for
// hosting dashboards that mangle the "$" characters in a bcrypt hash. Neither
// value is ever embedded in the binary or sent to the browser.
func TestEnvPasswordHashPrefersPlain(t *testing.T) {
	t.Setenv("TEST_HASH_PLAIN", "$2a$10$plainvalue")
	t.Setenv("TEST_HASH_B64", "JDJhJDEwJGJhc2U2NHZhbHVl") // "$2a$10$base64value"

	if got := envPasswordHash("TEST_HASH_PLAIN", "TEST_HASH_B64"); got != "$2a$10$plainvalue" {
		t.Fatalf("plain hash should win: got %q", got)
	}

	t.Setenv("TEST_HASH_PLAIN", "")
	if got := envPasswordHash("TEST_HASH_PLAIN", "TEST_HASH_B64"); got != "$2a$10$base64value" {
		t.Fatalf("base64 fallback not decoded: got %q", got)
	}

	t.Setenv("TEST_HASH_B64", "")
	if got := envPasswordHash("TEST_HASH_PLAIN", "TEST_HASH_B64"); got != "" {
		t.Fatalf("unconfigured hash should be empty: got %q", got)
	}
}
