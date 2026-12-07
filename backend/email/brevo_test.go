package email

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// withBrevoServer points the package's endpoint at a test server for the
// duration of one test, and restores it afterwards.
func withBrevoServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(handler)
	previous := brevoEndpoint
	brevoEndpoint = srv.URL
	t.Cleanup(func() {
		brevoEndpoint = previous
		srv.Close()
	})
	return srv
}

// TestSendViaBrevoAPISendsTheExpectedRequest pins the request Brevo actually
// receives: the key in the api-key header, and a body carrying the sender, the
// single recipient, the subject, and the text.
func TestSendViaBrevoAPISendsTheExpectedRequest(t *testing.T) {
	var gotKey, gotContentType string
	var gotBody brevoRequest

	withBrevoServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("api-key")
		gotContentType = r.Header.Get("content-type")
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("could not decode request body: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"messageId":"<20260923000000.1.abc@example.com>"}`))
	})

	err := sendViaBrevoAPI("test-key", "school@example.com", "Richsteve Academy",
		"student@example.com", "Registration approved", "One-time password: hunter2", "")
	if err != nil {
		t.Fatalf("sendViaBrevoAPI returned an error: %v", err)
	}

	if gotKey != "test-key" {
		t.Errorf("api-key header = %q, want %q", gotKey, "test-key")
	}
	if !strings.HasPrefix(gotContentType, "application/json") {
		t.Errorf("content-type = %q, want application/json", gotContentType)
	}
	if gotBody.Sender.Email != "school@example.com" {
		t.Errorf("sender email = %q, want school@example.com", gotBody.Sender.Email)
	}
	if gotBody.Sender.Name != "Richsteve Academy" {
		t.Errorf("sender name = %q, want Richsteve Academy", gotBody.Sender.Name)
	}
	if len(gotBody.To) != 1 || gotBody.To[0].Email != "student@example.com" {
		t.Errorf("to = %+v, want a single student@example.com", gotBody.To)
	}
	if gotBody.Subject != "Registration approved" {
		t.Errorf("subject = %q, want Registration approved", gotBody.Subject)
	}
	if gotBody.TextContent != "One-time password: hunter2" {
		t.Errorf("textContent = %q, want the body verbatim", gotBody.TextContent)
	}
}

// TestSendViaBrevoAPIReportsRejection covers the reason this transport is
// diagnosable at all: when Brevo refuses a message it says why, and that
// reason has to survive into the error the caller logs. A misconfigured
// operator sees "Sender not valid" rather than an opaque failure.
func TestSendViaBrevoAPIReportsRejection(t *testing.T) {
	withBrevoServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"invalid_parameter","message":"Sender not valid"}`))
	})

	err := sendViaBrevoAPI("k", "school@example.com", "Richsteve Academy",
		"student@example.com", "Subject", "Body", "")
	if err == nil {
		t.Fatal("expected an error for HTTP 400, got nil")
	}
	for _, want := range []string{"400", "invalid_parameter", "Sender not valid"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err.Error(), want)
		}
	}
}

// TestSendViaBrevoAPIHandlesAnUnparseableErrorBody is the other half of that:
// a proxy or a Brevo outage can answer with something that is not the JSON we
// expect, and the status code still has to come through.
func TestSendViaBrevoAPIHandlesAnUnparseableErrorBody(t *testing.T) {
	withBrevoServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html>502 Bad Gateway</html>"))
	})

	err := sendViaBrevoAPI("k", "school@example.com", "Richsteve Academy",
		"student@example.com", "Subject", "Body", "")
	if err == nil {
		t.Fatal("expected an error for HTTP 502, got nil")
	}
	if !strings.Contains(err.Error(), "502") {
		t.Errorf("error %q does not mention the status code 502", err.Error())
	}
}

// TestSendViaBrevoAPIErrorsNeverContainTheMessageBody guards the property the
// transport's comments promise, and it is a security property rather than a
// stylistic one.
//
// The approval email's body IS the student's one-time password. Every caller
// logs the error this function returns -- handlers/registration.go logs it
// alongside the student's identity, having taken care not to log the password
// -- so an error that carried the request body would write that password to
// the server log, permanently, on the one path in the application that keeps
// it out.
//
// The server here is the worst case: it repeats the entire request back inside
// its error message, re-encoded as a JSON string, which is what a proxy or a
// service that quotes its input would do. Re-encoding matters -- it turns the
// body's newlines into a literal \n, so the body is no longer present as one
// contiguous substring and whole-body redaction alone would miss it. The
// assertion is therefore on the secret line, and it is deliberately paired
// with a check that the request really did carry the secret, so the test
// cannot pass by accident on a request that never contained it.
func TestSendViaBrevoAPIErrorsNeverContainTheMessageBody(t *testing.T) {
	const secret = "OTP-a7f3c1d9e2"

	// A realistic multi-line body, of the shape ApproveStudent sends.
	body := "Dear Ada,\n\nYour registration has been approved.\n" +
		"Reg Number: RCA/2026/001\n\nOne-time password: " + secret + "\n\n" +
		"Regards,\nRichsteve Academy"

	var echoed string
	withBrevoServer(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		echoed = string(raw)

		// "rejected: <the whole request, as a JSON-encoded string>".
		quoted, err := json.Marshal("rejected: " + string(raw))
		if err != nil {
			t.Errorf("could not encode the echo: %v", err)
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"invalid_parameter","message":` + string(quoted) + `}`))
	})

	err := sendViaBrevoAPI("k", "school@example.com", "Richsteve Academy",
		"student@example.com", "Registration approved", body, "")
	if err == nil {
		t.Fatal("expected an error for HTTP 400, got nil")
	}

	// The test only means something if the secret really went out.
	if !strings.Contains(echoed, secret) {
		t.Fatalf("test is not exercising the case: the request did not carry the secret")
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("the returned error leaks the one-time password: %q", err.Error())
	}
	// And the diagnostic value survives: the status and the provider's code
	// are still there for the operator.
	for _, want := range []string{"400", "invalid_parameter"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lost the diagnostic %q while redacting", err.Error(), want)
		}
	}
}

