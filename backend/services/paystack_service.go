package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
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
const paystackBaseURL = "https://api.paystack.co"

const paystackHTTPTimeout = 15 * time.Second

// paystackHTTPClient is shared across calls; Paystack's API is reasonably
// fast, but a hard timeout avoids hanging a request forever if their
// side (or the network) stalls.
var paystackHTTPClient = &http.Client{Timeout: paystackHTTPTimeout}

// PaystackService is a minimal client for the Paystack Transactions API.
// It is intentionally small (no third-party SDK) -- just enough to
// initialize a transaction and, crucially, independently re-verify it
// server-side afterwards. The browser's report of a payment's outcome is
// NEVER trusted directly; VerifyTransaction is the only source of truth.
type PaystackService struct {
	baseURL string
}

// PaystackInitError distinguishes a deterministic pre-flight or Paystack API
// rejection (where no checkout reference was created) from an ambiguous timeout,
// transport, or 5xx error (where Paystack may have created the transaction).
type PaystackInitError struct {
	ConfirmedRejection bool
	StatusCode         int
	Err                error
}

func (e *PaystackInitError) Error() string { return e.Err.Error() }
func (e *PaystackInitError) Unwrap() error { return e.Err }

// IsConfirmedPaystackInitRejection reports whether err represents a confirmed
// refusal from Paystack (or pre-request validation before sending HTTP) where
// no checkout transaction could have been created.
func IsConfirmedPaystackInitRejection(err error) bool {
	var initErr *PaystackInitError
	return errors.As(err, &initErr) && initErr.ConfirmedRejection
}

// PaystackVerifyError classifies Paystack transaction verification errors,
// distinguishing confirmed missing references from transient failures.
type PaystackVerifyError struct {
	ReferenceNotFound bool
	StatusCode        int
	Err               error
}

func (e *PaystackVerifyError) Error() string { return e.Err.Error() }
func (e *PaystackVerifyError) Unwrap() error { return e.Err }

// IsPaystackReferenceNotFound reports whether Paystack explicitly answered that
// the queried reference does not exist.
func IsPaystackReferenceNotFound(err error) bool {
	var verifyErr *PaystackVerifyError
	return errors.As(err, &verifyErr) && verifyErr.ReferenceNotFound
}

// NewPaystackService constructs a PaystackService. The secret key is read
// from PAYSTACK_SECRET_KEY on every call (not cached at construction time)
// so it can be configured or rotated without restarting the process.
func NewPaystackService() *PaystackService {
	return &PaystackService{}
}

// NewPaystackServiceWithBaseURL constructs a PaystackService targeting a custom
// base URL (used in httptest.Server unit/integration tests).
func NewPaystackServiceWithBaseURL(baseURL string) *PaystackService {
	return &PaystackService{baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/")}
}

func (s *PaystackService) apiBaseURL() string {
	if s != nil && strings.TrimSpace(s.baseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(s.baseURL), "/")
	}
	return paystackBaseURL
}

func (s *PaystackService) secretKey() (string, error) {
	key := strings.TrimSpace(os.Getenv("PAYSTACK_SECRET_KEY"))
	if key == "" {
		return "", fmt.Errorf("PAYSTACK_SECRET_KEY is not configured")
	}
	return key, nil
}

