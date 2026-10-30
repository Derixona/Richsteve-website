# RCCU API Keys & Environment Configuration Guide

This document lists all environment variables referenced throughout the codebase, their required values, and configuration instructions for local development and Render deployment.

---

## Complete Environment Variable Matrix

| Service | Variable Name | Required | Frontend or Backend | Location in Render | Code Reference | Description |
|---|---|---|---|---|---|---|
| **Database** | `DATABASE_URL` | **YES** | Backend | Environment | `backend/database/db.go:47` | Full PostgreSQL connection string (Neon pooler/direct URI) |
| **Database** | `AUTO_MIGRATE` | Recommended | Backend | Environment | `backend/database/migrate.go:323` | Set to `true` to auto-execute approved schema migrations on startup |
| **Authentication** | `JWT_SECRET` | **YES** | Backend | Secret | `backend/helpers/jwt.go:30` | Secret key used to sign and verify HMAC-SHA256 session tokens |
| **Server** | `PORT` | Optional | Backend | Environment | `backend/helpers/server.go:23` | Listening port (Render automatically sets to `10000` or `3000`) |
| **Server** | `APP_BASE_URL` | **YES** | Backend | Environment | `backend/handlers/payment.go:533` | Canonical public URL (e.g. `https://richsteve.onrender.com` or custom domain) |
| **Admin Setup** | `ADMIN_ID` | Optional | Backend | Environment | `backend/handlers/admin_settings.go:80` | Seed username for root administrator account |
| **Admin Setup** | `ADMIN_PASSWORD_HASH` | Optional | Backend | Secret | `backend/handlers/admin_settings.go:55` | Bcrypt hash for initial root administrator login |
| **Staff Setup** | `ADMIN_STAFF_ID` | Optional | Backend | Environment | `backend/handlers/admin_settings.go:86` | Seed username for administrative staff account |
| **Staff Setup** | `ADMIN_STAFF_PASSWORD_HASH` | Optional | Backend | Secret | `backend/handlers/admin_settings.go:55` | Bcrypt hash for initial administrative staff login |
| **Paystack** | `PAYSTACK_SECRET_KEY` | **YES** | Backend | Secret | `backend/services/paystack_service.go:49` | Paystack live/test secret key (`sk_live_...` or `sk_test_...`) |
| **Paystack** | `PAYSTACK_PUBLIC_KEY` | **YES** | Frontend & Backend | Environment | `backend/handlers/pages.go:1724` | Paystack public key passed to frontend checkout dialog |
| **Cloudinary** | `CLOUDINARY_CLOUD_NAME` | **YES** | Backend | Environment | `backend/services/cloudinary_service.go:90` | Cloudinary cloud account name |
| **Cloudinary** | `CLOUDINARY_API_KEY` | **YES** | Backend | Environment | `backend/services/cloudinary_service.go:91` | Cloudinary API Key |
| **Cloudinary** | `CLOUDINARY_API_SECRET` | **YES** | Backend | Secret | `backend/services/cloudinary_service.go:92` | Cloudinary API Secret |
| **Email (Brevo)** | `BREVO_API_KEY` | **YES** | Backend | Secret | `backend/email/mailer.go:78` | Brevo API key for transactional email and SMS API v3 |
| **Email (Brevo)** | `MAIL_PROVIDER` | Optional | Backend | Environment | `backend/email/mailer.go:76` | Set to `brevo` to enable native Brevo API mode |
| **Email (Brevo)** | `MAIL_FROM` | **YES** | Backend | Environment | `backend/email/mailer.go:101` | Sender email address (e.g. `office@richsteveacademy.com`) |
| **Email (Brevo)** | `MAIL_FROM_NAME` | Optional | Backend | Environment | `backend/email/mailer.go:109` | Sender name (defaults to `Richsteve Academy`) |
| **Email (SMTP)** | `SMTP_HOST` | Fallback | Backend | Environment | `backend/email/mailer.go:119` | SMTP Server Host (e.g. `smtp-relay.brevo.com`) |
| **Email (SMTP)** | `SMTP_PORT` | Fallback | Backend | Environment | `backend/email/mailer.go:120` | SMTP Server Port (e.g. `587`) |
| **Email (SMTP)** | `SMTP_USER` | Fallback | Backend | Environment | `backend/email/mailer.go:121` | SMTP Username |
| **Email (SMTP)** | `SMTP_PASSWORD` | Fallback | Backend | Secret | `backend/email/mailer.go:122` | SMTP Password |
| **SMS (Brevo)** | `SMS_ENABLED` | **YES** | Backend | Environment | `backend/sms/sms.go:89` | Set to `true` to activate automated SMS dispatch |
| **SMS (Brevo)** | `BREVO_SMS_API_KEY` | Optional | Backend | Secret | `backend/sms/sms.go:105` | Dedicated SMS API key if distinct from `BREVO_API_KEY` |
| **SMS (Brevo)** | `BREVO_SMS_SENDER` | **YES** | Backend | Environment | `backend/sms/sms.go:110` | Registered SMS Sender ID (Approved: `RICHSTEVE`) |

---

## Where to Configure

### Local Development
Place keys inside `backend/.env` (never commit this file):
```bash
DATABASE_URL=postgres://user:password@neon.tech/richsteve?sslmode=require
JWT_SECRET=super-secret-random-32-byte-key
PAYSTACK_SECRET_KEY=sk_test_...
PAYSTACK_PUBLIC_KEY=pk_test_...
CLOUDINARY_CLOUD_NAME=richsteve-academy
CLOUDINARY_API_KEY=123456789
CLOUDINARY_API_SECRET=abc123secret
BREVO_API_KEY=xkeysib-...
MAIL_FROM=admissions@richsteve.com
BREVO_SMS_SENDER=RICHSTEVE
SMS_ENABLED=true
AUTO_MIGRATE=false
```

### Render Production Hosting
1. Open **Render Dashboard** $\rightarrow$ **Web Services** $\rightarrow$ Select `richsteve-sms` service.
2. Navigate to **Environment**.
3. Under **Environment Variables**, click **Add Environment Variable** for public/configuration variables.
4. Under **Secret Files / Encrypted Environment**, add sensitive tokens (`JWT_SECRET`, `PAYSTACK_SECRET_KEY`, `CLOUDINARY_API_SECRET`, `BREVO_API_KEY`).
5. Trigger manual redeploy.

