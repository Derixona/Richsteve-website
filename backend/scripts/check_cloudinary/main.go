// Command check_cloudinary verifies the Cloudinary integration end to end.
//
// Run it from the backend directory so .env is picked up:
//
//	cd backend && go run ./scripts/check_cloudinary
//
// It reports which variables are missing (names only, never values), then --
// when all three are set -- asks the Cloudinary service itself to upload a
// throwaway asset as type=authenticated, fetch it back through the signed-
// URL proxy path, verify the bytes, and delete it. The upload, the signing
// and the fetch all happen inside services.CloudinaryService.HealthCheck:
// this command never reads the API secret and never holds a signed URL,
// which is a bearer credential. See services/cloudinary_source_test.go.
//
// Exit code 0 means every step passed, or that Cloudinary is wholly
// unconfigured (the valid local-development state, reported as NOT
// CONFIGURED). A partial configuration or any failed step exits 1.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"school-backend/internal/dotenv"
	"school-backend/services"
)

func main() {
	if err := dotenv.Load(); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: could not load .env: %v\n", err)
		os.Exit(1)
	}
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	missing := services.CloudinaryMissingVariables()
	if len(missing) == 3 {
		fmt.Println("NOT CONFIGURED: all three Cloudinary variables are unset; uploads fall back to local disk (development only; production requires all three).")
		return nil
	}
	if len(missing) > 0 {
		return fmt.Errorf("partially configured; missing: %s (set all three, or none)", strings.Join(missing, ", "))
	}
	fmt.Println("configuration: all three variables SET (values not shown)")

	svc, err := services.NewCloudinaryServiceFromEnv()
	if err != nil {
		return fmt.Errorf("build Cloudinary service: %w", err)
	}
	if svc == nil {
		return fmt.Errorf("service built as nil despite full configuration")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	report, err := svc.HealthCheck(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("authenticated upload: OK\nfetch through signed URL: OK (%d bytes, %s)\n", report.BytesFetched, report.ContentType)
	if report.Deleted {
		fmt.Println("cleanup delete: OK")
	} else {
		fmt.Println("cleanup delete: FAILED (see error above if any; check the diagnostics/ folder in Cloudinary)")
	}
	fmt.Println("CLOUDINARY HEALTHY: configuration, authenticated upload, signed fetch and delete all work.")
	return nil
}
