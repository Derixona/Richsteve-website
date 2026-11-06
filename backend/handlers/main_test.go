package handlers

import (
	"os"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"school-backend/helpers"
)

// TestMain lowers the bcrypt work factor for this package's tests.
//
// WHY. helpers.HashPassword hashes at cost 14, which is roughly a second of CPU
// -- a deliberate production choice, since it is what makes a stolen hash
// expensive to attack. This suite drives the handlers that hash: registering a
// student, approving an application, creating a parent, setting a password.
// Each of those pays that second, and under the race detector each pays about
// thirteen of them, because the instrumented blowfish inner loop is where a
// -race run spends its time.
//
// The cost of not doing this is not a slower suite, it is a failing one. The
// handlers package ran 783s under -race against go test's default 600s timeout,
// and the run died on the clock mid-test with no data race anywhere in its
// output -- a red build that says nothing about the code. The same suite passes
// in about 60s with the work factor lowered here.
//
// WHAT IT DOES NOT DO. It does not change what production hashes at. The seam
// defaults to helpers.DefaultBcryptCost, and helpers' own tests assert that
// default IS the shipped cost -- see TestHashPasswordUsesTheProductionCost.
// This sets it for one test binary's lifetime and restores it before exiting.
//
// WHY HERE AND NOT IN EACH TEST. bcryptCost is a single package-level value.
// Writing it from inside a test would race every other test that hashes, and
// would leave the whole run at whichever cost the last test happened to set.
// Setting it once before m.Run means it is written before any test goroutine
// exists and read-only for the rest of the run.
func TestMain(m *testing.M) {
	// Tests that store uploads write to a temporary local root, which is only allowed
	// in an explicitly local environment. A test of the deployed behaviour sets its own.
	os.Setenv("APP_ENV", helpers.EnvTest)
	restore := helpers.SetBcryptCostForTesting(bcrypt.MinCost)
	code := m.Run()
	restore()
	os.Exit(code)
}
