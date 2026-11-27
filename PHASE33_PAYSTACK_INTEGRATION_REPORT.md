# RICHSTEVE ACADEMY SCHOOL MANAGEMENT SYSTEM
# PHASE 33 — PAYSTACK INTEGRATION REPORT

**Document Version:** 1.0.0  
**Integration Type:** Single-Subaccount Split Payment Architecture  
**Date:** November 25, 2026  
**Status:** VALIDATED  

---

## 1. Paystack Transactions API Contract

### 1.1 Endpoint
`POST https://api.paystack.co/transaction/initialize`

### 1.2 Payload Specifications
```json
{
  "email": "student@richsteveschool.com.ng",
  "amount": 5200000,
  "reference": "RCCU-102-1764069812-1",
  "callback_url": "http://localhost:8080/student/payment",
  "subaccount": "ACCT_DEVELOPER_CHARGES",
  "transaction_charge": 5000000,
  "bearer": "subaccount",
  "metadata": {
    "student_id": 102,
    "reg_number": "RC-0102",
    "fee_type": "Tuition",
    "session_id": 1,
    "term_id": 2,
    "principal_kobo": 5000000,
    "charges_kobo": 200000
  }
}
```

### 1.3 Key Field Semantics
- `amount` (int64 kobo): Total gross amount charged to the payer card / account.
- `transaction_charge` (int64 kobo): Amount allocated to the **Main Merchant Account (School)**.
- `subaccount` (string): Paystack account code for the developer/platform fee destination.
- `bearer` (string): Strictly `"subaccount"`. Under Paystack rules, this causes the transaction processing fee to be subtracted exclusively from the subaccount's payout.
- `metadata`: Contains immutable reference IDs for server-side reconciliation and verification.

---

## 2. Paystack Verification API Contract

### 2.1 Endpoint
`GET https://api.paystack.co/transaction/verify/{reference}`

### 2.2 Response Parsing & Fee Capture
The verify response contains Paystack's transaction outcome and actual processing fee in `data.fees`:
```json
{
  "status": true,
  "message": "Verification successful",
  "data": {
    "status": "success",
    "reference": "RCCU-102-1764069812-1",
    "amount": 5200000,
    "currency": "NGN",
    "fees": 88000,
    "subaccount": {
      "subaccount_code": "ACCT_DEVELOPER_CHARGES"
    }
  }
}
```
In `backend/services/paystack_service.go`, `ParseVerifyFees` extracts `data.fees` as integer kobo ($88,000\text{ kobo} \equiv \text{₦}880.00$).

---

## 3. Webhook Reconciliation & Idempotency

- Webhooks arrive at `/webhook/paystack` signed with HMAC-SHA512.
- The webhook handler extracts the reference and invokes `reconcilePayment`.
- Idempotency is enforced by atomic update:
  ```sql
  WHERE id = $4 AND payment_status NOT IN ('success', 'failed')
  ```
- If already settled, the update is a no-op, preventing duplicate receipt emails or ledger updates.
- If migration 038 is applied, `reconcilePayment` records actual fees and net bank settlement distributions into `payment_settlements`.