type paystackInitializeRequest struct {
	Email             string                 `json:"email"`
	Amount            int64                  `json:"amount"`
	Reference         string                 `json:"reference"`
	CallbackURL       string                 `json:"callback_url,omitempty"`
	Subaccount        string                 `json:"subaccount,omitempty"`
	TransactionCharge int64                  `json:"transaction_charge,omitempty"`
	Bearer            string                 `json:"bearer,omitempty"`
	Metadata          map[string]interface{} `json:"metadata,omitempty"`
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

func resolvePaystackBearer(b string) string {
	switch strings.ToLower(strings.TrimSpace(b)) {
	case "charges_account", "subaccount":
		return "subaccount"
	case "school", "school_account", "account":
		return "account"
	default:
		return "subaccount"
	}
}

// InitializeTransaction asks Paystack to start a standard direct transaction.
func (s *PaystackService) InitializeTransaction(email string, amountKobo int64, reference string, callbackURL string, metadata map[string]interface{}) (authorizationURL string, accessCode string, err error) {
	return s.InitializeSplitTransaction(email, amountKobo, reference, callbackURL, "", 0, "", metadata)
}

// InitializeSplitTransaction asks Paystack to start a new transaction, optionally configuring
// single-subaccount split settlement.
//
// Under Paystack's single-subaccount split mechanics:
//   - amount is the gross charge (principal + charges)
//   - subaccount is the developer charges subaccount code
//   - transaction_charge is the amount allocated to the Main Merchant Account (the school)
//   - bearer specifies who absorbs Paystack's processing fees ("subaccount" to shield school principal)
func (s *PaystackService) InitializeSplitTransaction(
	email string,
	amountKobo int64,
	reference string,
	callbackURL string,
	subaccount string,
	transactionChargeKobo int64,
	bearer string,
	metadata map[string]interface{},
) (authorizationURL string, accessCode string, err error) {
	key, err := s.secretKey()
	if err != nil {
		return "", "", &PaystackInitError{ConfirmedRejection: true, Err: err}
	}
	email = strings.TrimSpace(email)
	if email == "" {
		return "", "", &PaystackInitError{ConfirmedRejection: true, Err: fmt.Errorf("email is required to initialize a Paystack transaction")}
	}
	if amountKobo <= 0 {
		return "", "", &PaystackInitError{ConfirmedRejection: true, Err: fmt.Errorf("amount must be greater than 0")}
	}
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return "", "", &PaystackInitError{ConfirmedRejection: true, Err: fmt.Errorf("reference is required to initialize a Paystack transaction")}
	}

	payload := paystackInitializeRequest{
		Email:       email,
		Amount:      amountKobo,
		Reference:   reference,
		CallbackURL: callbackURL,
		Metadata:    metadata,
	}

	subaccount = strings.TrimSpace(subaccount)
	if subaccount != "" {
		payload.Subaccount = subaccount
		payload.TransactionCharge = transactionChargeKobo
		payload.Bearer = resolvePaystackBearer(bearer)
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", "", &PaystackInitError{ConfirmedRejection: true, Err: fmt.Errorf("encode Paystack initialize request: %w", err)}
	}

	reqCtx, cancel := context.WithTimeout(context.Background(), paystackHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, s.apiBaseURL()+"/transaction/initialize", bytes.NewReader(body))
	if err != nil {
		return "", "", &PaystackInitError{ConfirmedRejection: true, Err: fmt.Errorf("build Paystack initialize request: %w", err)}
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")

	resp, err := paystackHTTPClient.Do(req)
	if err != nil {
		return "", "", &PaystackInitError{ConfirmedRejection: false, Err: fmt.Errorf("call Paystack initialize endpoint: %w", err)}
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", &PaystackInitError{ConfirmedRejection: false, StatusCode: resp.StatusCode, Err: fmt.Errorf("read Paystack initialize response: %w", err)}
	}

	var parsed paystackInitializeResponse
	if jsonErr := json.Unmarshal(respBody, &parsed); jsonErr != nil {
		return "", "", &PaystackInitError{ConfirmedRejection: false, StatusCode: resp.StatusCode, Err: fmt.Errorf("parse Paystack initialize response (HTTP %d): %w", resp.StatusCode, jsonErr)}
	}
	if resp.StatusCode != http.StatusOK || !parsed.Status {
		message := strings.TrimSpace(parsed.Message)
		if message == "" {
			message = fmt.Sprintf("Paystack returned HTTP %d", resp.StatusCode)
		}
		confirmed := resp.StatusCode >= 400 && resp.StatusCode < 500 || (resp.StatusCode == http.StatusOK && !parsed.Status)
		return "", "", &PaystackInitError{ConfirmedRejection: confirmed, StatusCode: resp.StatusCode, Err: fmt.Errorf("Paystack initialize failed: %s", message)}
	}
	if parsed.Data.AuthorizationURL == "" {
		return "", "", &PaystackInitError{ConfirmedRejection: false, StatusCode: resp.StatusCode, Err: fmt.Errorf("Paystack initialize response did not include an authorization URL")}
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
		Fees     int64  `json:"fees,omitempty"`
	} `json:"data"`
}

// ParseVerifyFees extracts actual gateway fees in kobo from the raw Paystack verify JSON response.
func ParseVerifyFees(rawResponse string) (int64, error) {
	if strings.TrimSpace(rawResponse) == "" {
		return 0, nil
	}
	var parsed paystackVerifyResponse
	if err := json.Unmarshal([]byte(rawResponse), &parsed); err != nil {
		return 0, fmt.Errorf("unmarshal verify response fees: %w", err)
	}
	return parsed.Data.Fees, nil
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

	reqCtx, cancel := context.WithTimeout(context.Background(), paystackHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, s.apiBaseURL()+"/transaction/verify/"+url.PathEscape(reference), nil)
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
		lowerMsg := strings.ToLower(message)
		notFound := resp.StatusCode == http.StatusNotFound ||
			(resp.StatusCode == http.StatusBadRequest && (strings.Contains(lowerMsg, "not found") || strings.Contains(lowerMsg, "does not exist")))
		return "", 0, "", rawResponse, &PaystackVerifyError{
			ReferenceNotFound: notFound,
			StatusCode:        resp.StatusCode,
			Err:               fmt.Errorf("Paystack verify failed: %s", message),
		}
	}
	return parsed.Data.Status, parsed.Data.Amount, parsed.Data.Currency, rawResponse, nil
}

