// Package dotenv is the only place production code loads a .env file.
//
// WHY IT EXISTS (audit RSA-001). backend/.env names the school's LIVE Neon
// database and live provider keys. godotenv.Load reads ".env" from the working
// directory, and `go test` runs each package with its working directory set to
// that package -- so for the root package of this module the working directory
// IS backend/. Any test that reached database.ConnectDB or email.SendEmail
// therefore quietly loaded production credentials into its own process.
//
// Load is a no-op inside a test binary. A test can only ever see configuration
// it set itself, and that holds no matter which code path it wanders into.
package dotenv

import (
	"errors"
	"os"
	"testing"

	"github.com/joho/godotenv"
)

// IsTestBinary reports whether this process is a `go test` binary.
func IsTestBinary() bool {
	return testing.Testing()
}

// Load reads .env from the working directory into the environment, without
// overwriting variables that are already set. A missing file is not an error:
// a hosted deployment takes its configuration from the platform.
func Load() error {
	if IsTestBinary() {
		return nil
	}
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
