package helpers

import (
	"strings"
	"testing"
)

// TestServerPort checks the port resolution that two very different callers
// depend on: main.go, which listens on it, and the Paystack callback URL in
// handlers/payment.go, which has to send a student back to that same server
// after they pay.
//
// These values were previously written out separately and disagreed -- the
// callback was hard-coded to 9000 while the server listened on 3000 -- so the
// behaviour pinned here is what stops that recurring.
func TestServerPort(t *testing.T) {
	cases := []struct {
		name string
		env  string
		want string
	}{
		{name: "unset falls back to the documented default", env: "", want: "3000"},
		{name: "PORT is honoured", env: "8080", want: "8080"},
		{name: "whitespace-only PORT is treated as unset", env: "   ", want: "3000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PORT", tc.env)
			if got := ServerPort(); got != tc.want {
				t.Errorf("ServerPort() with PORT=%q = %q, want %q", tc.env, got, tc.want)
			}
		})
	}
}

// TestLocalBaseURLFollowsServerPort is the actual regression: the local
// fallback origin must carry whatever port the server is listening on, so a
// development deployment that sets PORT does not send Paystack callbacks to a
// port nothing is bound to.
func TestLocalBaseURLFollowsServerPort(t *testing.T) {
	t.Setenv("PORT", "8080")

	base := LocalBaseURL()
	if !strings.HasSuffix(base, ":8080") {
		t.Errorf("LocalBaseURL() = %q with PORT=8080; it must use the port the server "+
			"actually listens on, or the payment callback lands on a dead port", base)
	}
	if !strings.HasPrefix(base, "http://") {
		t.Errorf("LocalBaseURL() = %q; expected an http:// origin", base)
	}

	t.Setenv("PORT", "")
	if base := LocalBaseURL(); !strings.HasSuffix(base, ":3000") {
		t.Errorf("LocalBaseURL() = %q with PORT unset; expected the default port", base)
	}
}
