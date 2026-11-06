package main

import (
	"os"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"school-backend/helpers"
)

// TestMain lowers the bcrypt work factor for this package's test binary only.
//
// The sign-in tests in this package verify passwords the way the application
// does, so they pay the production cost of a bcrypt comparison -- about a second
// each, and roughly thirteen times that under the race detector, where the
// instrumented blowfish inner loop is where the whole run's time goes. Left at
// cost 14 the round-trip tests alone add most of a minute to the suite, and a
// -race run of it can run out the clock rather than report anything.
//
// This is a seam, not a weakening: it is set once here, before any test
// goroutine exists, and the helpers package's own tests assert that the cost the
// SHIPPED code hashes passwords at is still DefaultBcryptCost. What is being
// made cheap is the test's own verification, never the application's hashing --
// helpers.SetBcryptCostForTesting has no configuration path, so nothing outside
// a test binary can reach it.
func TestMain(m *testing.M) {
	os.Setenv("APP_ENV", helpers.EnvTest)
	restore := helpers.SetBcryptCostForTesting(bcrypt.MinCost)
	code := m.Run()
	restore()
	os.Exit(code)
}
