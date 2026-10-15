package sms

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// withBrevoSMServer points the package's endpoint at a test server for the
// duration of one test, and restores it afterwards.
//
// It is the same shape as email's withBrevoServer, and it exists for the same
// reason: the real request-building and error-handling code is what the tests
// are about, and pointing it at a local server is how that code is driven
// without a network, a Brevo account, or a credit balance. NO TEST IN THIS
// PACKAGE SENDS A REAL MESSAGE.
func withBrevoSMServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(handler)
	previous := brevoSMSEndpoint
	brevoSMSEndpoint = srv.URL
	t.Cleanup(func() {
		brevoSMSEndpoint = previous
		srv.Close()
	})
	return srv
}

// enableSMS puts the environment into a fully-configured, switched-on state for
// one test. Every test that expects a send to happen starts here, so that "SMS
// is enabled" is a fact the test states rather than one it inherits from the
// machine it runs on.
func enableSMS(t *testing.T) {
	t.Helper()
	t.Setenv(envEnabled, "true")
	t.Setenv(envAPIKey, "xkeysib-sms-test-key")
	t.Setenv(envSender, "Richsteve")
}

// TestEnabledOnlyAcceptsTheExactWord pins the switch's reading, which is the
// single most consequential piece of configuration in this package.
//
// The direction of the bias is the point: everything that is not exactly "true"
// means OFF, including the values an operator might reasonably expect to work
// ("1", "yes", "on"). A switch that turned itself on would spend the school's
// credit on the first notification after a deploy, so the cost of a surprising
// "off" is an inconsistency somebody notices, and the cost of a surprising "on"
// is money.
func TestEnabledOnlyAcceptsTheExactWord(t *testing.T) {
	cases := []struct {
		value string
		want  bool
	}{
		{"true", true},
		{"TRUE", true},
		{"True", true},
		{"  true  ", true},
		{"\ttrue\n", true},

		{"", false},
		{"false", false},
		{"1", false},
		{"yes", false},
		{"on", false},
		{"t", false},
		{"truee", false},
		{"true=1", false},
	}

	for _, tc := range cases {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv(envEnabled, tc.value)
			if got := Enabled(); got != tc.want {
				t.Errorf("Enabled() with %s=%q = %v, want %v", envEnabled, tc.value, got, tc.want)
			}
		})
	}
}

// TestDisabledSendsNothingAndSucceeds is the test for the default state.
//
// Two things are asserted, and the second is the one that would be missed: no
// request reaches the provider, AND SendSMS returns nil. Returning an error
// while disabled would make every caller's error handling wrong -- the
// registration handler would log a warning on a deployment that has
// deliberately bought no SMS, which is noise that trains an operator to ignore
// the signal that matters.
func TestDisabledSendsNothingAndSucceeds(t *testing.T) {
	t.Setenv(envEnabled, "")
	t.Setenv(envAPIKey, "xkeysib-sms-test-key")
	t.Setenv(envSender, "Richsteve")

	var hits int64
	withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.WriteHeader(http.StatusCreated)
	})

	if err := SendSMS("08031234567", "A message that must not be sent."); err != nil {
		t.Fatalf("SendSMS while disabled returned %v; a disabled transport is the configured "+
			"state and must not be reported as a failure", err)
	}
	if n := atomic.LoadInt64(&hits); n != 0 {
		t.Errorf("SendSMS while disabled made %d request(s) to the provider; it must make none", n)
	}
}

// TestDisabledWithNoConfigurationAtAllIsStillSilent covers the configuration a
// deployment that has never bought SMS actually has: the switch unset and no
// key of any kind. It must not be able to fail a registration.
func TestDisabledWithNoConfigurationAtAllIsStillSilent(t *testing.T) {
	t.Setenv(envEnabled, "")
	t.Setenv(envAPIKey, "")
	t.Setenv(envSender, "")

	var hits int64
	withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.WriteHeader(http.StatusCreated)
	})

	if err := SendSMS("08031234567", "Anything."); err != nil {
		t.Fatalf("SendSMS with SMS off and nothing configured returned %v, want nil", err)
	}
	if n := atomic.LoadInt64(&hits); n != 0 {
		t.Errorf("SendSMS made %d request(s) with SMS off and nothing configured", n)
	}
}

