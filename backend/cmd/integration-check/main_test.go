package main

import (
	"strings"
	"testing"
)

// Nothing here reaches a network: every case stops at a guard.
func TestItRefusesToRunWithoutAuthorization(t *testing.T) {
	for _, value := range []string{"", "no", "true", "YES"} {
		err := run([]string{"cloudinary"}, func(string) string { return value })
		if err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("INTEGRATION_CHECK_AUTHORIZED=%q: %v", value, err)
		}
	}
}

func TestItNeverUsesLivePaystackKeys(t *testing.T) {
	for _, key := range []string{"", "sk_live_abc", "pk_test_abc", "anything"} {
		if err := refuseLivePaystack(key); err == nil {
			t.Errorf("key %q was accepted", key)
		}
	}
	if err := refuseLivePaystack("sk_test_abc"); err != nil {
		t.Errorf("a test key was refused: %v", err)
	}
}

func TestPaystackCheckStopsBeforeTheNetworkOnALiveKey(t *testing.T) {
	t.Setenv("PAYSTACK_SECRET_KEY", "sk_live_abc")
	err := run([]string{"paystack", "x@example.org"}, func(k string) string {
		if k == "INTEGRATION_CHECK_AUTHORIZED" {
			return "yes"
		}
		return ""
	})
	if err == nil || !strings.Contains(err.Error(), "sk_test_") {
		t.Fatalf("got %v", err)
	}
}

func TestSyntheticFilesAreTheTypesTheyClaim(t *testing.T) {
	if !strings.HasPrefix(string(checkPDF), "%PDF-") || checkPNG[1] != 'P' {
		t.Fatal("the synthetic fixtures are wrong")
	}
}
