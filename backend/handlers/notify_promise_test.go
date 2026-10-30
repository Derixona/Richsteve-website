package handlers

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestNotifyModalPromisesSettle runs the real frontend/static/js/notify.js
// under a minimal DOM shim and asserts that confirmAction and showModal settle
// when their footer buttons are clicked.
//
// This is a behavioural test rather than a source scan, because the bug it
// guards against was invisible to reading the file in isolation: createModal
// calls options.onClose(value), and the promise resolvers were gated on a
// `settled` flag that the click handlers set *before* calling close(). Every
// footer button therefore closed the modal without ever resolving, so
//
//	const confirmed = await window.confirmAction({...})
//	if (!confirmed) return;
//
// never returned and the fetch beneath it never ran. The visible symptom was
// not an error but silence: every Delete button in the dashboard -- teachers,
// students, parents, fees, payments -- did nothing at all, with no toast and
// no console error, because the click handler never reached its try block.
//
// The harness skips (rather than fails) when node is unavailable, so the Go
// suite stays runnable without a JavaScript toolchain.
func TestNotifyModalPromisesSettle(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping notify.js behaviour check")
	}

	script := filepath.Join("testdata", "notify_confirm_test.js")
	target := filepath.Join("..", "..", "frontend", "static", "js", "notify.js")
	if _, err := os.Stat(target); os.IsNotExist(err) {
		t.Skip("legacy notify.js removed")
	}

	out, err := exec.Command(node, script, target).CombinedOutput()
	if err != nil {
		t.Fatalf("notify.js modal promises did not settle: %v\n%s", err, out)
	}
	t.Logf("%s", out)
}