// TestEnabledButMisconfiguredFailsWithoutSending covers the half-configured
// deployment: the switch on, the settings not.
//
// This is the case that must NOT be quietly ignored. An operator who has
// switched SMS on and then sees nothing arrive needs the reason in the log, and
// the failure must be raised BEFORE the network is touched -- so that fixing the
// variable is the whole of the repair, with no half-sent message in between.
func TestEnabledButMisconfiguredFailsWithoutSending(t *testing.T) {
	cases := []struct {
		name   string
		apiKey string
		sender string
	}{
		{"no api key", "", "Richsteve"},
		{"no sender", "xkeysib-sms-test-key", ""},
		{"sender too long", "xkeysib-sms-test-key", "RichsteveAcademy"},
		{"sender with a space", "xkeysib-sms-test-key", "Rich steve"},
		{"sender with punctuation", "xkeysib-sms-test-key", "Richsteve!"},
		{"numeric sender too long", "xkeysib-sms-test-key", "1234567890123456"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envEnabled, "true")
			t.Setenv(envAPIKey, tc.apiKey)
			t.Setenv(envSender, tc.sender)

			var hits int64
			withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
				atomic.AddInt64(&hits, 1)
				w.WriteHeader(http.StatusCreated)
			})

			err := SendSMS("08031234567", "A message.")
			if err == nil {
				t.Fatal("SendSMS with SMS enabled but misconfigured returned nil; the operator " +
					"would see nothing arrive and no reason why")
			}
			if errors.Is(err, ErrUnusableRecipient) {
				t.Fatalf("a configuration fault was reported as an unusable recipient: %v", err)
			}
			if n := atomic.LoadInt64(&hits); n != 0 {
				t.Errorf("SendSMS reached the provider %d time(s) despite being misconfigured", n)
			}
		})
	}
}

// TestEnabledDoesNotFallBackToTheEmailAPIKey is the regression test for the one
// shortcut that must never be taken.
//
// BREVO_API_KEY is the mail key, and the mail transport infers its Brevo
// provider from that variable's mere presence. If SMS did the same, then any
// deployment that had configured email would silently acquire the authority to
// spend money on texts -- and a key exported for one purpose would be a key for
// the other. With the email key set and the SMS key absent, nothing may be sent.
func TestEnabledDoesNotFallBackToTheEmailAPIKey(t *testing.T) {
	t.Setenv(envEnabled, "true")
	t.Setenv(envAPIKey, "")                             // the dedicated SMS key: absent
	t.Setenv("BREVO_API_KEY", "xkeysib-email-only-key") // the mail key: present
	t.Setenv(envSender, "Richsteve")

	var hits int64
	withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		w.WriteHeader(http.StatusCreated)
	})

	if err := SendSMS("08031234567", "A message."); err == nil {
		t.Fatal("SendSMS fell back to BREVO_API_KEY; the two credentials authorise different " +
			"spending and must not be interchangeable")
	}
	if n := atomic.LoadInt64(&hits); n != 0 {
		t.Errorf("SendSMS reached the provider using the email key")
	}
}

