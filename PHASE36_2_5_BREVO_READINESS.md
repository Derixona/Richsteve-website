# Phase 36.2.5 — Brevo Email and SMS Readiness

**Project:** Richsteve Academy School Management System  
**Phase Status:** **BLOCKED (Brevo IP Allowlisting Causing HTTP 401; Sender Authentication Unverified; SMS Intentionally Disabled)**  
**Safety Compliance:** Zero real emails or SMS sent, `SMS_ENABLED` left disabled (`false`), zero secrets exposed.

---

## 1. Initial State & Historical Evidence

Inspected [phase36-2-evidence/logs/brevo_readonly_probe.json](file:///home/student/Richsteve-website/phase36-2-evidence/logs/brevo_readonly_probe.json):

- `mail_provider`: `"brevo"`
- `mail_from`: `"noreply@richsteveschool.com.ng"`
- `mail_from_name`: `"Richsteve School"`
- `sms_enabled`: `"false"`
- `sms_sender`: `"Richsteve School"` (`sms_sender_len`: `16`)
- `email_and_sms_keys_identical`: `true`
- `account_status_http`: `401`
- `senders_http`: `401` with body:
  ```json
  {
    "message": "We have detected you are using an unrecognised IP address 153.67.71.126. If you performed this action make sure to add the new IP address in this link: https://app.brevo.com/security/authorised_ips",
    "code": "unauthorized"
  }
  ```
- `templates_http`: `401`
- `invalid_key_http`: `401` (`"Key not found"`)

---

## 2. Email Readiness Audit

### 2.1 API Authentication & Root Cause of HTTP 401 ([email/mailer.go](file:///home/student/Richsteve-website/backend/email/mailer.go), [email/brevo.go](file:///home/student/Richsteve-website/backend/email/brevo.go))
- **Transport Selection (`mailProvider`):** Uses `MAIL_PROVIDER` (`"brevo"` or `"smtp"`). When unset, selects `"brevo"` if `BREVO_API_KEY` is non-empty, else `"smtp"`. Unknown values fail loudly (no silent fallback to SMTP, which Render free tier drops on ports 25/465/587).
- **Root Cause of 401 Failure:** Comparing `senders_http` (`"unrecognised IP address ... https://app.brevo.com/security/authorised_ips"`) vs `invalid_key_http` (`"Key not found"`) proves the Brevo API key itself was recognized, **but Brevo's Authorized IPs security restriction is enabled on the account**.
- **Production Impact on Render:** Render web services use dynamic shared outbound NAT IPs unless static outbound IPs are explicitly configured on a paid plan. Leaving strict IP allowlisting active in Brevo without Render's exact outbound IPs will cause production email calls (`https://api.brevo.com/v3/smtp/email`) to fail with **HTTP 401** on every registration, admission approval, password reset, activation link, and payment receipt!

### 2.2 Sender Verification & Domain Authentication
- **Configured Sender (`MAIL_FROM`):** `noreply@richsteveschool.com.ng` (falls back to `SMTP_USER`; display name `MAIL_FROM_NAME` defaults to `"Richsteve Academy"`).
- **Verification Status:** **BLOCKED / UNVERIFIED** — Brevo `GET /v3/senders` returned `401` due to IP allowlisting, so verified-sender status and SPF/DKIM/DMARC alignment for `richsteveschool.com.ng` could not be confirmed.

### 2.3 Email Templates, Error Handling, Retry Logic & Redaction
- **Templates (`PASS`):** Transactional emails use server-side plain-text templates in Go (`email/mailer.go` `SendPaymentReceipt`, `SendPaymentReceiptToParent`; `handlers/admission_notifications.go`; `handlers/account_activation.go`; `handlers/password_reset.go`; `handlers/registration.go`) sent via Brevo `textContent` (`email/brevo.go`). No external Brevo template IDs are required.
- **Error Handling & Timeouts (`PASS`):**
  - `brevoTimeout = 15 * time.Second` prevents HTTP requests from hanging.
  - Errors return HTTP status + Brevo `code`/`message` (`brevoMaxErrorBytes = 8 KiB`); `handlers/email.go` returns generic `502` to clients while logging details server-side.
- **Sensitive-Data Redaction (`PASS`):**
  - `sendViaBrevoAPI` never logs `apiKey` or request `body`.
  - `redactEchoedContent(apiErr.Message, body)` strips both the full message body and every trimmed line >= 4 runes (`[redacted]`, capped at 500 runes) so one-time activation links and password-reset URLs cannot leak into logs even if a provider echoes the request.
- **Retry Logic (`PASS`):**
  - **Admission login / guardian emails (`admission_notifications.go`):** Durable PostgreSQL retry outbox (`admission_notifications`, `parent_email_outbox`) drained by `StartNotificationWorker` every 5 minutes (`SKIP LOCKED`, max 6 attempts, `15m * attempts` linear backoff, 14-day max age before holding for admin review).
  - **Payment approval receipts (`handlers/payment.go`):** Sent once on transition into `'approved'`; failures are logged without rolling back the approval.
  - **Direct user-initiated flows (`POST /password/forgot`, `POST /account/activate` resend, `POST /email/send`):** Synchronous single attempt; users/staff can explicitly trigger resends.

---

## 3. SMS Readiness Audit

### 3.1 Configuration & Optionality ([sms/sms.go](file:///home/student/Richsteve-website/backend/sms/sms.go), [sms/outbox.go](file:///home/student/Richsteve-website/backend/sms/outbox.go), [sms/brevo.go](file:///home/student/Richsteve-website/backend/sms/brevo.go))
- **`SMS_ENABLED`:** Strictly off unless `"true"` (case-insensitive trimmed). Currently `"false"` (`sms.StartWorker` returns a no-op; `sms.SendSMS` returns `nil` with zero network traffic). Remains optional unless the owner confirms SMS is required at launch.
- **`BREVO_SMS_API_KEY`:** Deliberately separate from `BREVO_API_KEY` (no fallback to email key so an email-only deploy cannot accidentally incur SMS charges). Note: `brevo_readonly_probe.json` observed both keys set identically in the probed environment; if SMS is ever enabled, a dedicated SMS key is recommended.

### 3.2 Sender-Name Validation, Phone Validation & Error Handling
- **Sender-Name Validation (`validSenderName` in `sms/sms.go:123-149`):**
  - Enforces Brevo's strict rule: **<= 11 ASCII alphanumeric characters** (`a-z`, `A-Z`, `0-9` only, **no spaces**) OR **<= 15 digits**.
  - **Latent Misconfiguration Identified:** `brevo_readonly_probe.json` showed `BREVO_SMS_SENDER="Richsteve School"` (`16` chars with a space). If `SMS_ENABLED` were turned on with that value, every SMS would immediately fail validation (`BREVO_SMS_SENDER must be at most 11 alphanumeric characters or 15 digits`). Example valid value: `Richsteve` (9 chars).
- **Phone-Number Validation (`helpers/phone.go` `NormalizePhone`):**
  - Fail-closed E.164 normalization for Nigerian mobile formats (`080/081/070/090...` -> `+234...`) and explicit `+`/`00` international numbers (`8–15` digits); refuses ambiguous numbers without guessing, never mutates stored DB columns.
- **Cost & Error Controls (`PASS`):**
  - `sms_outbox` durable deduplication keys prevent duplicate sends across restarts/instances.
  - `defaultMaxAttempts = 1` avoids double-billing on ambiguous timeouts.
  - `maxBodyRunes = 480` (3 SMS segments max), `defaultWorkerBatch = 20`, `maxResultPublicationSMSRecipients = 25` (`notifyBySMS` defaults to `false`).
  - `sendViaBrevoSMSAPI` applies `15s` timeout, `type: "transactional"`, and the same `redactEchoedContent` protection as email.

---

## 4. Required Owner Actions

1. **Resolve Brevo IP Allowlisting (`https://app.brevo.com/security/authorised_ips`):**
   - Log into Brevo -> **Security** -> **Authorised IPs**.
   - Either add the static outbound NAT IP addresses of the production hosting / authorized test runner, **or** disable strict IP allowlisting if Render uses dynamic outbound IPs (while keeping `BREVO_API_KEY` secret in Render Dashboard and rotating if ever exposed).
2. **Verify Sender Domain & Mailbox:**
   - In Brevo -> **Senders, Domains & Dedicated IPs**, confirm `richsteveschool.com.ng` domain authentication (**SPF**, **DKIM**, **DMARC**) and sender `noreply@richsteveschool.com.ng` show **Verified** (do not alter DNS without owner authorization).
3. **Confirm SMS Business Decision:**
   - Confirm keeping **`SMS_ENABLED=false`** at launch (recommended if no SMS balance/sender registration is active).
   - If SMS is required: provision a dedicated `BREVO_SMS_API_KEY`, register a sender ID <= 11 alphanumeric chars with no spaces (e.g., `Richsteve`), and approve synthetic SMS testing.
4. **Authorize Synthetic Email Probe:** After items 1–2, authorize running:
   ```bash
   INTEGRATION_CHECK_AUTHORIZED=yes go run ./cmd/integration-check brevo <owner-test-inbox>
   ```
   and inspect delivered headers for `SPF=pass`, `DKIM=pass`, `DMARC=pass`.

---

## 5. Current Phase Verdict

- **Email Transport, Retry Outbox & Redaction Code:** **PASS** (code inspection & unit tests).
- **Live Brevo Email Authentication & Sender Verification:** **BLOCKED** — HTTP `401` due to Brevo Authorized IPs allowlisting.
- **Brevo SMS:** **NOT TESTED / DISABLED BY POLICY (`SMS_ENABLED=false`)** — optional unless owner requests enablement; latent `BREVO_SMS_SENDER` length (`16` > `11`) flagged if ever enabled.