// TestRedactEchoedContent is the unit-level view of the same control, covering
// the cases the integration test cannot conveniently construct.
func TestRedactEchoedContent(t *testing.T) {
	body := "Dear Ada,\n\nOne-time password: SECRET-123\n\nRegards,\nRichsteve Academy"

	tests := []struct {
		name    string
		message string
		want    string
	}{
		{
			name:    "a message that does not quote the body is left alone",
			message: "Sender not valid",
			want:    "Sender not valid",
		},
		{
			name:    "a whole-body echo collapses to the marker",
			message: "rejected: " + body,
			want:    "rejected: " + redactedMarker,
		},
		{
			name:    "a re-encoded echo is caught line by line",
			message: `rejected: {"textContent":"Dear Ada,\n\nOne-time password: SECRET-123"}`,
			want:    `rejected: {"textContent":"` + redactedMarker + `\n\n` + redactedMarker + `"}`,
		},
		{
			name:    "a message quoting only the secret line is caught",
			message: "bad content: One-time password: SECRET-123",
			want:    "bad content: " + redactedMarker,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := redactEchoedContent(tt.message, body)
			if got != tt.want {
				t.Errorf("redactEchoedContent() = %q, want %q", got, tt.want)
			}
			if strings.Contains(got, "SECRET-123") {
				t.Errorf("redactEchoedContent() leaked the secret: %q", got)
			}
		})
	}

	t.Run("an over-long message is truncated", func(t *testing.T) {
		got := redactEchoedContent(strings.Repeat("x", maxReportedMessageRunes*2), "")
		if len([]rune(got)) > maxReportedMessageRunes+3 {
			t.Errorf("message was not truncated: %d runes", len([]rune(got)))
		}
	})
}

