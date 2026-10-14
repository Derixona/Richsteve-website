package helpers

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// DefaultBcryptCost is the work factor passwords are hashed at in production.
//
// It is exported so a test can assert that the cost the binary actually ships
// has not been lowered by accident. The seam below exists to make the test
// suite fast; the number below is the thing that must not quietly change, and
// the only way to state that in a test is to be able to name it.
const DefaultBcryptCost = 14

// bcryptCost is the work factor HashPassword uses.
//
// A variable rather than the literal, so the test suite can hash cheaply. Cost
// 14 is a deliberate production choice -- roughly a second of CPU per hash,
// which is what makes a stolen hash expensive to attack. That same second is
// paid by every test that registers a student, approves an application or sets
// a password, and the race detector makes it about thirteen times worse: the
// instrumented blowfish inner loop is where a -race run spends its time. The
// handlers suite ran 783s under -race against a default go test timeout of
// 600s, so it failed on the clock with no data race anywhere in the output.
//
// It stays at DefaultBcryptCost unless a test calls SetBcryptCostForTesting.
// There is no configuration path to this value and deliberately no environment
// variable: a password hash cost that can be turned down from outside the
// binary is a hash that can be turned down by whoever can set the environment.
var bcryptCost = DefaultBcryptCost

// SetBcryptCostForTesting sets the bcrypt work factor and returns a function
// that restores the previous one.
//
// TEST USE ONLY -- no production code calls this. The intended use is once,
// from a package's TestMain, before any test has started:
//
//	func TestMain(m *testing.M) {
//		restore := helpers.SetBcryptCostForTesting(bcrypt.MinCost)
//		code := m.Run()
//		restore()
//		os.Exit(code)
//	}
//
// Calling it before m.Run is what makes it safe: the variable is written once,
// before any test goroutine exists to read it. Setting it from inside a running
// test would be a data race against every other test that hashes a password,
// which is another reason it belongs in TestMain rather than in a helper a test
// can forget to restore.
//
// The returned function is not decoration. A test that hashes at the production
// cost on purpose restores it on the way out so the rest of the run is not
// slowed down by it -- see TestHashPasswordUsesTheProductionCost.
func SetBcryptCostForTesting(cost int) (restore func()) {
	previous := bcryptCost
	bcryptCost = cost
	return func() { bcryptCost = previous }
}

// HashPassword hashes a password for storage.
//
// bcrypt refuses input longer than 72 bytes with ErrPasswordTooLong rather than
// truncating it, which is the behaviour handlers/password.go reports to the
// user; it is wrapped rather than replaced here so that errors.Is still finds
// it.
func HashPassword(password string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", fmt.Errorf("password hash failed %w", err)
	}
	return string(hashed), nil
}

// CheckPasswordMatch reports whether a password hashes to the stored value.
//
// It cannot fail: bcrypt returns one error for both "wrong password" and
// "malformed hash", and callers are given the same answer for both on purpose.
// Telling the two apart at the login form would report which accounts exist.
func CheckPasswordMatch(hash, password string) bool {
	matched := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return matched == nil

}
