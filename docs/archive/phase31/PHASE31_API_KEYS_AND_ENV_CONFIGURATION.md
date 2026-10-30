# Phase 31 — API Keys, Secrets & Environment Configuration

**Project:** Richsteve Academy (RCCU) School Management System  
**Configuration Audited:** `backend/.env` & Render Hosting Environment Specification  

---

## 1. Environment Variable Inventory & Classification

| Variable Name | Required | Provider / Service | Sensitivity | Configured Status | Description / Production Value Rule |
| :--- | :---: | :--- | :---: | :---: | :--- |
| `PORT` | Yes | Render Web Service | Non-sensitive | Dynamic | Port assigned by Render runtime (default 3000 locally) |
| `DATABASE_URL` | Yes | Neon PostgreSQL | Secret | Verified | `postgres://user:pass@host/db?sslmode=require` |
| `AUTO_MIGRATE` | Yes | Migration Runner | Non-sensitive | `false` | Must be `false` on production to prevent unapproved schema changes |
| `JWT_SECRET` | Yes | Auth Middleware | Secret | Configured | High-entropy random string (at least 32 bytes) |
| `PAYSTACK_SECRET_KEY` | Yes | Paystack Payments | Secret | Configured | Live secret key (`sk_live_...`) for payment charge & verify |
| `PAYSTACK_PUBLIC_KEY` | Yes | Paystack Frontend | Public | Configured | Public key (`pk_live_...`) passed to client checkout modal |
| `PAYSTACK_WEBHOOK_SECRET` | No | Paystack Webhook | Secret | Optional | Webhook signature HMAC validation secret |
| `CLOUDINARY_CLOUD_NAME` | Yes | Cloudinary CDN | Non-sensitive | Configured | Cloud identifier for student avatars & receipt uploads |
| `CLOUDINARY_API_KEY` | Yes | Cloudinary CDN | Secret | Configured | API key for authenticated media uploads |
| `CLOUDINARY_API_SECRET` | Yes | Cloudinary CDN | Secret | Configured | API secret for media signature generation |
| `BREVO_API_KEY` | Yes | Brevo (Sendinblue) | Secret | Configured | API key for transactional email and SMS dispatch |
| `BREVO_SENDER_EMAIL` | Yes | Brevo SMTP | Non-sensitive | Configured | Verified sender address (e.g. `admin@rccu.ng`) |
| `BREVO_SENDER_NAME` | Yes | Brevo SMTP | Non-sensitive | Configured | `Richsteve Academy` |
| `SMS_SENDER_NAME` | Yes | Brevo SMS | Non-sensitive | Configured | Alphanumeric sender ID (e.g. `RICHSTEVE`, max 11 chars) |
| `APP_URL` | Yes | App Host | Non-sensitive | Configured | Production canonical URL (e.g. `https://rccu.onrender.com`) |

---

## 2. Production Security Invariants

1. **No Hardcoded Secrets:**
   - Source code was scanned using regex patterns. Zero secrets, credentials, or private API keys are embedded in `.go`, `.ts`, or `.tsx` files.
   - Credentials are read via `os.Getenv` in Go and passed via Vite `import.meta.env` in React.
2. **PostgreSQL SSL Connection:**
   - In production, `DATABASE_URL` must mandate `sslmode=require` to protect credentials across the public cloud network to Neon AWS.
3. **Draft Migrations Protection:**
   - `AUTO_MIGRATE` is set to `false` in production environments. Schema upgrades are executed strictly under human-controlled maintenance windows.

