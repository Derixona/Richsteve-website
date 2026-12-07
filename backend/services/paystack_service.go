package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// paystackBaseURL is Paystack's API host. It has always been api.paystack.co
// (git log -S'api.paystack' shows no other value in this repository's history),
// and it is correct as written.
//
// It is called out here only to record what it is NOT: an earlier investigation
// of the "Pay Now" failure blamed this constant, claiming the host was
// api.paystack.com and that the misspelling was returning HTML challenge pages.
// Neither was true -- the constant never changed and the API was never the
// problem. The real cause was a second transaction being initialized in the
// browser against the reference this server had already used; see
// frontend/templates/student/payment.html, which now follows the hosted
// checkout URL instead of initializing a transaction of its own.
// paystackBaseURL is a variable, not a constant, for the same reason
// brevoEndpoint is one in the email package: a test can point the real
// request-building code at an httptest server and assert on the exact JSON
// sent, split fields included, without a Paystack account or the network.
// Everywhere outside tests it is this URL.
var paystackBaseURL = "https://api.paystack.co"

// paystackHTTPClient is shared across calls; Paystack's API is reasonably
// fast, but a generous timeout avoids hanging a request forever if their
// side (or the network) stalls.
var paystackHTTPClient = &http.Client{Timeout: 15 * time.Second}

// PaystackService is a minimal client for the Paystack Transactions API.
// It is intentionally small (no third-party SDK) -- just enough to
// initialize a transaction and, crucially, independently re-verify it
// server-side afterwards. The browser's report of a payment's outcome is
// NEVER trusted directly; VerifyTransaction is the only source of truth.
type PaystackService struct{}

// NewPaystackService constructs a PaystackService. The secret key is read
// from PAYSTACK_SECRET_KEY on every call (not cached at construction time)
// so it can be configured or rotated without restarting the process.
func NewPaystackService() *PaystackService {
	return &PaystackService{}
}

func (s *PaystackService) secretKey() (string, error) {
	key := strings.TrimSpace(os.Getenv("PAYSTACK_SECRET_KEY"))
	if key == "" {
		return "", fmt.Errorf("PAYSTACK_SECRET_KEY is not configured")
	}
	return key, nil
}