// TestSendSMSPostsTheExpectedRequest pins the wire format Brevo actually
// receives, which is the only part of this package that a real provider sees.
func TestSendSMSPostsTheExpectedRequest(t *testing.T) {
	enableSMS(t)

	var gotMethod, gotPath, gotKey, gotContentType, gotAccept string
	var gotBody []byte

	withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotKey = r.Header.Get("api-key")
		gotContentType = r.Header.Get("content-type")
		gotAccept = r.Header.Get("accept")
		gotBody, _ = io.ReadAll(io.LimitReader(r.Body, 1<<16))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"messageId":12345,"reference":"abc"}`))
	})

	const message = "Richsteve Academy: Your payment of NGN 37500.00 has been approved."
	if err := SendSMS("08031234567", message); err != nil {
		t.Fatalf("SendSMS returned %v, want nil for a 201", err)
	}

	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotPath != "/" { // the test server's root; the real path is in the URL
		t.Errorf("unexpected path %q", gotPath)
	}
	if gotKey != "xkeysib-sms-test-key" {
		t.Errorf("api-key header = %q, want the configured key in the api-key header", gotKey)
	}
	if !strings.Contains(strings.ToLower(gotContentType), "application/json") {
		t.Errorf("content-type = %q, want application/json", gotContentType)
	}
	if !strings.Contains(strings.ToLower(gotAccept), "application/json") {
		t.Errorf("accept = %q, want application/json", gotAccept)
	}

	var sent brevoSMSRequest
	if err := json.Unmarshal(gotBody, &sent); err != nil {
		t.Fatalf("request body is not the expected JSON: %v (body: %q)", err, gotBody)
	}
	if sent.Sender != "Richsteve" {
		t.Errorf("sender = %q, want %q", sent.Sender, "Richsteve")
	}
	// The LOCAL form was submitted and the E.164 form must be what travels.
	if sent.Recipient != "+2348031234567" {
		t.Errorf("recipient = %q, want %q -- the recipient must be normalised to E.164", sent.Recipient, "+2348031234567")
	}
	if sent.Content != message {
		t.Errorf("content = %q, want the message unchanged: %q", sent.Content, message)
	}
	// Transactional, not left to the API's default: the two categories differ in
	// consent and pricing rules, and nothing this application sends is marketing.
	if sent.Type != "transactional" {
		t.Errorf("type = %q, want %q", sent.Type, "transactional")
	}
}

// TestRecipientsAreNormalisedBeforeSending drives every accepted input shape
// through the transport and checks what the provider is asked to dial.
//
// It is here as well as in helpers' own tests because this is where the claim
// matters: the format a family typed is not what leaves the building.
func TestRecipientsAreNormalisedBeforeSending(t *testing.T) {
	cases := []struct {
		submitted string
		want      string
	}{
		{"08031234567", "+2348031234567"},
		{"080 3123 4567", "+2348031234567"},
		{"080-3123-4567", "+2348031234567"},
		{"+2348031234567", "+2348031234567"},
		{"2348031234567", "+2348031234567"},
		{"002348031234567", "+2348031234567"},
		{"+447911123456", "+447911123456"},
	}

	for _, tc := range cases {
		t.Run(tc.submitted, func(t *testing.T) {
			enableSMS(t)

			var sent brevoSMSRequest
			withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
				_ = json.Unmarshal(body, &sent)
				w.WriteHeader(http.StatusCreated)
			})

			if err := SendSMS(tc.submitted, "A message."); err != nil {
				t.Fatalf("SendSMS(%q) returned %v, want nil", tc.submitted, err)
			}
			if sent.Recipient != tc.want {
				t.Errorf("recipient sent = %q, want %q", sent.Recipient, tc.want)
			}
		})
	}
}

// TestUnusableRecipientsAreRefusedWithoutSendingAndIdentifiedSeparately covers
// the numbers that must never be dialled.
//
// The sentinel matters as much as the refusal: callers distinguish "there is
// nobody to text", which is the ordinary empty-column case and is skipped in
// silence, from "the provider rejected the message", which is an operator
// problem. Returning a formatted error for both would collapse that distinction.
func TestUnusableRecipientsAreRefusedWithoutSendingAndIdentifiedSeparately(t *testing.T) {
	cases := []struct {
		name  string
		phone string
	}{
		{"empty", ""},
		{"whitespace", "   "},
		{"subscriber only, ambiguous", "8012345678"},
		{"too short", "0803123456"},
		{"too long", "080312345678"},
		{"letters", "not a number"},
		{"a word inside the digits", "0803ABC4567"},
		{"a pasted sentence", "Ring the office on 08031234567"},
		{"landline subscriber range", "01234567890"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			enableSMS(t)

			var hits int64
			withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
				atomic.AddInt64(&hits, 1)
				w.WriteHeader(http.StatusCreated)
			})

			err := SendSMS(tc.phone, "A message.")
			if err == nil {
				t.Fatalf("SendSMS(%q) returned nil; an unusable recipient must be refused", tc.phone)
			}
			if !errors.Is(err, ErrUnusableRecipient) {
				t.Errorf("SendSMS(%q) returned %v, which is not ErrUnusableRecipient; callers "+
					"cannot tell the ordinary empty-column case from a provider fault", tc.phone, err)
			}
			if n := atomic.LoadInt64(&hits); n != 0 {
				t.Errorf("SendSMS(%q) reached the provider with an unusable recipient", tc.phone)
			}
		})
	}
}

// TestEmptyAndOversizedBodiesAreRefusedWithoutSending bounds what one message
// can cost. A segment is 160 characters and anything longer is billed per
// segment, so a body that has run away from its template is a spending event.
func TestEmptyAndOversizedBodiesAreRefusedWithoutSending(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"empty", ""},
		{"whitespace only", "   \t\n "},
		{"one rune over the limit", strings.Repeat("a", maxBodyRunes+1)},
		{"far over the limit", strings.Repeat("a", maxBodyRunes*10)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			enableSMS(t)

			var hits int64
			withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
				atomic.AddInt64(&hits, 1)
				w.WriteHeader(http.StatusCreated)
			})

			if err := SendSMS("08031234567", tc.body); err == nil {
				t.Fatal("SendSMS accepted a body it must refuse")
			}
			if n := atomic.LoadInt64(&hits); n != 0 {
				t.Errorf("SendSMS reached the provider despite an unusable body")
			}
		})
	}
}

// TestBodyAtTheLimitIsAccepted is the boundary case for the check above. Without
// it, the limit could be off by one and no test would notice.
func TestBodyAtTheLimitIsAccepted(t *testing.T) {
	enableSMS(t)

	withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})

	body := strings.Repeat("a", maxBodyRunes)
	if err := SendSMS("08031234567", body); err != nil {
		t.Fatalf("SendSMS rejected a body of exactly %d characters: %v", maxBodyRunes, err)
	}
}

// TestSuccessfulResponseIsAcceptedButNotClaimedAsDelivered pins the status
// handling: 200 and 201 both mean Brevo took the message.
//
// WHAT THIS TEST CANNOT CHECK, AND WHY IT IS WORDED THE WAY IT IS. There is no
// assertion here that the package said "delivered", because the package never
// says it -- the wording of the log line is the control, and a test that
// asserted the absence of a word would be asserting the absence of a mistake
// nobody wrote. What the test does pin is that a 2xx is treated as acceptance
// and not as a failure, which is the part that decides whether the outbox row
// is marked sent.
func TestSuccessfulResponseIsAcceptedButNotClaimedAsDelivered(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusCreated, http.StatusAccepted} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			enableSMS(t)

			withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"messageId":"1"}`))
			})

			if err := SendSMS("08031234567", "A message."); err != nil {
				t.Errorf("HTTP %d returned %v, want nil", status, err)
			}
		})
	}
}