// PaystackRefundVerification holds the authenticated server-side Paystack refund verification result.
type PaystackRefundVerification struct {
	ProviderRefundID     int64     `json:"provider_refund_id"`
	ProviderRefundRef    string    `json:"provider_refund_ref"`
	TransactionReference string    `json:"transaction_reference,omitempty"`
	Status               string    `json:"status"`
	AmountKobo           int64     `json:"amount_kobo"`
	Currency             string    `json:"currency"`
	VerificationSource   string    `json:"verification_source"`
	VerifiedAt           time.Time `json:"verified_at"`
	PayloadHash          string    `json:"payload_hash"`
	RawResponse          string    `json:"-"`
}

// PaystackDisputeVerification holds the authenticated server-side Paystack dispute verification result.
type PaystackDisputeVerification struct {
	ProviderDisputeRef   string    `json:"provider_dispute_ref"`
	DisputeID            int64     `json:"dispute_id"`
	Status               string    `json:"status"`
	Resolution           string    `json:"resolution,omitempty"`
	RefundAmountKobo     int64     `json:"refund_amount_kobo"`
	Currency             string    `json:"currency"`
	TransactionReference string    `json:"transaction_reference,omitempty"`
	VerificationSource   string    `json:"verification_source"`
	VerifiedAt           time.Time `json:"verified_at"`
	PayloadHash          string    `json:"payload_hash"`
	RawResponse          string    `json:"-"`
}

type paystackRefundRecord struct {
	ID                   int64           `json:"id"`
	Reference            *string         `json:"reference"`
	TransactionRef       *string         `json:"transaction_reference"`
	Transaction          json.RawMessage `json:"transaction"`
	Amount               int64           `json:"amount"`
	Currency             *string         `json:"currency"`
	Status               string          `json:"status"`
	RefundedAt           *string         `json:"refunded_at"`
	CustomerNote         *string         `json:"customer_note"`
	MerchantNote         *string         `json:"merchant_note"`
}

type paystackDisputeRecord struct {
	ID                int64           `json:"id"`
	Status            string          `json:"status"`
	Resolution        *string         `json:"resolution"`
	Category          *string         `json:"category"`
	Domain            *string         `json:"domain"`
	RefundAmount      *int64          `json:"refund_amount"`
	Currency          *string         `json:"currency"`
	DueAt             *string         `json:"due_at"`
	ResolvedAt        *string         `json:"resolved_at"`
	Bin               *string         `json:"bin"`
	Last4             *string         `json:"last4"`
	TransactionRef    *string         `json:"transaction_reference"`
	Transaction       json.RawMessage `json:"transaction"`
	RefundTransaction json.RawMessage `json:"refund_transaction"`
	Messages          json.RawMessage `json:"messages"`
}