// TestSendEmailRoutesToBrevo covers the seam every caller in the application
// actually touches. It is the difference between "the API client works" and
// "approving a student sends mail through it", and it is asserted against a
// live SMTP configuration in .env that must be ignored: if the dispatch were
// wrong this test would try to dial smtp.gmail.com:587 and fail, rather than
// silently pass.
func TestSendEmailRoutesToBrevo(t *testing.T) {
	var gotBody brevoRequest
	withBrevoServer(t, func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("could not decode request body: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
	})

	// godotenv.Load does not overwrite a variable that is already set, so
	// these win over whatever .env on this machine happens to say.
	t.Setenv("MAIL_PROVIDER", "")
	t.Setenv("BREVO_API_KEY", "xkeysib-test")
	t.Setenv("MAIL_FROM", "school@example.com")

	if err := SendEmail("student@example.com", "Registration approved", "One-time password: abc123"); err != nil {
		t.Fatalf("SendEmail returned an error: %v", err)
	}

	if gotBody.Subject != "Registration approved" {
		t.Errorf("subject = %q, want the subject SendEmail was given", gotBody.Subject)
	}
	if len(gotBody.To) != 1 || gotBody.To[0].Email != "student@example.com" {
		t.Errorf("to = %+v, want a single student@example.com", gotBody.To)
	}
	if gotBody.Sender.Email != "school@example.com" {
		t.Errorf("sender = %q, want the configured MAIL_FROM", gotBody.Sender.Email)
	}
	if gotBody.TextContent != "One-time password: abc123" {
		t.Errorf("textContent = %q, want the body verbatim", gotBody.TextContent)
	}
}

func TestMailProvider(t *testing.T) {
	tests := []struct {
		name         string
		mailProvider string
		brevoKey     string
		want         string
		wantErr      bool
	}{
		{
			name: "nothing configured keeps the original SMTP behaviour",
			want: providerSMTP,
		},
		{
			name:     "a Brevo key alone is enough to switch transport",
			brevoKey: "xkeysib-abc",
			want:     providerBrevo,
		},
		{
			name:         "MAIL_PROVIDER=smtp overrides a present key",
			mailProvider: "smtp",
			brevoKey:     "xkeysib-abc",
			want:         providerSMTP,
		},
		{
			name:         "MAIL_PROVIDER=brevo without a key is still brevo",
			mailProvider: "brevo",
			want:         providerBrevo,
		},
		{
			name:         "a value that is not a transport is an error, not a fallback",
			mailProvider: "bravo",
			wantErr:      true,
		},
		{
			name:         "surrounding space and case are tolerated",
			mailProvider: "  BREVO  ",
			want:         providerBrevo,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Clear both, so a real .env on the machine running the tests
			// cannot decide the outcome.
			t.Setenv("MAIL_PROVIDER", "")
			t.Setenv("BREVO_API_KEY", "")
			if tt.mailProvider != "" {
				t.Setenv("MAIL_PROVIDER", tt.mailProvider)
			}
			if tt.brevoKey != "" {
				t.Setenv("BREVO_API_KEY", tt.brevoKey)
			}

			got, err := mailProvider()
			if tt.wantErr {
				if err == nil {
					t.Fatalf("mailProvider() = %q, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("mailProvider() returned an unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("mailProvider() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestSendViaBrevoRequiresASenderAddress covers the misconfiguration that would
// otherwise reach Brevo as a confusing 400: no MAIL_FROM and no SMTP_USER to
// fall back on.
func TestSendViaBrevoRequiresASenderAddress(t *testing.T) {
	t.Setenv("BREVO_API_KEY", "xkeysib-abc")
	t.Setenv("MAIL_FROM", "")
	t.Setenv("SMTP_USER", "")

	err := sendViaBrevo("student@example.com", "Subject", "Body")
	if err == nil {
		t.Fatal("expected an error when no sender address is configured, got nil")
	}
	if !strings.Contains(err.Error(), "MAIL_FROM") {
		t.Errorf("error %q does not name the variable to set", err.Error())
	}
}

// TestSendViaBrevoFallsBackToSMTPUserForTheSender pins the documented default,
// since SMTP_USER is the address already registered as the school's mailbox.
func TestSendViaBrevoFallsBackToSMTPUserForTheSender(t *testing.T) {
	var gotBody brevoRequest
	withBrevoServer(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusCreated)
	})

	t.Setenv("BREVO_API_KEY", "xkeysib-abc")
	t.Setenv("MAIL_FROM", "")
	t.Setenv("SMTP_USER", "school@example.com")
	t.Setenv("MAIL_FROM_NAME", "")

	if err := sendViaBrevo("student@example.com", "Subject", "Body"); err != nil {
		t.Fatalf("sendViaBrevo returned an error: %v", err)
	}
	if gotBody.Sender.Email != "school@example.com" {
		t.Errorf("sender email = %q, want the SMTP_USER fallback school@example.com", gotBody.Sender.Email)
	}
	if gotBody.Sender.Name != defaultFromName {
		t.Errorf("sender name = %q, want the default %q", gotBody.Sender.Name, defaultFromName)
	}
}