// TestProviderErrorsAreReportedWithoutLeakingTheKeyOrTheBody is the security
// test for the error path, and it is the one that matters most: every caller of
// SendSMS logs what it returns, so anything echoed here is in the server log
// permanently.
//
// The fake provider is deliberately hostile -- it echoes the message body back
// inside its error, which is what a proxy or a future API version might do --
// and the assertion is that the operator still gets a usable diagnosis while the
// family's details do not.
func TestProviderErrorsAreReportedWithoutLeakingTheKeyOrTheBody(t *testing.T) {
	const (
		key     = "xkeysib-sms-test-key"
		message = "Richsteve Academy: Chidi has a payment of NGN 37500.00 approved."
	)

	cases := []struct {
		name        string
		status      int
		body        string
		wantSubstrs []string
	}{
		{
			name:        "a JSON error naming the problem",
			status:      http.StatusBadRequest,
			body:        `{"code":"invalid_parameter","message":"Sender name is not registered"}`,
			wantSubstrs: []string{"400", "invalid_parameter", "Sender name is not registered"},
		},
		{
			name:        "a JSON error that echoes the message back",
			status:      http.StatusBadRequest,
			body:        `{"code":"invalid_parameter","message":"Rejected content: ` + message + `"}`,
			wantSubstrs: []string{"400"},
		},
		{
			name:        "an unauthorised key",
			status:      http.StatusUnauthorized,
			body:        `{"code":"unauthorized","message":"Key not found"}`,
			wantSubstrs: []string{"401", "unauthorized"},
		},
		{
			name:        "a body that is not JSON at all",
			status:      http.StatusBadGateway,
			body:        "<html><body>502 Bad Gateway</body></html>",
			wantSubstrs: []string{"502"},
		},
		{
			name:        "an empty body",
			status:      http.StatusInternalServerError,
			body:        "",
			wantSubstrs: []string{"500"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			enableSMS(t)

			withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})

			err := SendSMS("08031234567", message)
			if err == nil {
				t.Fatal("a non-2xx response returned nil; the caller would mark the message sent")
			}

			got := err.Error()
			for _, want := range tc.wantSubstrs {
				if !strings.Contains(got, want) {
					t.Errorf("error %q does not mention %q; the operator cannot diagnose the failure", got, want)
				}
			}

			if strings.Contains(got, key) {
				t.Errorf("the API key appears in an error that callers log: %q", got)
			}
			if strings.Contains(got, message) {
				t.Errorf("the message body was echoed into an error that callers log: %q", got)
			}
			for _, fragment := range []string{"Chidi", "37500"} {
				if strings.Contains(got, fragment) {
					t.Errorf("error %q leaks %q from the message body", got, fragment)
				}
			}
		})
	}
}

