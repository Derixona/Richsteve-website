// Package sms sends the school's transactional SMS notifications through
// Brevo's HTTP API.
//
// WHY THIS IS A SEPARATE PACKAGE FROM email. The two transports look alike --
// both post JSON to api.brevo.com with an api-key header, both bound the
// request, both refuse to put the request body in an error -- but they are
// different products, with different credentials, different sender rules,
// different pricing, and different failure semantics. SMS is billed per message
// and, unlike email, a mistake costs money on every send. Keeping them apart
// means the SMS key can be revoked, the SMS spend stopped, or the whole
// transport switched off without any of it touching mail.
//
// THE THREE RULES THIS PACKAGE EXISTS TO ENFORCE.
//
//  1. NOTHING IS SENT UNLESS SOMEONE ASKED FOR IT. SMS_ENABLED must be exactly
//     "true" and a dedicated BREVO_SMS_API_KEY must be present. The email
//     transport deliberately infers its Brevo key from the environment; this
//     one must never do that, because inferring an SMS key would turn an
//     accidentally-exported variable into a bill. See Enabled and resolveConfig.
//
//  2. A NUMBER IS NEVER GUESSED. Every recipient passes through
//     helpers.NormalizePhone, and anything that is not unambiguously a real
//     number is refused rather than repaired. See that function for why a wrong
//     guess is worse than a missing message.
//
//  3. ACCEPTED IS NOT DELIVERED. Brevo answering 2xx means Brevo took the
//     message, not that a handset received it. Nothing in this package, and
//     nothing built on it, may tell a family that a text was delivered -- only
//     that the school sent one.
//
// HOW A MESSAGE ACTUALLY LEAVES THE BUILDING. Callers do not call SendSMS
// directly; they call Enqueue, which records the notification in the
// sms_outbox table. A worker (StartWorker) drains that table. The reasons are
// in outbox.go, and they are about duplicate suppression and about never
// blocking a payment approval on a phone network.
package sms

import (
	"fmt"
	"os"
	"strings"

	"school-backend/helpers"
)

// The environment variables this package reads. None of them is a secret that
// is ever logged: see resolveConfig.
const (
	// envEnabled is the master switch. OFF unless exactly "true".
	envEnabled = "SMS_ENABLED"

	// envAPIKey is the Brevo key used for SMS. It is deliberately NOT
	// BREVO_API_KEY -- see the package comment.
	envAPIKey = "BREVO_SMS_API_KEY"

	// envSender is the sender name Brevo shows on the handset.
	envSender = "BREVO_SMS_SENDER"
)

// Brevo's own limits on a sender name: either at most 11 alphanumeric
// characters, or at most 15 digits. A longer name is rejected by the API, so it
// is rejected here instead -- at the point where the operator is configuring
// it, rather than silently on every send.
const (
	maxSenderAlnumRunes   = 11
	maxSenderNumericRunes = 15
)

// maxBodyRunes caps one message. A single SMS segment is 160 characters and
// anything longer is split and billed per segment, so a body that has run away
// from its template is a cost event, not just a formatting one. 480 is three
// segments: generous for a notification, and far below anything a runaway loop
// could produce.
const maxBodyRunes = 480

// Enabled reports whether transactional SMS is switched on.
//
// It is off unless SMS_ENABLED is exactly "true", ignoring case and surrounding
// whitespace -- the same reading APP_DEBUG gets in handlers/pages.go, so the two
// switches in this codebase behave the same way.
//
// The default matters more here than anywhere else in the application. Every
// other feature that is misconfigured fails visibly and costs nothing; an SMS
// transport that switched itself on would spend the school's credit on the
// first notification after a deploy. So an unset variable, an empty one, "1",
// "yes" and "TRUE " all mean off, and the only thing that means on is the exact
// word.
func Enabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(envEnabled)), "true")
}

// config is the resolved set of settings one send needs.
type config struct {
	apiKey string
	sender string
}

