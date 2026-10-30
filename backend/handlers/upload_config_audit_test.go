package handlers

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestPartialCloudinaryConfigurationDoesNotSilentlyWriteLocalFiles(t *testing.T) {
	reset := func() { cloudinaryOnce = sync.Once{}; cloudinaryService = nil; cloudinaryErr = nil }
	reset()
	t.Cleanup(reset)
	// The service constructor already tests partial environment configuration.
	// Exercise the storage caller with its cached constructor error.
	cloudinaryOnce.Do(func() { cloudinaryErr = errors.New("partial storage configuration") })
	t.Setenv("UPLOAD_ROOT", t.TempDir())
	path, err := StoreUpload(context.Background(), "avatars", "audit.png", strings.NewReader("synthetic"))
	if err == nil || path != "" {
		t.Fatal("partial cloud configuration reported a successful local upload")
	}
}