func (s *PaystackService) doAuthenticatedGET(endpointPath string) (int, []byte, string, error) {
	key, err := s.secretKey()
	if err != nil {
		return 0, nil, "", err
	}
	reqCtx, cancel := context.WithTimeout(context.Background(), paystackHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, s.apiBaseURL()+endpointPath, nil)
	if err != nil {
		return 0, nil, "", fmt.Errorf("build Paystack GET request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)

	resp, err := paystackHTTPClient.Do(req)
	if err != nil {
		return 0, nil, "", fmt.Errorf("call Paystack GET %s: %w", endpointPath, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, "", fmt.Errorf("read Paystack GET %s response: %w", endpointPath, err)
	}
	sum := sha256.Sum256(respBody)
	return resp.StatusCode, respBody, hex.EncodeToString(sum[:]), nil
}

func extractTxRefFromRaw(topLevel *string, rawTx json.RawMessage) string {
	if topLevel != nil && strings.TrimSpace(*topLevel) != "" {
		return strings.TrimSpace(*topLevel)
	}
	trimmed := strings.TrimSpace(string(rawTx))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var obj struct {
		Reference *string `json:"reference"`
	}
	if err := json.Unmarshal(rawTx, &obj); err == nil && obj.Reference != nil {
		return strings.TrimSpace(*obj.Reference)
	}
	return ""
}

func buildRefundVerification(rec paystackRefundRecord, source, payloadHash, rawResp string, now time.Time) PaystackRefundVerification {
	ref := ""
	if rec.Reference != nil {
		ref = strings.TrimSpace(*rec.Reference)
	}
	if ref == "" && rec.ID > 0 {
		ref = fmt.Sprintf("paystack-refund-%d", rec.ID)
	}
	curr := ""
	if rec.Currency != nil {
		curr = strings.ToUpper(strings.TrimSpace(*rec.Currency))
	}
	return PaystackRefundVerification{
		ProviderRefundID:     rec.ID,
		ProviderRefundRef:    ref,
		TransactionReference: extractTxRefFromRaw(rec.TransactionRef, rec.Transaction),
		Status:               strings.ToLower(strings.TrimSpace(rec.Status)),
		AmountKobo:           rec.Amount,
		Currency:             curr,
		VerificationSource:   source,
		VerifiedAt:           now,
		PayloadHash:          payloadHash,
		RawResponse:          rawResp,
	}
}

// FetchRefundByID performs a read-only GET /refund/{id} lookup against Paystack.
// It never initiates or retries a refund; refunds are executed manually in the Paystack Dashboard.
func (s *PaystackService) FetchRefundByID(refundID int64) (*PaystackRefundVerification, error) {
	if refundID <= 0 {
		return nil, fmt.Errorf("refundID must be positive")
	}
	statusCode, respBody, payloadHash, err := s.doAuthenticatedGET("/refund/" + strconv.FormatInt(refundID, 10))
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Status  bool                 `json:"status"`
		Message string               `json:"message"`
		Data    paystackRefundRecord `json:"data"`
	}
	if jsonErr := json.Unmarshal(respBody, &parsed); jsonErr != nil {
		return nil, fmt.Errorf("parse Paystack fetch refund response (HTTP %d): %w", statusCode, jsonErr)
	}
	if statusCode != http.StatusOK || !parsed.Status {
		msg := strings.TrimSpace(parsed.Message)
		if msg == "" {
			msg = fmt.Sprintf("Paystack returned HTTP %d", statusCode)
		}
		return nil, &PaystackVerifyError{
			ReferenceNotFound: statusCode == http.StatusNotFound,
			StatusCode:        statusCode,
			Err:               fmt.Errorf("Paystack fetch refund failed: %s", msg),
		}
	}
	v := buildRefundVerification(parsed.Data, "paystack_refund_fetch", payloadHash, string(respBody), time.Now().UTC())
	return &v, nil
}

// FindRefundByReference performs a read-only GET /refund?reference=... lookup against Paystack.
func (s *PaystackService) FindRefundByReference(reference string) ([]PaystackRefundVerification, error) {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return nil, fmt.Errorf("reference is required to search Paystack refunds")
	}
	statusCode, respBody, payloadHash, err := s.doAuthenticatedGET("/refund?reference=" + url.QueryEscape(reference))
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Status  bool                   `json:"status"`
		Message string                 `json:"message"`
		Data    []paystackRefundRecord `json:"data"`
	}
	if jsonErr := json.Unmarshal(respBody, &parsed); jsonErr != nil {
		return nil, fmt.Errorf("parse Paystack list refunds response (HTTP %d): %w", statusCode, jsonErr)
	}
	if statusCode != http.StatusOK || !parsed.Status {
		msg := strings.TrimSpace(parsed.Message)
		if msg == "" {
			msg = fmt.Sprintf("Paystack returned HTTP %d", statusCode)
		}
		return nil, &PaystackVerifyError{
			ReferenceNotFound: statusCode == http.StatusNotFound,
			StatusCode:        statusCode,
			Err:               fmt.Errorf("Paystack list refunds failed: %s", msg),
		}
	}

	now := time.Now().UTC()
	raw := string(respBody)
	out := make([]PaystackRefundVerification, 0, len(parsed.Data))
	for _, rec := range parsed.Data {
		out = append(out, buildRefundVerification(rec, "paystack_refund_list", payloadHash, raw, now))
	}
	return out, nil
}