// resolveConfig reads and validates the settings, returning an error -- never a
// partial config -- when anything required is missing or malformed.
//
// The errors it returns are safe to log: they name the variable that is wrong
// and never its value, which is the whole reason the api key is not interpolated
// into any message here.
func resolveConfig() (config, error) {
	apiKey := strings.TrimSpace(os.Getenv(envAPIKey))
	if apiKey == "" {
		return config{}, fmt.Errorf("%s is not set", envAPIKey)
	}

	sender := strings.TrimSpace(os.Getenv(envSender))
	if sender == "" {
		return config{}, fmt.Errorf("%s is not set", envSender)
	}
	if !validSenderName(sender) {
		return config{}, fmt.Errorf("%s must be at most %d alphanumeric characters or %d digits",
			envSender, maxSenderAlnumRunes, maxSenderNumericRunes)
	}

	return config{apiKey: apiKey, sender: sender}, nil
}

// validSenderName reports whether s is a sender name Brevo will accept.
func validSenderName(s string) bool {
	runes := []rune(s)
	if len(runes) == 0 {
		return false
	}

	allDigits := true
	for _, r := range runes {
		if r < '0' || r > '9' {
			allDigits = false
			break
		}
	}
	if allDigits {
		return len(runes) <= maxSenderNumericRunes
	}

	if len(runes) > maxSenderAlnumRunes {
		return false
	}
	for _, r := range runes {
		if !isASCIIAlnum(r) {
			return false
		}
	}
	return true
}

// isASCIIAlnum reports whether r is a letter a-z/A-Z or a digit. Brevo's rule
// is "alphanumeric", and neither its documentation nor the GSM sender-name
// alphabet admits anything else.
func isASCIIAlnum(r rune) bool {
	switch {
	case r >= '0' && r <= '9':
		return true
	case r >= 'a' && r <= 'z':
		return true
	case r >= 'A' && r <= 'Z':
		return true
	default:
		return false
	}
}

// SendSMS delivers one transactional message to one recipient.
//
// This is the single seam every SMS in the application passes through, in the
// same way email.SendEmail is the single seam for mail. It is exported and it
// has this signature because a caller -- a test, or a future transport swap --
// should be able to substitute or drive it without knowing which provider is
// underneath.
//
// WHAT IT DOES WITH EACH KIND OF BAD INPUT, AND WHY THEY DIFFER:
//
//   - Disabled (SMS_ENABLED unset or false): returns nil and does not touch the
//     network. A disabled transport is not a failure, it is the configured
//     state, and returning an error would make every caller's error handling
//     wrong -- the registration handler would log a warning, or worse, treat it
//     as a failed notification, on a deployment that has deliberately not bought
//     any SMS. Enablement is observable through Enabled() by callers that care.
//
//   - Enabled but misconfigured: returns an error and does not send. This is a
//     deployment fault the operator has to see, not a quiet no-op.
//
//   - An unusable recipient or an empty/oversized body: returns an error and
//     does not send. Sending to a guessed number is the failure this whole
//     package is arranged to prevent; see helpers.NormalizePhone.
//
// A nil return means Brevo ACCEPTED the message. It does not mean anybody
// received it. See the package comment.
func SendSMS(recipient, message string) error {
	if !Enabled() {
		return nil
	}

	cfg, err := resolveConfig()
	if err != nil {
		return fmt.Errorf("sms: refusing to send: %w", err)
	}

	// The recipient is normalised here, not merely checked, so that the only
	// form that ever reaches the provider is E.164. The raw value is
	// deliberately absent from the error: it is somebody's phone number, and
	// every caller of this function logs what it returns.
	e164, ok := helpers.NormalizePhone(recipient)
	if !ok {
		return ErrUnusableRecipient
	}

	body := strings.TrimSpace(message)
	if body == "" {
		return fmt.Errorf("sms: refusing to send: the message body is empty")
	}
	if len([]rune(body)) > maxBodyRunes {
		return fmt.Errorf("sms: refusing to send: the message body exceeds %d characters", maxBodyRunes)
	}

	return sendViaBrevoSMSAPI(cfg.apiKey, cfg.sender, e164, body)
}

// ErrUnusableRecipient is returned when a recipient cannot be normalised to
// E.164.
//
// It is a sentinel rather than a formatted error so callers can tell "there is
// nobody to text" -- the ordinary case of an empty phone column -- from "the
// provider rejected the message", which is an operator problem. The two want
// opposite responses: the first is skipped quietly, the second is alerted on.
var ErrUnusableRecipient = errUnusableRecipient{}

type errUnusableRecipient struct{}

func (errUnusableRecipient) Error() string {
	return "sms: the recipient is not a recognisable phone number"
}
