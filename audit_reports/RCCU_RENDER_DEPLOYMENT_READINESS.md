# RCCU Render Deployment Readiness & Domain Setup

## 1. Container & Deployment Specification
- **Dockerfile:** Multi-stage container build utilizing `golang:1.24-alpine` for backend compilation and `node:20-alpine` for frontend Vite production bundle generation.
- **Port Binding:** Listens dynamically on `$PORT` provided by Render environment (defaults to `3000` / `10000`).
- **Health Check Endpoint:** Public health check available at `GET /health`, verifying live Neon PostgreSQL database connectivity.

---

## 2. Render Deployment Blockers & Prerequisites

| Requirement | Category | Severity | Current Status | Action Required |
|---|---|---|---|---|
| **Neon Connection String** | Database | **CRITICAL** | Requires Verification | Ensure `DATABASE_URL` is set in Render Environment with `?sslmode=require`. |
| **Pending Schema Migrations** | Database | **HIGH** | Drafts Pending | `migration_025_draft.sql`, `026`, and `027` must be approved before running in production. |
| **JWT Secret Signing Key** | Auth | **CRITICAL** | Requires Verification | Provide high-entropy 32+ byte string in Render `JWT_SECRET`. |
| **Paystack Keys** | Payments | **HIGH** | Requires Verification | Configure live credentials (`PAYSTACK_SECRET_KEY` & `PAYSTACK_PUBLIC_KEY`). |
| **Cloudinary Asset Storage** | Media | **HIGH** | Requires Verification | Configure `CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, `CLOUDINARY_API_SECRET`. |
| **Brevo SMTP & SMS** | Communications | **MEDIUM** | Requires Verification | Set `BREVO_API_KEY`, `SMS_ENABLED=true`, `BREVO_SMS_SENDER=RICHSTEVE`. |

---

## 3. Custom Domain Configuration Checklist
- **DNS Records:**
  - Create `A` record pointing to Render's IP address.
  - Create `CNAME` record pointing to your Render subdomain (e.g. `richsteve.onrender.com`).
- **Render Dashboard Actions:**
  - In Render Web Service $\rightarrow$ **Settings** $\rightarrow$ **Custom Domains**, add the domain (e.g. `portal.richsteveacademy.com`).
  - Render automatically provisions and renews Let's Encrypt TLS/SSL certificates once DNS propagation resolves.
- **Application URL Updates:**
  - Update `APP_BASE_URL` in Render Environment to match your custom domain (e.g. `https://portal.richsteveacademy.com`) so Paystack redirects and email activation links reference the official domain.

