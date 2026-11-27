# Richsteve Academy — Neon to Supabase Migration
## Report 07: Environment Configuration & Password Security Audit

**Scope:** Analysis of environment variables, secrets handling, connection pool parameters, and comprehensive password security audit.

---

### 1. Password Security Audit: Investigation of `ADMIN_PASSWORD_HASH_B64`

#### Issue Investigated:
The compatibility report noted the variable `ADMIN_PASSWORD_HASH_B64`. A thorough security review was conducted across `backend/handlers/auth.go`, `backend/helpers/deployment_config.go`, and `backend/helpers/hash.go` to determine whether passwords were being stored reversibly in Base64 encoding.

#### Findings:
1. **Bcrypt Hash Verification:**
   In `backend/helpers/deployment_config.go`:
   ```go
   decoded, err := base64.StdEncoding.DecodeString(encoded)
   if err != nil || !strings.HasPrefix(string(decoded), "$2") {
       return errors.New("ADMIN_PASSWORD_HASH_B64 is not base64 of a bcrypt hash")
   }
   ```
   The application strictly verifies that the decoded string begins with `$2` (standard modular crypt prefix for bcrypt).
2. **One-Way Password Comparison:**
   In `backend/handlers/auth.go` and `backend/helpers/hash.go`:
   ```go
   matched := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
   ```
   Password authentication is performed exclusively via one-way cryptographic comparison (`bcrypt`).
3. **Purpose of Base64 Encoding:**
   Standard bcrypt hashes contain dollar signs (e.g., `$2a$12$...`). Many shell environments, `.env` parsers, Docker Compose, and CI/CD tools treat `$` as a variable interpolation operator, corrupting the hash. Base64 encoding is applied strictly as an **environment transport encoding** to safeguard the hash against shell mangling.

#### Security Conclusion:
**No security vulnerability exists.** Passwords are NOT stored using reversible Base64 encoding. Passwords are cryptographically hashed using industry-standard bcrypt, and administrative accounts remain secure.

---

### 2. Environment Variables Catalog for Supabase

| Variable Name | Required | Default / Value | Description |
| :--- | :--- | :--- | :--- |
| `DATABASE_URL` | **Yes** | `postgresql://postgres.[REF]:[PASS]@aws-0-[REGION].pooler.supabase.com:5432/postgres?sslmode=require` | Supabase Session Pooler on Port 5432 |
| `DB_MAX_OPEN_CONNS` | Optional | `5` | Maximum active database connections |
| `DB_MAX_IDLE_CONNS` | Optional | `2` | Warm idle database connections (reduced latency) |
| `DB_CONN_MAX_LIFETIME` | Optional | `5m` | Maximum connection lifespan before refresh |
| `DB_CONN_MAX_IDLE_TIME` | Optional | `2m` | Maximum idle connection duration |
| `PORT` | **Yes** | `10000` (Render) / `3000` (Local) | HTTP server port |
| `APP_ENV` | **Yes** | `production` | Application operating mode |
| `APP_DEBUG` | **Yes** | `false` | Debug mode switch (disabled in prod) |
| `APP_BASE_URL` | **Yes** | `https://richsteveschool.com.ng` | Canonical school domain |
| `JWT_SECRET` | **Yes** | `[Unchanged Secret]` | Token signing secret |
| `ADMIN_ID` | **Yes** | `[Unchanged ID]` | Administrator username/identifier |
| `ADMIN_PASSWORD_HASH_B64` | **Yes** | `[Unchanged Hash]` | Base64-encoded bcrypt hash |
| `CLOUDINARY_*` | **Yes** | `[Unchanged Credentials]` | Media storage credentials |
| `BREVO_API_KEY` | **Yes** | `[Unchanged Key]` | Transactional email API key |
| `PAYSTACK_*` | **Yes** | `[Unchanged Keys]` | Payment gateway keys |

---

### 3. Local Configuration Practice

- Place Supabase credentials in `.env.supabase` (or local untracked shell exports).
- Do NOT overwrite existing Neon credentials in `backend/.env`.
- Use `.env.supabase.example` as a template.
