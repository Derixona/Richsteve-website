package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tests in this file are static guards on the Go source itself, and they
// exist because the runtime tests cannot cover the failure they are aimed at.
//
// Every runtime test here drives CloudinaryService through its own API. That
// proves the service keeps its promises, but it cannot prove the service is the
// only thing making them. A handler could pick up the API secret directly, or a
// page could be handed a signed URL, and every runtime test would still pass --
// the exposure would live outside the code under test.
//
// So these assert the shape of the source: who may read the secret, who may
// hold a signed URL, and which delivery type this package is allowed to name.

// goSourceFiles returns every .go file under root, skipping vendor trees.
func goSourceFiles(t *testing.T, root string) []string {
	t.Helper()

	var found []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == "vendor" || info.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".go") {
			found = append(found, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	if len(found) == 0 {
		t.Fatalf("no Go files found under %s -- this test is looking in the "+
			"wrong place and would pass vacuously", root)
	}
	return found
}

// TestTheAPISecretIsNamedInExactlyOneFile keeps the secret's blast radius at one
// file.
//
// CLOUDINARY_API_SECRET is the credential that mints delivery signatures. Held
// by anyone else it does not merely authorise an upload -- it authorises
// SIGNING, which is the ability to fetch every photograph in the account,
// forever. Reading it in one place means there is one function to audit and one
// place it could be logged from.
//
// The check is on the literal string rather than the identifier, because the
// identifier is unexported and the literal is what actually reaches the
// environment.
func TestTheAPISecretIsNamedInExactlyOneFile(t *testing.T) {
	// "../" is the backend module root: this test's working directory is
	// backend/services.
	const wantFile = "cloudinary_service.go"

	var naming []string
	for _, path := range goSourceFiles(t, "..") {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if strings.Contains(string(source), `"`+envCloudinaryAPISecret+`"`) {
			naming = append(naming, filepath.ToSlash(path))
		}
	}

	if len(naming) != 1 || filepath.Base(naming[0]) != wantFile {
		t.Errorf("the Cloudinary API secret is named in %v.\n"+
			"Expected exactly one file, services/%s. The secret may be held by "+
			"exactly one component, because holding it is the ability to sign a "+
			"delivery URL for any asset in the account -- so a second reader is "+
			"a second way for every photograph of every student to be fetched, "+
			"not just a second place it could leak from.", naming, wantFile)
	}
}

// TestOnlyTheProxyHoldsASignedDeliveryURL confines the credential to the one
// component that is allowed to hold it.
//
// SignedURL returns a bearer credential. The design depends on it never
// travelling further than the function that fetches the bytes: handlers call
// Open, which signs and fetches inside the service, and the URL is discarded
// with the response. A handler calling SignedURL itself would be holding a
// credential it has no safe use for -- every plausible next step from there is
// either rendering it into a page or redirecting the browser to it, and both
// hand the credential to the client.
//
// So the only non-test caller permitted is Open, in this package.
func TestOnlyTheProxyHoldsASignedDeliveryURL(t *testing.T) {
	for _, path := range goSourceFiles(t, "..") {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}

		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}

		for i, line := range strings.Split(string(source), "\n") {
			if !strings.Contains(line, "SignedURL") {
				continue
			}
			// The declaration, its doc comment, and the one call inside Open.
			if strings.Contains(line, "func (s *CloudinaryService) SignedURL") ||
				strings.HasPrefix(strings.TrimSpace(line), "//") ||
				strings.Contains(line, "s.SignedURL(") {
				continue
			}
			t.Errorf("%s:%d references SignedURL outside the service:\n\t%s\n"+
				"A signed URL is a bearer credential -- valid until it expires "+
				"and good for anyone it reaches. It must not outlive the fetch "+
				"inside Open. If a handler needs the bytes, call Open; if it "+
				"needs the URL, that is the exposure this design exists to "+
				"prevent.", path, i+1, strings.TrimSpace(line))
		}
	}
}

// TestNoProductionCodeNamesThePublicDeliveryType is the static half of the
// authenticated-only requirement.
//
// services/cloudinary_service_test.go proves on the wire that an upload goes
// out as type=authenticated. This proves the source has no route back to the
// other one: api.Upload is Cloudinary's default and it is world-readable, so
// naming it anywhere in production code would be the first step of the "fix"
// that must never be made.
//
// The instruction this encodes is explicit and worth restating where someone
// about to break it will read it: if images fail to display, the fault is in
// the SIGNING, and the answer is to fix the signing. Switching a student's
// photograph to a public delivery type makes the symptom disappear by
// publishing the photograph, and it would be the single worst change in this
// repository.
//
// Test files are skipped so that this file may discuss the constant it forbids.
func TestNoProductionCodeNamesThePublicDeliveryType(t *testing.T) {
	// The whole backend, not just this package: a handler reaching for the
	// public type would be the same exposure from a different file.
	for _, path := range goSourceFiles(t, "..") {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for i, line := range strings.Split(string(source), "\n") {
			// api.Upload is the delivery-type constant. It is deliberately
			// distinguished from the unrelated api.UploadPrefix config field
			// and from method calls like client.Upload.Upload, which contain
			// neither the "api.Upload" token nor a delivery type.
			if !strings.Contains(line, "api.Upload") || strings.Contains(line, "api.UploadPrefix") {
				continue
			}
			t.Errorf("%s:%d names the public delivery type:\n\t%s\n"+
				"\"upload\" is world-readable, and these are photographs of "+
				"students. Authenticated assets are the requirement, not a "+
				"preference; if delivery is broken, fix the signing instead.",
				path, i+1, strings.TrimSpace(line))
		}
	}
}