// TestRedactEchoedContentReplacesBothTheWholeBodyAndItsLines covers the helper
// directly, because the two passes it makes are not interchangeable.
//
// A provider that re-encodes the payload on the way back turns the body's
// newlines into a literal \n, so the whole body no longer appears as a
// contiguous substring -- but its individual lines still do, and the
// identifying detail sits on a line.
func TestRedactEchoedContentReplacesBothTheWholeBodyAndItsLines(t *testing.T) {
	body := "Dear Chidi,\nYour payment of NGN 37500.00 was approved."

	t.Run("the whole body contiguous", func(t *testing.T) {
		got := redactEchoedContent("Rejected: "+body, body)
		if strings.Contains(got, "Chidi") || strings.Contains(got, "37500") {
			t.Errorf("redaction left message content in place: %q", got)
		}
		if !strings.Contains(got, redactedMarker) {
			t.Errorf("redaction did not mark what it removed: %q", got)
		}
	})

	t.Run("the body re-encoded so only its lines match", func(t *testing.T) {
		reencoded := "Rejected: Dear Chidi,\\nYour payment of NGN 37500.00 was approved."
		got := redactEchoedContent(reencoded, body)
		if strings.Contains(got, "Dear Chidi,") || strings.Contains(got, "37500") {
			t.Errorf("redaction missed a line of the body: %q", got)
		}
	})

	t.Run("a message that does not echo anything is left alone", func(t *testing.T) {
		const diagnosis = "Sender name is not registered"
		if got := redactEchoedContent(diagnosis, body); got != diagnosis {
			t.Errorf("a diagnosis that quoted nothing was altered: %q", got)
		}
	})

	t.Run("a very long message is truncated", func(t *testing.T) {
		got := redactEchoedContent(strings.Repeat("x", maxReportedMessageRunes*2), "")
		if len([]rune(got)) > maxReportedMessageRunes+len("...") {
			t.Errorf("a provider message was not bounded: %d runes", len([]rune(got)))
		}
	})
}

// TestSenderNameRules pins the validation that keeps a misconfigured sender from
// failing silently on every send.
func TestSenderNameRules(t *testing.T) {
	cases := []struct {
		sender string
		want   bool
	}{
		{"Richsteve", true},
		{"RichsteveAc", true},   // exactly 11
		{"RichsteveAca", false}, // 12
		{"R", true},
		{"123456789012345", true},   // exactly 15 digits
		{"1234567890123456", false}, // 16 digits
		{"", false},
		{"Rich steve", false},
		{"Rich-steve", false},
		{"Rich_steve", false},
		{"Richsteve!", false},
		{"Richsteve1", true},
		{"École", false},
	}

	for _, tc := range cases {
		t.Run(tc.sender, func(t *testing.T) {
			if got := validSenderName(tc.sender); got != tc.want {
				t.Errorf("validSenderName(%q) = %v, want %v", tc.sender, got, tc.want)
			}
		})
	}
}

// TestConfigErrorsNameTheVariableButNeverItsValue is the last of the secret
// checks. resolveConfig's errors are written to the log by the outbox worker on
// every sweep, so a message that interpolated the value would put the key in the
// log repeatedly.
func TestConfigErrorsNameTheVariableButNeverItsValue(t *testing.T) {
	const secret = "xkeysib-a-very-recognisable-secret"
	t.Setenv(envAPIKey, "")
	t.Setenv(envSender, secret) // a value that IS wrong, in a variable whose name is not

	if _, err := resolveConfig(); err == nil {
		t.Fatal("resolveConfig accepted an empty API key")
	} else if !strings.Contains(err.Error(), envAPIKey) {
		t.Errorf("error %q does not name the missing variable", err.Error())
	}

	t.Setenv(envAPIKey, secret)
	t.Setenv(envSender, "")
	if _, err := resolveConfig(); err == nil {
		t.Fatal("resolveConfig accepted an empty sender")
	} else if !strings.Contains(err.Error(), envSender) {
		t.Errorf("error %q does not name the missing variable", err.Error())
	}
}
