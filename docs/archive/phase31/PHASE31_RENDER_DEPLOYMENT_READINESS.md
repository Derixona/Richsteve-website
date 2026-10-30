# Phase 31 — Render Deployment Readiness & Checklist

**Project:** Richsteve Academy (RCCU) School Management System  
**Target Platform:** Render Web Service (Linux Environment)  
**Deployment Type:** Standard Go + Static Built Frontend Artifacts  

---

## 1. Readiness Assessment Matrix

| Deployment Check | Target Requirement | Current Status | Remediation / Verification |
| :--- | :--- | :---: | :--- |
| **Go Binary Build** | Compiles with Go 1.24 without CGO | Ready | `go build -o server .` succeeds |
| **Frontend Production Build** | Static bundles in `static/react/` | Ready | `vite build` completed in 5.54s |
| **Port Binding** | Reads `$PORT` from environment | Ready | `addr := ":" + port` configured in `main.go` |
| **Database Connectivity** | Connects to Neon PostgreSQL via TLS | Ready | `sslmode=require` supported in connection string |
| **Static Assets** | Mounted under `/static/` | Ready | Gorilla Mux routes `/static/` to static directories |
| **SPA Fallback Routing** | Returns `index.html` on React paths | Ready | Catch-all handler mounts React SPA correctly |
| **Process Supervision** | Resumes upon transient network drop | Ready | Database pool reconnects on transient sleep |
| **Secret Protection** | Zero hardcoded keys in git repository | Ready | All keys loaded from environment variables |
| **Database Migrations** | `AUTO_MIGRATE=false` on production | Ready | Safeguard verified in `migrate.go` |

---

## 2. Render Web Service Configuration

### Build & Start Commands:
- **Build Command:**
  ```bash
  cd frontend/react && npm install && npm run build && cd ../../backend && go build -o server .
  ```
- **Start Command:**
  ```bash
  ./backend/server
  ```

### Required Render Environment Variables:
```env
PORT=10000 (auto-assigned by Render)
DATABASE_URL=postgres://...neon.tech/neondb?sslmode=require
AUTO_MIGRATE=false
JWT_SECRET=<32_byte_secure_hex>
PAYSTACK_SECRET_KEY=sk_live_...
PAYSTACK_PUBLIC_KEY=pk_live_...
CLOUDINARY_CLOUD_NAME=richsteve-academy
CLOUDINARY_API_KEY=...
CLOUDINARY_API_SECRET=...
BREVO_API_KEY=xkeysib-...
BREVO_SENDER_EMAIL=admin@rccu.ng
BREVO_SENDER_NAME="Richsteve Academy"
SMS_SENDER_NAME="RICHSTEVE"
APP_URL=https://rccu.onrender.com
```

---

## 3. Rollback & Disaster Recovery Plan

1. **Pre-Deployment Neon Snapshot:**
   - Take a point-in-time branch or manual snapshot on Neon prior to applying migrations 025–027.
2. **Instant Rollback:**
   - Render dashboard allows 1-click rollback to previous commit sha.
   - Database draft migrations are fully backward compatible and contain no destructive `DROP TABLE` or `DROP COLUMN` commands.