type paystackInitializeRequest struct {
	Email       string                 `json:"email"`
	Amount      int64                  `json:"amount"`
	Reference   string                 `json:"reference"`
	CallbackURL string                 `json:"callback_url,omitempty"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
	// Single-subaccount split (Option A of the fee/charge separation): when
	// Subaccount is set, TransactionCharge kobo of Amount settles to that
	// subaccount and the remainder to the main account. Bearer "subaccount"
	// makes the subaccount bear Paystack's processing fee, so the fee is
	// deducted from the school-charge share and the main fee arrives intact.
	// All three are omitted entirely on a plain (unsplit) transaction.
	Subaccount        string `json:"subaccount,omitempty"`
	TransactionCharge int64  `json:"transaction_charge,omitempty"`
	Bearer            string `json:"bearer,omitempty"`
}

type paystackInitializeResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		AuthorizationURL string `json:"authorization_url"`
		AccessCode       string `json:"access_code"`
		Reference        string `json:"reference"`
	} `json:"data"`
}

// InitializeTransaction asks Paystack to start a new transaction. amountKobo
// must already be expressed in kobo (naira * 100). It returns the hosted
// checkout URL and access code Paystack generated for this transaction.
func (s *PaystackService) InitializeTransaction(email string, amountKobo int64, reference string, callbackURL string, metadata map[string]interface{}) (string, string, error) {
	return s.initialize(email, amountKobo, reference, callbackURL, metadata, "", 0)
}

// InitializeTransactionWithSplit is InitializeTransaction with the school's
// fee/charge split applied: chargeKobo (the school payment charge portion of
// amountKobo, already in kobo) settles to the given charge subaccount, the
// remainder -- the main fee -- settles to the main account, and the
// subaccount bears Paystack's processing fee. An empty subaccount or a
// non-positive charge falls back to a plain unsplit transaction, which is
// also what happens while PAYSTACK_CHARGE_SUBACCOUNT is unset.
func (s *PaystackService) InitializeTransactionWithSplit(email string, amountKobo int64, reference string, callbackURL string, metadata map[string]interface{}, subaccount string, chargeKobo int64) (string, string, error) {
	subaccount = strings.TrimSpace(subaccount)
	if subaccount == "" || chargeKobo <= 0 || chargeKobo >= amountKobo {
		return s.initialize(email, amountKobo, reference, callbackURL, metadata, "", 0)
	}
	return s.initialize(email, amountKobo, reference, callbackURL, metadata, subaccount, chargeKobo)
}

func (s *PaystackService) initialize(email string, amountKobo int64, reference string, callbackURL string, metadata map[string]interface{}, subaccount string, chargeKobo int64) (authorizationURL string, accessCode string, err error) {
	key, err := s.secretKey()
	if err != nil {
		return "", "", err
	}
	email = strings.TrimSpace(email)
	if email == "" {
		return "", "", fmt.Errorf("email is required to initialize a Paystack transaction")
	}
	if amountKobo <= 0 {
		return "", "", fmt.Errorf("amount must be greater than 0")
	}
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return "", "", fmt.Errorf("reference is required to initialize a Paystack transaction")
	}

	payload := paystackInitializeRequest{
		Email:       email,
		Amount:      amountKobo,
		Reference:   reference,
		CallbackURL: callbackURL,
		Metadata:    metadata,
	}
	if subaccount != "" {
		payload.Subaccount = subaccount
		payload.TransactionCharge = chargeKobo
		payload.Bearer = "subaccount"
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", "", fmt.Errorf("encode Paystack initialize request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, paystackBaseURL+"/transaction/initialize", bytes.NewReader(body))
	if err != nil {
		return "", "", fmt.Errorf("build Paystack initialize request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")

	resp, err := paystackHTTPClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("call Paystack initialize endpoint: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", fmt.Errorf("read Paystack initialize response: %w", err)
	}

	var parsed paystackInitializeResponse
	if jsonErr := json.Unmarshal(respBody, &parsed); jsonErr != nil {
		return "", "", fmt.Errorf("parse Paystack initialize response (HTTP %d): %w", resp.StatusCode, jsonErr)
	}
	if resp.StatusCode != http.StatusOK || !parsed.Status {
		message := strings.TrimSpace(parsed.Message)
		if message == "" {
			message = fmt.Sprintf("Paystack returned HTTP %d", resp.StatusCode)
		}
		return "", "", fmt.Errorf("Paystack initialize failed: %s", message)
	}
	if parsed.Data.AuthorizationURL == "" {
		return "", "", fmt.Errorf("Paystack initialize response did not include an authorization URL")
	}
	return parsed.Data.AuthorizationURL, parsed.Data.AccessCode, nil
}

type paystackVerifyResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		Status   string `json:"status"`
		Amount   int64  `json:"amount"`
		Currency string `json:"currency"`
	} `json:"data"`
}

// VerifyTransaction independently asks Paystack for the true status and
// amount of a transaction by its reference. amountKobo is returned in kobo,
// exactly as Paystack reports it -- callers must compare it against the
// expected amount converted with helpers.NairaToKobo. Dividing by 100 and
// comparing floats instead reintroduces exactly the rounding error that
// shared conversion exists to avoid, and a false mismatch there marks a
// paid transaction failed.
//
// currency is returned so the caller can reject a transaction settled in a
// different currency whose numeric amount happens to match.
func (s *PaystackService) VerifyTransaction(reference string) (status string, amountKobo int64, currency string, rawResponse string, err error) {
	key, err := s.secretKey()
	if err != nil {
		return "", 0, "", "", err
	}
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return "", 0, "", "", fmt.Errorf("reference is required to verify a Paystack transaction")
	}

	req, err := http.NewRequest(http.MethodGet, paystackBaseURL+"/transaction/verify/"+url.PathEscape(reference), nil)
	if err != nil {
		return "", 0, "", "", fmt.Errorf("build Paystack verify request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)

	resp, err := paystackHTTPClient.Do(req)
	if err != nil {
		return "", 0, "", "", fmt.Errorf("call Paystack verify endpoint: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", 0, "", "", fmt.Errorf("read Paystack verify response: %w", err)
	}
	rawResponse = string(respBody)

	var parsed paystackVerifyResponse
	if jsonErr := json.Unmarshal(respBody, &parsed); jsonErr != nil {
		return "", 0, "", rawResponse, fmt.Errorf("parse Paystack verify response (HTTP %d): %w", resp.StatusCode, jsonErr)
	}
	if resp.StatusCode != http.StatusOK || !parsed.Status {
		message := strings.TrimSpace(parsed.Message)
		if message == "" {
			message = fmt.Sprintf("Paystack returned HTTP %d", resp.StatusCode)
		}
		return "", 0, "", rawResponse, fmt.Errorf("Paystack verify failed: %s", message)
	}
	return parsed.Data.Status, parsed.Data.Amount, parsed.Data.Currency, rawResponse, nil
}
