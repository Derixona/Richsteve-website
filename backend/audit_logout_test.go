package main

import (
	"os"
	"os/exec"
	"testing"
)

func TestBrowserLogoutFailureKeepsRevocationRetryAvailable(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node required for logout JavaScript regression")
	}
	if _, err := os.Stat("../frontend/templates/dashboard-layout.html"); os.IsNotExist(err) {
		t.Skip("legacy template removed -- logout is handled by React")
	}
	out, err := exec.Command("node", "audit_logout.cjs").CombinedOutput()
	if err != nil {
		t.Fatalf("logout regression: %v: %s", err, out)
	}
}
