package email

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// Brevo transport -- sending mail over HTTPS instead of SMTP.
//
// WHY THIS EXISTS. The SMTP path in mailer.go dials smtp.gmail.com:587, and
// that is exactly what a hosting platform may refuse to carry. Render blocks
// outbound traffic to ports 25, 465 and 587 on its free instance types (all
// three), and port 25 on every instance type, because the platform sits on
// Amazon EC2 and an open SMTP port out of a shared IP range is how spam gets
// sent. The block is a packet drop, not a rejection, so it reaches this
// application as `dial tcp <ip>:587: i/o timeout` after the dialer's full
// timeout -- which reads like a broken mail server and is not one.
//
// It is not a credentials problem and it cannot be fixed by editing the SMTP
// settings: no amount of correct configuration makes an outbound packet to
// port 587 traverse a firewall that drops it. The only ways through are to pay
// for an instance type that lifts the block, or to stop using SMTP -- and this
// file is the second answer. HTTPS on port 443 is the traffic a hosting
// platform is in the business of carrying, so an email API is not subject to
// the same restriction. See SendEmail in mailer.go for how the two transports
// are chosen between.
//
// Brevo is the provider here, but nothing above this file knows that: every
// caller in the codebase goes through SendEmail, so swapping providers again
// means rewriting the body of one function.

// brevoEndpoint is the transactional email API.
//
// It is a variable rather than a constant so a test can point it at an
// httptest.Server and drive the real request-building and error-handling code
// without a network or an API key. Everywhere else it is this URL.
var brevoEndpoint = "https://api.brevo.com/v3/smtp/email"

// brevoTimeout bounds the whole request -- connect, send, and response.
//
// The same reasoning as the SMTP dialer's timeout in mailer.go applies: every
// caller sends from inside the HTTP request that triggered the message, and
// the public registration endpoint included, so an applicant must not sit on a
// spinning submit button while the kernel's own TCP timeout runs down. 15s
// matches the SMTP path so the two transports fail on the same schedule.
const brevoTimeout = 15 * time.Second

// brevoMaxErrorBytes caps how much of an error response is read. The success
// path reads nothing at all; this is only so a failure can be reported.
const brevoMaxErrorBytes = 8 << 10

// redactedMarker stands in for anything a provider repeated back that came
// from us.
const redactedMarker = "[redacted]"

// maxReportedMessageRunes bounds the provider's message in an error. A body
// that was echoed in full would otherwise be copied into the caller's log
// whole.
const maxReportedMessageRunes = 500

// minRedactableRunes is the shortest line worth matching against. Redacting a
// four-character line can only mangle a provider's message slightly, which is
// harmless; leaving a short line unmatched would be harmless too. The value
// exists so single characters and empty lines do not turn every message into a
// field of markers.
const minRedactableRunes = 4

// The request body, shaped the way Brevo's API expects it.
type brevoRequest struct {
	Sender      brevoContact   `json:"sender"`
	To          []brevoContact `json:"to"`
	Subject     string         `json:"subject"`
	TextContent string         `json:"textContent"`
	// HtmlContent is the HTML alternative. Brevo sends a multipart message
	// when both are present and falls back to the text part in clients that
	// cannot render HTML, which is exactly the shape the branded payment
	// summary wants: designed HTML, complete plain-text equivalent.
	HtmlContent string `json:"htmlContent,omitempty"`
}

type brevoContact struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

// brevoErrorBody is the JSON Brevo returns when it rejects a message.
//
// Its `message` field carries the actual diagnosis -- "Sender not valid",
// "API key not found", "Your account is not yet activated" -- which is what
// the operator needs in the log, and which the SMTP path's wrapped error
// cannot provide.
type brevoErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// sendViaBrevoAPI delivers one message through Brevo's HTTP API. htmlBody may
// be empty, in which case the message is plain text only, as before.
//
// Errors deliberately carry the HTTP status and Brevo's own error message, and
// NEVER the request body. That distinction is load-bearing rather than tidy:
// the approval email's body IS the student's one-time password, and every
// caller of this function logs the error it returns (the clearest example is
// handlers/registration.go, which logs the failure and the student's identity
// while being careful not to log the password). An error that echoed the
// request would put that password in the server log, permanently, on the one
// path where nothing else does.
func sendViaBrevoAPI(apiKey, fromEmail, fromName, to, subject, body, htmlBody string) error {
	payload, err := json.Marshal(brevoRequest{
		Sender:      brevoContact{Email: fromEmail, Name: fromName},
		To:          []brevoContact{{Email: to}},
		Subject:     subject,
		TextContent: body,
		HtmlContent: htmlBody,
	})
	if err != nil {
		return fmt.Errorf("could not encode the Brevo request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, brevoEndpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("could not build the Brevo request: %w", err)
	}
	req.Header.Set("api-key", apiKey)
	req.Header.Set("content-type", "application/json")
	req.Header.Set("accept", "application/json")

	// Log the recipient and the sender, never the key and never the body.
	log.Printf("Attempting Brevo delivery to %s from %s", to, fromEmail)

	client := &http.Client{Timeout: brevoTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Brevo API request failed: %w", err)
	}
	defer func() {
		// Drained before closing so the connection can be reused; the body is
		// discarded either way.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, brevoMaxErrorBytes))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		log.Printf("Email sent successfully to %s", to)
		return nil
	}

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, brevoMaxErrorBytes))
	var apiErr brevoErrorBody
	if err := json.Unmarshal(raw, &apiErr); err == nil && apiErr.Message != "" {
		return fmt.Errorf("Brevo API rejected the message (HTTP %d, %s): %s",
			resp.StatusCode, apiErr.Code, redactEchoedContent(apiErr.Message, body))
	}

	// Not JSON, or JSON without a message. The status code still separates a
	// rejected key (401) from a rejected sender (400) from Brevo being down
	// (5xx), which is what the operator acts on; the body is not echoed
	// because on this path it is the one thing that could contain the
	// message's contents.
	return fmt.Errorf("Brevo API rejected the message (HTTP %d)", resp.StatusCode)
}

// redactEchoedContent removes from a provider's message anything the provider
// repeated back that we sent it.
//
// This is the mechanism behind the promise made above, and it is a security
// control, not cosmetics. Brevo's real errors name the problem without quoting
// the payload ("Sender not valid"), and for those this function is a no-op and
// the operator keeps a message worth reading. But a provider -- or a proxy, or
// a future API version -- is free to answer with something that embeds what it
// received, and the approval email's body is a student's one-time password.
// Every caller logs the error returned here, so without this the password
// would land in the server log on the path that is otherwise careful never to
// write it anywhere.
//
// The whole body is replaced first, then each of its lines. Both are needed:
// replacing only the whole body would miss a payload that was re-encoded on
// the way back, because JSON escaping turns the newlines into a literal \n and
// a multi-line body then no longer appears as one contiguous substring -- but
// its individual lines still do, and a password sits on a line.
func redactEchoedContent(message, body string) string {
	if body != "" {
		message = strings.ReplaceAll(message, body, redactedMarker)
		for _, line := range strings.Split(body, "\n") {
			if line = strings.TrimSpace(line); len([]rune(line)) >= minRedactableRunes {
				message = strings.ReplaceAll(message, line, redactedMarker)
			}
		}
	}

	if runes := []rune(message); len(runes) > maxReportedMessageRunes {
		return string(runes[:maxReportedMessageRunes]) + "..."
	}
	return message
}
