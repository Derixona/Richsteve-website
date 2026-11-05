// Command integration-check exercises a REAL external account, for the staging checks a
// mock cannot replace. See docs/production-remediation/PHASE31_34_*_CHECKLIST.md.
//
// It only uses synthetic content, never a student's document. It takes credentials from
// the process environment, so what it talks to is what you exported. It refuses to run
// without INTEGRATION_CHECK_AUTHORIZED=yes, and the Paystack check refuses live keys.
//
//	INTEGRATION_CHECK_AUTHORIZED=yes go run ./cmd/integration-check cloudinary
//	INTEGRATION_CHECK_AUTHORIZED=yes go run ./cmd/integration-check brevo you@example.org
//	INTEGRATION_CHECK_AUTHORIZED=yes go run ./cmd/integration-check paystack you@example.org
//
// Run it from a directory with no .env file: the mailer loads one from the working
// directory, and this tool should only see what you deliberately exported.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"school-backend/email"
	"school-backend/helpers"
	"school-backend/services"
)

// One-pixel PNG and a minimal PDF: obviously not anybody's document.
var (
	checkPNG = []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x60, 0x60, 0x60, 0x60,
		0x00, 0x00, 0x00, 0x05, 0x00, 0x01, 0xa5, 0xf6, 0x45, 0x40, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45,
		0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
	checkPDF = []byte("%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 72 72]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n")
)

func authorize(getenv func(string) string) error {
	if getenv("INTEGRATION_CHECK_AUTHORIZED") != "yes" {
		return errors.New("refusing to run: this contacts a real external account. Get authorization, then set INTEGRATION_CHECK_AUTHORIZED=yes")
	}
	return nil
}

// refuseLivePaystack keeps this tool from ever creating a transaction on live keys.
func refuseLivePaystack(secret string) error {
	if !strings.HasPrefix(strings.TrimSpace(secret), "sk_test_") {
		return errors.New("refusing to run: PAYSTACK_SECRET_KEY is not a sk_test_ key")
	}
	return nil
}

func initializePaystack(payer string, amountKobo int64, reference, callbackURL string) (string, error) {
	authorizationURL, _, err := services.NewPaystackService().InitializeTransaction(payer, amountKobo, reference, callbackURL, map[string]interface{}{"purpose": "integration-check"})
	return authorizationURL, err
}

func randomID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func checkCloudinary(ctx context.Context) error {
	svc, err := services.NewCloudinaryServiceFromEnv()
	if err != nil {
		return err
	}
	if svc == nil {
		return errors.New("CLOUDINARY_* variables are not set")
	}
	run := "integration-check/" + randomID()
	for _, asset := range []struct {
		name, wantType string
		content        []byte
		open           func(context.Context, string) (io.ReadCloser, string, error)
	}{
		{"image", "image/png", checkPNG, svc.Open},
		{"pdf", "application/pdf", checkPDF, svc.OpenDocument},
	} {
		id := run + "/" + asset.name
		if err := svc.Store(ctx, id, bytes.NewReader(asset.content)); err != nil {
			return fmt.Errorf("%s: upload as authenticated: %w", asset.name, err)
		}
		fmt.Printf("PASS %s stored as an authenticated asset\n", asset.name)

		fetched, contentType, openErr := asset.open(ctx, id)
		if openErr == nil {
			got, readErr := io.ReadAll(fetched)
			fetched.Close()
			switch {
			case readErr != nil:
				openErr = readErr
			case contentType != asset.wantType:
				openErr = fmt.Errorf("delivered as %q, want %q", contentType, asset.wantType)
			case !bytes.Equal(got, asset.content):
				openErr = errors.New("delivered bytes differ from what was uploaded")
			}
		}
		if openErr != nil {
			_ = svc.Delete(ctx, id)
			return fmt.Errorf("%s: signed delivery failed (for a PDF, check Settings > Security > PDF and ZIP files delivery): %w", asset.name, openErr)
		}
		fmt.Printf("PASS %s fetched through a signed URL, bytes match\n", asset.name)

		if err := svc.Delete(ctx, id); err != nil {
			return fmt.Errorf("%s: delete: %w", asset.name, err)
		}
		if body, _, err := asset.open(ctx, id); err == nil {
			body.Close()
			fmt.Printf("WARN %s still fetchable just after delete; a CDN copy can outlive it briefly. Re-check in a few minutes\n", asset.name)
		} else {
			fmt.Printf("PASS %s deleted and no longer fetchable\n", asset.name)
		}
	}
	return nil
}

func checkBrevo(to string) error {
	if strings.TrimSpace(to) == "" {
		return errors.New("name the recipient: integration-check brevo you@example.org")
	}
	if err := email.SendEmail(to, "Richsteve Academy integration check", "This is a test message from the integration check. It carries no account information."); err != nil {
		return err
	}
	fmt.Printf("PASS the provider accepted a message for %s. Accepted is not delivered: confirm it arrived, and check SPF/DKIM/DMARC in its headers\n", to)
	return nil
}

func checkPaystack(payer string) error {
	if err := refuseLivePaystack(os.Getenv("PAYSTACK_SECRET_KEY")); err != nil {
		return err
	}
	if strings.TrimSpace(payer) == "" {
		return errors.New("name the test payer's email: integration-check paystack you@example.org")
	}
	baseURL := helpers.PublicBaseURL()
	if baseURL == "" {
		return errors.New("APP_BASE_URL is not set")
	}
	reference := "INTEGRATION-CHECK-" + strings.ToUpper(randomID())
	const amountKobo = 10000
	checkoutURL, err := initializePaystack(payer, amountKobo, reference, baseURL+"/student/payment")
	if err != nil {
		return err
	}
	fmt.Printf("PASS test transaction initialized\n  reference: %s\n  checkout:  %s\nComplete it in a browser with a Paystack test card, then check the verify step in the drill.\n", reference, checkoutURL)
	return nil
}

func run(args []string, getenv func(string) string) error {
	if err := authorize(getenv); err != nil {
		return err
	}
	if len(args) == 0 {
		return errors.New("usage: integration-check cloudinary | brevo <to> | paystack <payer>")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	target := ""
	if len(args) > 1 {
		target = args[1]
	}
	switch args[0] {
	case "cloudinary":
		return checkCloudinary(ctx)
	case "brevo":
		return checkBrevo(target)
	case "paystack":
		return checkPaystack(target)
	}
	return fmt.Errorf("unknown check %q", args[0])
}

func main() {
	if err := run(os.Args[1:], os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL", err)
		os.Exit(1)
	}
}
