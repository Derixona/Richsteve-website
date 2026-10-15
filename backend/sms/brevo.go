package sms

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

// Brevo transactional SMS transport.
//
// This file is the deliberate counterpart of email/brevo.go and follows the
// same conventions, because the two fail in the same ways: a key that is wrong,
// a sender the account has not registered, a provider that is down. Where the
// reasoning for a value is identical to the email transport's, it is summarised
// here rather than repeated in full -- see email/brevo.go for the long form.
//
// WHERE IT DIFFERS, AND WHY. Email's transport is chosen between SMTP and the
// API by mailProvider; there is only one way to send an SMS, so there is no
// provider switch here. What replaces it is the enablement gate in SendSMS: the
// email transport is always available and this one is off until it is bought.

// brevoSMSEndpoint is the transactional SMS API.
//
// It is a variable rather than a constant so that a test can point it at an
// httptest.Server and drive the real request-building and error-handling code
// without a network, an account, or a credit balance. Everywhere else it is this
// URL, which is the one Brevo documents for this endpoint.
var brevoSMSEndpoint = "https://api.brevo.com/v3/transactionalSMS/send"

// brevoSMSTimeout bounds the whole request -- connect, send, and response.
//
// 15s matches both legs of the email transport so the three transports fail on
// the same schedule. It is also why callers do not send inline: see outbox.go
// for the argument that a phone network must never be able to stall a payment
// approval.
const brevoSMSTimeout = 15 * time.Second

// brevoSMSMaxErrorBytes caps how much of an error response is read. The success
// path reads nothing at all; this is only so a failure can be reported.
const brevoSMSMaxErrorBytes = 8 << 10

// redactedMarker stands in for anything the provider repeated back that came
// from us.
const redactedMarker = "[redacted]"

// maxReportedMessageRunes bounds the provider's message in an error. A body
// echoed in full would otherwise be copied into the caller's log whole, and by
// the time this was written the body may be a payment amount or a child's name.
const maxReportedMessageRunes = 500

// minRedactableRunes is the shortest line worth matching against, so that
// single characters and empty lines do not turn every message into a field of
// markers.
const minRedactableRunes = 4

// brevoTransactionalType is the message category. It is sent explicitly rather
// than left to the API's default: the two categories differ in consent and
// pricing rules, and a notification the school sends about a payment or an
// admission is transactional by definition. Nothing in this package is a
// marketing message.
//
// A stop/opt-out token in a body would silently reclassify it as marketing
// regardless of this field, which is one of the reasons body content is written
// by the application and never taken from a user.
const brevoTransactionalType = "transactional"

// The request body, shaped the way Brevo's transactional SMS endpoint expects
// it: a sender NAME (not an address), one recipient, and the content.
type brevoSMSRequest struct {
	Sender    string `json:"sender"`
	Recipient string `json:"recipient"`
	Content   string `json:"content"`
	Type      string `json:"type"`
}

// brevoSMSErrorBody is the JSON Brevo returns when it rejects a message. Its
// `message` field carries the diagnosis worth logging -- an unregistered sender,
// an unknown key, an account with no SMS credit.
type brevoSMSErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// sendViaBrevoSMSAPI delivers one message through Brevo's transactional SMS API.
//
// Errors deliberately carry the HTTP status and Brevo's own error message, and
// NEVER the request body. That distinction is load-bearing: the body of every
// message this application sends is a notification about a named person, and
// every caller logs the error it returns. An error that echoed the request would
// put that content in the server log, permanently.
func sendViaBrevoSMSAPI(apiKey, sender, recipient, content string) error {
	payload, err := json.Marshal(brevoSMSRequest{
		Sender:    sender,
		Recipient: recipient,
		Content:   content,
		Type:      brevoTransactionalType,
	})
	if err != nil {
		return fmt.Errorf("could not encode the Brevo SMS request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, brevoSMSEndpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("could not build the Brevo SMS request: %w", err)
	}
	req.Header.Set("api-key", apiKey)
	req.Header.Set("content-type", "application/json")
	req.Header.Set("accept", "application/json")

	// Log the recipient, never the key and never the body.
	log.Printf("Attempting Brevo SMS delivery to %s", recipient)

	client := &http.Client{Timeout: brevoSMSTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Brevo SMS API request failed: %w", err)
	}
	defer func() {
		// Drained before closing so the connection can be reused; the body is
		// discarded either way. On the success path this is the whole of what
		// is done with the response, because the response says nothing this
		// application can act on -- see below.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, brevoSMSMaxErrorBytes))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		// ACCEPTED, NOT DELIVERED, and the wording of this line is the
		// difference. Brevo answering 201 with a messageId means the message
		// entered their queue. Carrier rejection, an unreachable handset and a
		// sender name the destination network will not carry all happen after
		// this point, and none of them is visible here. Saying "sent" would be
		// an overstatement the operator would eventually act on.
		log.Printf("Brevo accepted the SMS for %s", recipient)
		return nil
	}

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, brevoSMSMaxErrorBytes))
	var apiErr brevoSMSErrorBody
	if err := json.Unmarshal(raw, &apiErr); err == nil && apiErr.Message != "" {
		return fmt.Errorf("Brevo SMS API rejected the message (HTTP %d, %s): %s",
			resp.StatusCode, apiErr.Code, redactEchoedContent(apiErr.Message, content))
	}

	// Not JSON, or JSON without a message. The status code still separates a
	// rejected key (401) from a rejected sender (400) from Brevo being down
	// (5xx), which is what the operator acts on; the body is not echoed because
	// on this path it is the one thing that could contain the message's
	// contents.
	return fmt.Errorf("Brevo SMS API rejected the message (HTTP %d)", resp.StatusCode)
}

// redactEchoedContent removes from a provider's message anything the provider
// repeated back that we sent it.
//
// This is a security control, not cosmetics, and it is the same one the email
// transport applies for the same reason. Brevo's real errors name the problem
// without quoting the payload, and for those this function is a no-op and the
// operator keeps a message worth reading. But a provider -- or a proxy, or a
// future API version -- is free to answer with something that embeds what it
// received, and what it received is a notification naming a student, a parent,
// or an amount. Every caller logs the error returned here.
//
// The whole body is replaced first, then each of its lines. Both are needed:
// replacing only the whole body would miss a payload that was re-encoded on the
// way back, because JSON escaping turns the newlines into a literal \n and a
// multi-line body then no longer appears as one contiguous substring -- but its
// individual lines still do, and the identifying detail sits on a line.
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