// FetchDisputeByID performs a read-only GET /dispute/{id} lookup against Paystack,
// handling nullable Paystack dispute response fields safely.
func (s *PaystackService) FetchDisputeByID(disputeID string) (*PaystackDisputeVerification, error) {
	disputeID = strings.TrimSpace(disputeID)
	if disputeID == "" {
		return nil, fmt.Errorf("disputeID is required to fetch a Paystack dispute")
	}
	statusCode, respBody, payloadHash, err := s.doAuthenticatedGET("/dispute/" + url.PathEscape(disputeID))
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Status  bool                  `json:"status"`
		Message string                `json:"message"`
		Data    paystackDisputeRecord `json:"data"`
	}
	if jsonErr := json.Unmarshal(respBody, &parsed); jsonErr != nil {
		return nil, fmt.Errorf("parse Paystack fetch dispute response (HTTP %d): %w", statusCode, jsonErr)
	}
	if statusCode != http.StatusOK || !parsed.Status {
		msg := strings.TrimSpace(parsed.Message)
		if msg == "" {
			msg = fmt.Sprintf("Paystack returned HTTP %d", statusCode)
		}
		return nil, &PaystackVerifyError{
			ReferenceNotFound: statusCode == http.StatusNotFound,
			StatusCode:        statusCode,
			Err:               fmt.Errorf("Paystack fetch dispute failed: %s", msg),
		}
	}

	d := parsed.Data
	disputeRef := disputeID
	if d.ID > 0 {
		disputeRef = strconv.FormatInt(d.ID, 10)
	}
	resolution := ""
	if d.Resolution != nil {
		resolution = strings.ToLower(strings.TrimSpace(*d.Resolution))
	}
	var refundAmt int64
	if d.RefundAmount != nil {
		refundAmt = *d.RefundAmount
	}
	curr := ""
	if d.Currency != nil {
		curr = strings.ToUpper(strings.TrimSpace(*d.Currency))
	}
	if curr == "" && len(d.Transaction) > 0 && string(d.Transaction) != "null" {
		var txObj struct {
			Amount   *int64  `json:"amount"`
			Currency *string `json:"currency"`
		}
		if json.Unmarshal(d.Transaction, &txObj) == nil {
			if refundAmt == 0 && txObj.Amount != nil {
				refundAmt = *txObj.Amount
			}
			if txObj.Currency != nil {
				curr = strings.ToUpper(strings.TrimSpace(*txObj.Currency))
			}
		}
	}

	return &PaystackDisputeVerification{
		ProviderDisputeRef:   disputeRef,
		DisputeID:            d.ID,
		Status:               strings.ToLower(strings.TrimSpace(d.Status)),
		Resolution:           resolution,
		RefundAmountKobo:     refundAmt,
		Currency:             curr,
		TransactionReference: extractTxRefFromRaw(d.TransactionRef, d.Transaction),
		VerificationSource:   "paystack_dispute_fetch",
		VerifiedAt:           time.Now().UTC(),
		PayloadHash:          payloadHash,
		RawResponse:          string(respBody),
	}, nil
}
