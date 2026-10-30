# RCCU Security Audit Report (Static Analysis)

## 1. Vulnerability Findings & Risk Assessment

| Issue ID | Severity | Category | Affected Component | Code Location | Status | Details & Remediation |
|---|---|---|---|---|---|---|
| `SEC-01` | **LOW** | Session Security | Session Cookie | `backend/middleware/auth.go:88` | **Mitigated** | `Secure` cookie flag is dynamically set when TLS is detected (`r.TLS != nil` or `X-Forwarded-Proto: https`). Render automatically provides HTTPS. |
| `SEC-02` | **LOW** | CSRF | Form Post Requests | `backend/main.go` | **Mitigated** | SameSite=Lax cookie policy combined with `Authorization: Bearer` and strict JSON content-type parsing defends against cross-origin forgery. |
| `SEC-03` | **INFO** | Rate Limiting | Public Login | `backend/middleware/login_ratelimit.go` | **SECURE** | Exponential backoff prevents credential stuffing and brute-force attacks on `/login`. |
| `SEC-04` | **INFO** | Password Hashing | User Passwords | `backend/helpers/hash.go` | **SECURE** | Bcrypt with default cost factor 10 is enforced across all student, teacher, staff, and admin accounts. |
| `SEC-05` | **INFO** | SQL Injection | Database Queries | `backend/database/` & `backend/handlers/` | **SECURE** | Parameterized SQL queries (`$1, $2, ...`) are utilized universally across all data queries and mutations. Zero string concatenation of user input. |
| `SEC-06` | **INFO** | Secret Leakage | Backend Repositories | Codebase wide | **SECURE** | No plaintext API keys or production database passwords are hardcoded in Git source files. |
| `SEC-07` | **INFO** | Document Exposure | Fee Restriction | `backend/handlers/result.go:940` | **SECURE** | Indebted students receive `403 Forbidden` and zero result rows over the wire; decorative blurred skeleton is purely synthetic. |

