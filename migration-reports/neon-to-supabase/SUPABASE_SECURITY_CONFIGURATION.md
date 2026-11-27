# Richsteve Academy — Neon to Supabase Migration
## Report 06: Supabase Security Configuration & Hardening

**Scope:** Database hardening, PostgREST API isolation, Row Level Security, role privilege separation, and credential security.

---

### 1. Architectural Security Boundary

**Core Principle:** The Go backend application is the **ONLY** authorized interface to the school's database.

Supabase automatically provisions:
- PostgREST Data APIs (HTTP REST endpoints mapping to public tables).
- `anon` (anonymous) and `authenticated` PostgreSQL roles used by client SDKs.
- Realtime WebSocket listeners.

Because Richsteve Academy uses a dedicated Go backend running on Render, exposing direct HTTP APIs or Supabase client access to school tables introduces an unnecessary attack vector.

---

### 2. Mandatory Supabase Hardening Instructions

#### Step 1: Revoke Public Access from `anon` and `authenticated` Roles
Execute the following SQL commands in the Supabase SQL Editor to ensure that external requests using the Supabase `anon` public key cannot read or modify school records:

```sql
-- Revoke all permissions from anon and authenticated roles on public tables
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM anon, authenticated;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM anon, authenticated;
REVOKE ALL ON ALL ROUTINES IN SCHEMA public FROM anon, authenticated;

-- Ensure future tables created do not grant access to anon or authenticated
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON TABLES FROM anon, authenticated;
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON SEQUENCES FROM anon, authenticated;
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON ROUTINES FROM anon, authenticated;
```

#### Step 2: Row Level Security (RLS) Policy
For maximum defense-in-depth, enable Row Level Security on all core tables:
```sql
ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE students ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE student_term_results ENABLE ROW LEVEL SECURITY;
ALTER TABLE student_attendance ENABLE ROW LEVEL SECURITY;
ALTER TABLE teacher_attendance ENABLE ROW LEVEL SECURITY;
ALTER TABLE sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE fee_schedules ENABLE ROW LEVEL SECURITY;
```
> [!NOTE]
> Because the Go backend connects using the primary `postgres` role via the Session Pooler, it automatically bypasses RLS (`BYPASSRLS` attribute). Consequently, application queries executed by the Go backend continue to function seamlessly while the PostgREST API remains completely locked.

#### Step 3: Enforce TLS & Reject Cleartext Connections
Supabase enforces TLS by default. Verify in the Supabase Dashboard:
- **Settings $\rightarrow$ Database $\rightarrow$ SSL Enforcement:** Enabled.
- Go backend DSN must specify `sslmode=require`.

#### Step 4: Storage & Authentication Lockdown
- **Supabase Auth:** Disabled / Unused. All user authentication is handled by the Go backend JWT and `sessions` table.
- **Supabase Storage:** Disabled / Unused. All student documents and gallery media remain securely hosted on Cloudinary with signed uploads.
