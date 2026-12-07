package handlers

import (
	"crypto/hmac"
	"crypto/sha512"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
)

// This file is the independent, server-to-server half of payment recording.
//
// WHY IT EXISTS. Before this, the only thing that could record a successful
// payment was the student's browser coming back from Paystack and calling
// /payment/verify. That leaves a hole with real money behind it: a student pays
// -- the school's Paystack balance goes up -- then closes the tab, loses
// network, or has the app backgrounded by the phone before the callback runs.
// Nothing ever calls verify, the payment row stays 'pending', the student's
// dashboard still shows the fee outstanding, and the office has no way to tell
// that case apart from a student who never paid at all.
//
// Paystack sends a webhook from its own servers, independent of the student's
// browser, whenever a transaction settles. That is the mechanism this file
// implements. The browser callback in VerifyPayment is kept as a fast
// user-facing confirmation; it is no longer the only way a payment can be
// recorded. Both paths funnel into PaymentHandler.reconcilePayment, so they
// cannot drift apart on what counts as a valid payment.

// maxWebhookBody caps how much of a webhook request will be read into memory.
// The signature is computed over the whole body, so it has to be buffered --
// this bounds what an unauthenticated caller can make the server allocate.
const maxWebhookBody = 1 << 20 // 1 MiB

// paystackSignatureHeader carries the hex HMAC-SHA512 Paystack computed over
// the raw request body using the account's secret key.
const paystackSignatureHeader = "x-paystack-signature"

// paystackWebhookPayload is the subset of Paystack's webhook envelope that this
// application reads.
//
// Note what is deliberately absent: no amount, no status, no currency is ever
// used to decide whether the school was paid. Those fields are attacker-
// controlled in the sense that they arrive over the network and are only as
// trustworthy as the signature -- and even a genuinely signed payload is
// Paystack's opening claim, not the settled truth. The only thing taken from it
// is the reference, which is used to find OUR payment row; the amount and
// status are then re-read from the Paystack API by reconcilePayment.
type paystackWebhookPayload struct {
	Event string `json:"event"`
	Data  struct {
		Reference string `json:"reference"`
	} `json:"data"`
}

// validPaystackSignature reports whether signature is the hex HMAC-SHA512 of
// body under secret -- the scheme Paystack documents for webhooks.
//
// The comparison is hmac.Equal, which runs in constant time. A byte-by-byte
// string comparison would leak, through how long it takes to fail, how many
// leading characters of a forged signature were correct, which is exactly the
// information needed to forge one.
func validPaystackSignature(secret string, body []byte, signature string) bool {
	signature = strings.TrimSpace(signature)
	if signature == "" || secret == "" {
		return false
	}

	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(expected), []byte(signature))
}

