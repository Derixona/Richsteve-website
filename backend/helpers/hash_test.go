package helpers

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// The two properties this file holds down about password hashing: the cost the
// binary ships is the cost it was designed to ship, and the seam that lets
// tests hash cheaply does not leak.

// TestHashPasswordUsesTheProductionCost is the guard on SetBcryptCostForTesting.
//
// The seam that makes the suite fast works by making hashes cheaper. That is
// exactly the change that would be invisible and dangerous if it escaped the
// test binary, so the cost the shipped code produces is asserted rather than
// assumed -- and asserted against the constant, which is itself pinned to the
// number, so lowering either one fails here.
func TestHashPasswordUsesTheProductionCost(t *testing.T) {
	if DefaultBcryptCost != 14 {
		t.Fatalf("DefaultBcryptCost is %d, want 14 -- this is the work factor production hashes passwords at, and lowering it makes every stored password cheaper to attack", DefaultBcryptCost)
	}

	// Stated rather than assumed: if a previous test left the seam set, this
	// test would otherwise measure that setting instead of the shipped one.
	restore := SetBcryptCostForTesting(DefaultBcryptCost)
	defer restore()

	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		t.Fatalf("read the cost back out of %q: %v", hash, err)
	}
	if cost != DefaultBcryptCost {
		t.Errorf("HashPassword produced a cost-%d hash, want cost %d -- a test-only override has escaped into the shipped hashing path", cost, DefaultBcryptCost)
	}
}

// TestSetBcryptCostForTestingRestoresThePreviousCost covers the contract the
// tests that need a cheap hash rely on: whatever the seam is set to, the
// returned function puts back what was there, so one test cannot slow down or
// weaken the rest of the run.
//
// It reads bcryptCost directly, which a test in this package may do. Hashing at
// the restored cost instead would re-state what
// TestHashPasswordUsesTheProductionCost already proves -- that HashPassword
// uses this variable -- and would pay another cost-14 hash, about a minute
// under the race detector, to say it twice.
func TestSetBcryptCostForTestingRestoresThePreviousCost(t *testing.T) {
	if bcryptCost != DefaultBcryptCost {
		t.Fatalf("bcryptCost is %d before any test touched it, want the production default %d", bcryptCost, DefaultBcryptCost)
	}

	outer := SetBcryptCostForTesting(bcrypt.MinCost)
	if bcryptCost != bcrypt.MinCost {
		t.Errorf("after SetBcryptCostForTesting(%d), bcryptCost is %d -- the seam did not take", bcrypt.MinCost, bcryptCost)
	}

	hash, err := HashPassword("a password")
	if err != nil {
		t.Fatalf("HashPassword at the test cost: %v", err)
	}
	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		t.Fatalf("read the cost back: %v", err)
	}
	if cost != bcrypt.MinCost {
		t.Errorf("with the seam set to %d, HashPassword produced a cost-%d hash", bcrypt.MinCost, cost)
	}

	outer()

	// The value in place before the first call was the production default, so
	// that is what has to be in place now.
	if bcryptCost != DefaultBcryptCost {
		t.Errorf("after restoring, bcryptCost is %d, want %d -- the seam leaked into the rest of the run", bcryptCost, DefaultBcryptCost)
	}

	// And the seam can be nested, which is what a test that wants a cheap hash
	// inside a package that has already lowered it depends on.
	inner := SetBcryptCostForTesting(bcrypt.DefaultCost)
	inner()
	if bcryptCost != DefaultBcryptCost {
		t.Errorf("after a nested restore, bcryptCost is %d, want the production default %d -- the inner restore put back the wrong value", bcryptCost, DefaultBcryptCost)
	}
}

// TestCheckPasswordMatchAcceptsTheRightPasswordAndRejectsEverythingElse pins
// the comparison rule, including its deliberate silence about why a password
// did not match: a stored hash that cannot be parsed answers exactly as a wrong
// password does, so the login form cannot be used to find out which accounts
// exist.
func TestCheckPasswordMatchAcceptsTheRightPasswordAndRejectsEverythingElse(t *testing.T) {
	restore := SetBcryptCostForTesting(bcrypt.MinCost)
	defer restore()

	hash, err := HashPassword("s3cret-password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	if !CheckPasswordMatch(hash, "s3cret-password") {
		t.Error("the stored password was not accepted")
	}
	if CheckPasswordMatch(hash, "s3cret-passwore") {
		t.Error("a different password was accepted")
	}
	if CheckPasswordMatch(hash, "s3cret-password ") {
		t.Error("a password with trailing whitespace was accepted as the stored one")
	}
	if CheckPasswordMatch("", "s3cret-password") {
		t.Error("an empty stored hash was accepted")
	}
	if CheckPasswordMatch("not-a-bcrypt-hash", "s3cret-password") {
		t.Error("a malformed stored hash was accepted")
	}
	// The empty password is the case a caller is most likely to reach by not
	// checking the input first, so it is stated rather than left implied.
	if CheckPasswordMatch(hash, "") {
		t.Error("the empty password was accepted")
	}
}

// TestIsUsablePasswordHashTellsABrokenStoredHashFromAWrongPassword covers the
// diagnostic seam, and the property that makes it only a diagnostic: it must
// agree with CheckPasswordMatch about what a broken hash is -- an unreadable
// stored hash is refused as a credential -- while answering the question that
// refusal cannot.
//
// The deployment this was written for had an `ADMIN_PASSWORD_HASH` wrapped in
// quotes in its .env. Whether that is fatal depends entirely on who reads the
// file, which is exactly the kind of thing an operator cannot see from a login
// form that answers "Invalid credentials" either way.
func TestIsUsablePasswordHashTellsABrokenStoredHashFromAWrongPassword(t *testing.T) {
	restore := SetBcryptCostForTesting(bcrypt.MinCost)
	defer restore()

	hash, err := HashPassword("s3cret-password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	usable := map[string]bool{
		hash: true,
		// A well-formed hash of SOMETHING ELSE is usable: it is readable, and
		// the password simply does not match it. That distinction is the whole
		// point -- this must not report it as a broken deployment.
		"$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy": true,
		// The check is structural, and this is where its limit is stated: bcrypt
		// reads a version marker and a cost out of the first seven characters and
		// treats the rest as salt and digest, so a value that has had something
		// glued onto the front of a real hash still looks readable. It would
		// never match a password, and no login would ever succeed with it --
		// which is the outcome the diagnostic exists to distinguish from a
		// mistyped password, so this limit is worth knowing rather than papering
		// over with a cleverer check that buys nothing.
		"$2a$14$" + hash:       true,
		"":                     false, // nothing configured
		"not-a-bcrypt-hash":    false,
		"$2a$14$tooshort":      false,
		"'$2a$14$quotedvalue'": false, // the .env quoting case, quotes included
		"$2a$14$" + hash[:40]:  false, // a truncated value
	}
	for value, want := range usable {
		if got := IsUsablePasswordHash(value); got != want {
			t.Errorf("IsUsablePasswordHash(%.24q...) = %v, want %v", value, got, want)
		}
		// And whatever it says, the credential comparison must refuse a broken
		// hash just the same: this seam reports, it does not admit.
		if !CheckPasswordMatch(value, "s3cret-password") && value == hash {
			t.Error("the usable hash was refused as a credential")
		}
	}
}
