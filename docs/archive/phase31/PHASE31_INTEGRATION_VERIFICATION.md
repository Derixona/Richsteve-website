# Phase 31 — External Service Integration Verification

**Project:** Richsteve Academy (RCCU) School Management System  
**External Services:** Neon PostgreSQL, Cloudinary, Paystack, Brevo (Email/SMS), Render  

---

## 1. Neon PostgreSQL Integration

- **Driver:** `github.com/lib/pq`
- **Connection Strategy:**
  - Standard connection pooling configured in [`backend/database/db.go`](file:///home/learn2earnlab/Richsteve-website/backend/database/db.go#L30-L75).
  - Maximum open connections: 25.
  - Maximum idle connections: 5.
  - Connection max lifetime: 5 minutes (prevents stale pooler connection dropouts).
  - Graceful reconnection retries with exponential backoff.
- **Failover & Latency Resilience:**
  - Endpoints handle transient DNS / socket timeouts gracefully without crashing the server process.

---

## 2. Cloudinary Media Storage Integration

- **Client:** [`backend/handlers/upload_storage.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/upload_storage.go#L1-L120)
- **Use Cases:**
  - Student passport photograph upload during registration and first-login onboarding.
  - Parent avatar upload.
  - Payment teller/receipt document storage.
- **Resilience Strategy:**
  - Primary target is Cloudinary cloud bucket via signed API upload.
  - In the event of network disruption or missing credentials, the handler safely falls back to local persistent disk storage (`/static/photos/`), ensuring student registration and onboarding are never hard-blocked.

---

## 3. Paystack Payment Gateway Integration

- **Client:** [`backend/handlers/payment.go`](file:///home/learn2earnlab/Richsteve-website/backend/handlers/payment.go#L100-L250)
- **Workflows:**
  - `POST /payment/initialize`: Creates payment intent with Paystack transaction initialization API.
  - Webhook processing: `POST /payment/webhook` validates incoming transaction event, checks payment reference idempotency in `payments` table, updates payment status to `approved`, and emits automated receipt notifications.
  - Offline fallback: Administrative teller payment upload (`POST /admin/payment/approve`) allows cash/bank transfer confirmation by school bursary staff.

---

## 4. Brevo Transactional Email & SMS Integration

- **Clients:** [`backend/email/brevo.go`](file:///home/learn2earnlab/Richsteve-website/backend/email/brevo.go) & [`backend/sms/sms.go`](file:///home/learn2earnlab/Richsteve-website/backend/sms/sms.go)
- **Email Dispatch:**
  - Registration welcome notification with temporary student credentials.
  - Payment approval confirmation with official RCCU receipt attachment.
  - Password reset PIN dispatch.
- **SMS Dispatch:**
  - Automated SMS alert sent to student/guardian phone number upon student registration and payment approval.
  - Messages conform to Brevo GSM-7 character limits without truncated placeholders.

