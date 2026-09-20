package helpers

import (
	"os"
	"strings"
)

// defaultServerPort is the port the server falls back to when PORT is unset.
//
// It lives here, rather than being written out at each use, because two places
// need to agree on it: main.go, which listens on it, and the payment handler,
// which builds the Paystack callback URL that sends a student back to this
// server afterwards. Those two disagreeing is not a cosmetic problem -- the
// callback is where a student lands after paying, so a callback pointing at
// the wrong port drops them on a dead page after the money has moved.
//
// (They did disagree: the callback was hard-coded to port 9000 while the
// server listened on 3000. This constant is the fix.)
const defaultServerPort = "3000"

// ServerPort returns the port the HTTP server listens on.
func ServerPort() string {
	if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
		return port
	}
	return defaultServerPort
}

// LocalBaseURL is the origin used to build absolute URLs when the deployment
// has not configured APP_BASE_URL.
//
// This is a LOCAL DEVELOPMENT fallback only. It assumes the server is
// reachable at localhost on its own port, which is true on a developer's
// machine and false in any real deployment -- there, APP_BASE_URL must be set,
// because Paystack has to be able to reach the callback from the public
// internet. Nothing in this function can detect that on the caller's behalf.
func LocalBaseURL() string {
	return "http://localhost:" + ServerPort()
}
