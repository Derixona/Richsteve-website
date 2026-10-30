# RCCU ENVIRONMENT CONFIGURATION AUDIT

**Project:** Richsteve Academy (RCCU) School Management System  
**Date:** October 30, 2026  
**Auditor:** Technical Documentation Architect, DevOps / Security Specialist  
**Status:** CURRENT & VERIFIED  

---

## 1. Executive Summary

This document outlines the environment configuration requirements for local development, automated testing, and cloud deployment (e.g. Render, Neon PostgreSQL). All production secrets are managed outside version control via environment variables.

---

## 2. Core Environment Variables Matrix

| Variable | Required in Prod | Default / Fallback | Purpose & Security Guidelines |
| :--- | :---: | :---: | :--- |
| `PORT` | Optional | `3000` | Port for the Gorilla Mux HTTP web server. |
| `APP_DEBUG` | **No** (False in Prod) | `false` | When true, renders detailed error traces to the client and relaxes cookie `Secure` flag. **Must be false in production.** |
| `DATABASE_URL` | **Yes** | None | Full PostgreSQL connection URI including `sslmode=require`. Points to Neon cloud database. |
| `AUTO_MIGRATE` | **No** | `false` | Hardcoded to `false` at binary level to prevent unintended schema mutations during startup. |
| `DISABLE_RUNTIME_SCHEMA_FALLBACK` | **Yes** | `true` | When true, disables unreviewed runtime DDL execution inside handlers. |
| `JWT_SECRET` | **Yes** | None | Minimum 32-byte cryptographic secret for HMAC-SHA256 JWT signature verification. |
| `MAIL_PROVIDER` | Optional | `brevo` if key set | `brevo` (HTTPS API) or `smtp` (direct TCP). |
| `BREVO_API_KEY` | Optional | None | API key for Brevo transactional email delivery. |
| `SMTP_HOST` | Optional | None | SMTP relay host. |
| `SMTP_PORT` | Optional | `587` | SMTP relay port (587 for STARTTLS, 465 for TLS). |
| `SMTP_USERNAME` | Optional | None | SMTP account username. |
| `SMTP_PASSWORD` | Optional | None | SMTP account authentication secret. |
| `FROM_EMAIL` | Optional | `richsteve503@gmail.com`| Sender email address on outgoing messages. |
| `FROM_NAME` | Optional | `Richsteve Academy`| Sender display name on outgoing messages. |
| `PAYSTACK_SECRET_KEY`| **Yes** (for live payments) | None | Secret key for Paystack payment verification and webhook validation. |
| `SMS_PROVIDER` | Optional | `mock` / none | SMS transport gateway (`termii` or mock). |
| `TERMII_API_KEY` | Optional | None | API key for Termii SMS provider. |

---

## 3. Production Deployment Security Rules

1. **Never Commit Secrets:**
   - `.env` is listed in `.gitignore` and must never be committed or pushed.
   - Any commit containing `DATABASE_URL` or `JWT_SECRET` must be rotated immediately.

2. **Automated Migration Safeguards:**
   - In production, migrations must never execute automatically as part of normal web service startup.
   - Target database execution must be performed using the CLI migration flag:
     ```bash
     go run . -migrate -migrate-target 025_parent_guardian_automation.sql
     ```
   - All migrations execute transactionally and are tracked in `schema_migrations`.

3. **Render Deployment Best Practices:**
   - Web Service build command:
     ```bash
     cd frontend/react && npm ci && npm run build && cd ../../backend && go build -o server .
     ```
   - Start command:
     ```bash
     ./backend/server
     ```
   - Configure secrets (`DATABASE_URL`, `JWT_SECRET`, `PAYSTACK_SECRET_KEY`) exclusively in Render environment dashboard.