// PaystackWebhook records payments Paystack reports as settled, without
// depending on the student's browser still being open.
//
// It is registered on the ROOT router rather than the authenticated subtree,
// and that is not an oversight. Paystack has no account here and sends no JWT,
// so a session check would reject every delivery with a 401 -- and because
// Paystack then retries silently, the failure would look like nothing at all
// was wrong while no payment was ever recorded. The request is authenticated
// instead by its signature, which is the only credential Paystack can present
// and proves the body came from someone holding the secret key.
//
// The response code is chosen to control Paystack's retry behaviour, and the
// rule is: only ask for a retry when retrying could produce a different result.
// A retry cannot help with a request we will always reject (a bad signature, a
// payload we do not understand, a reference that is not ours), so those are
// answered 200 and logged, which stops Paystack retrying forever. Only a
// transient failure on our side -- the database being unreachable, Paystack's
// own API erroring -- returns 5xx, because that one is worth retrying.
func (h *PaymentHandler) PaystackWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if h.PaystackService == nil {
		writeJSONError(w, http.StatusInternalServerError, "Payment gateway is not configured")
		return
	}

	// The signature covers the exact bytes Paystack sent, so the body must be
	// read raw and verified before anything parses or interprets it. Reading it
	// through a json.Decoder first and re-encoding would change whitespace and
	// key order and break every comparison.
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBody))
	if err != nil {
		log.Printf("Paystack webhook rejected: could not read the request body: %v", err)
		writeJSONError(w, http.StatusBadRequest, "Invalid webhook body")
		return
	}

	secret := strings.TrimSpace(os.Getenv("PAYSTACK_SECRET_KEY"))
	if secret == "" {
		// Without the key there is no way to tell a real webhook from a forged
		// one, so none may be accepted. This is a configuration error, worth
		// retrying once someone sets the variable.
		log.Printf("Paystack webhook rejected: PAYSTACK_SECRET_KEY is not set, so the signature cannot be verified")
		writeJSONError(w, http.StatusInternalServerError, "Payment gateway is not configured")
		return
	}

	if !validPaystackSignature(secret, body, r.Header.Get(paystackSignatureHeader)) {
		// Rejected and NOT retried: a request that fails the signature will
		// fail it again, so a 401 is the honest answer. Nothing about the body
		// is logged -- an unsigned payload is attacker-supplied text.
		log.Printf("Paystack webhook rejected: the %s header did not match the request body", paystackSignatureHeader)
		writeJSONError(w, http.StatusUnauthorized, "Invalid signature")
		return
	}

	// Past this line the body is authenticated as coming from Paystack.
	var payload paystackWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		log.Printf("Paystack webhook rejected: signed but not parseable: %v", err)
		writeJSONError(w, http.StatusBadRequest, "Invalid webhook payload")
		return
	}

	reference := strings.TrimSpace(payload.Data.Reference)
	if reference == "" {
		log.Printf("Paystack webhook %q carried no transaction reference; acknowledged without action", payload.Event)
		writeWebhookAck(w, "ignored: no reference")
		return
	}

	// Paystack emits many events (transfers, subscriptions, refunds...). Only
	// charge events say anything about whether a fee was paid. Anything else is
	// acknowledged so it stops being retried, and otherwise left alone.
	switch payload.Event {
	case "charge.success", "charge.failed":
	default:
		log.Printf("Paystack webhook %q for reference %s acknowledged without action", payload.Event, reference)
		writeWebhookAck(w, "ignored: event not handled")
		return
	}

	payment, err := h.paymentByReference(reference)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// A reference this database has never seen. InitializePayment writes
			// the pending row BEFORE calling Paystack, so every reference this
			// application created has a row here -- which means this one belongs
			// to another environment or another system entirely. It is
			// acknowledged (not 404'd) so Paystack stops redelivering it, and
			// crucially it is NOT recorded: "a reference exists" is not evidence
			// that this school was paid.
			log.Printf("Paystack webhook %q referenced %s, which does not belong to this deployment; acknowledged without action", payload.Event, reference)
			writeWebhookAck(w, "ignored: unknown reference")
			return
		}
		log.Printf("Paystack webhook for reference %s could not load the payment: %v", reference, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to process webhook")
		return
	}

	// The payload's own status/amount are not consulted. reconcilePayment asks
	// Paystack's API what the transaction actually settled as, compares the
	// amount in kobo and the currency against what this application expected to
	// charge, and only then records the result. It is idempotent, so a
	// redelivered webhook, a webhook racing the student's browser, and a
	// repeated delivery after a successful one all resolve to a single recorded
	// payment and a single receipt email.
	newStatus, err := h.reconcilePayment(r.Context(), payment)
	if err != nil {
		// Genuinely worth retrying: either our database or Paystack's API
		// failed, and both are transient.
		log.Printf("Paystack webhook for reference %s failed to reconcile: %v", reference, err)
		writeJSONError(w, http.StatusInternalServerError, "Failed to process webhook")
		return
	}

	log.Printf("Paystack webhook %q for reference %s reconciled as %q", payload.Event, reference, newStatus)
	writeWebhookAck(w, newStatus)
}

// writeWebhookAck answers a webhook that has been fully handled, or
// deliberately not handled, with the 200 that tells Paystack to stop
// redelivering it.
func writeWebhookAck(w http.ResponseWriter, note string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{"status": "ok", "detail": note})
}
