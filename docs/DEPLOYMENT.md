# Deployment checklist — Richsteve Academy

The server **refuses to boot** on an unsafe configuration (it lists every
problem at once, naming variables only — never values). Render therefore
keeps the previous instance serving until the new config is complete. Work
through this list once; after that, deploys are just pushes.

## 1. Values to set (Render dashboard, or `backend/.env` locally)

Copy `backend/.env.production.example` as the template. Required in
production — the boot gate enforces each one:

| Variable | Notes |
| --- | --- |
| `APP_ENV` | `production` (set by `render.yaml`) |
| `APP_DEBUG` | `false` (set by `render.yaml`) — never `true` in production |
| `APP_BASE_URL` | `https://richsteveschool.com.ng` — the school's own domain, https, no path. The default `*.onrender.com` host is refused: session cookies are host-only |
| `DATABASE_URL` | Neon connection string |
| `JWT_SECRET` | At least 32 chars: `openssl rand -hex 32` |
| `ADMIN_ID` | Administrator sign-in identifier |
| `ADMIN_PASSWORD_HASH_B64` | Base64 of the bcrypt hash from `cd backend && go run scripts/generate_admin.go "<password>"` (prefer the `_B64` form in dashboards; a plain `ADMIN_PASSWORD_HASH` also works and is now preserved verbatim by the .env loader) |
| `CLOUDINARY_CLOUD_NAME`, `CLOUDINARY_API_KEY`, `CLOUDINARY_API_SECRET` | All three required — uploads do not survive a restart on local disk |
| `MAIL_PROVIDER` + `BREVO_API_KEY` + `MAIL_FROM` | Brevo, with a verified sender domain/address (or the SMTP variables instead) |
| `PAYSTACK_SECRET_KEY` + `PAYSTACK_PUBLIC_KEY` | Both live (`sk_live_…`/`pk_live_…`) or both test — a mixed pair is refused |
| `PAYMENT_CHARGE_PERCENT` | Optional. `0`/unset = no school charge. E.g. `2.5` adds a 2.5% school charge at checkout, shown to families as its own line |

Optional: `ADMIN_STAFF_*` (separate office account), SMS provider variables
(SMS is off unless configured; the outbox worker is then a no-op).

## 2. Verify Cloudinary before deploying

```bash
cd backend && go run ./scripts/check_cloudinary
```

It uploads a throwaway asset as `type=authenticated`, fetches it back
through the signed-URL proxy, verifies the bytes and deletes it — all
inside the Cloudinary service, so no secret or signed URL is printed.
Expect `CLOUDINARY HEALTHY`. A partial configuration exits 1 naming the
missing variables.

## 3. Database migrations (one authorized step, never automatic)

```bash
cd backend
go run . -migrate-status   # read-only: shows pending migrations
go run . -migrate -confirm-production-migration
```

Take a Neon snapshot/branch first. Migrations are additive and idempotent;
the server refuses to serve on an unmigrated schema in production.

## 4. External configuration outside this repo

- **DNS**: point `richsteveschool.com.ng` at the Render service; confirm
  the custom domain in Render.
- **Paystack dashboard**: set the webhook URL to
  `https://richsteveschool.com.ng/payment/webhook`. The browser callback
  (`/student/payment`) and the webhook reconcile to the same payment.
- **Brevo**: verify the sending domain/address used in `MAIL_FROM`.
- **Cloudinary**: nothing to configure beyond the three credentials —
  delivery is authenticated-only by construction in code.

## 5. Smoke test after deploy

1. `GET /health` → `{"status":"ok"}`
2. Home page loads; log in as admin.
3. Upload an avatar (proves Cloudinary write + signed read).
4. Teacher score entry → publish a small class result → confirm a
   fee-paid student can see it and an owing student sees the blurred
   "contact the school admin" lock.
5. Start a ₦ fee payment in Paystack **test** mode first, approve it as
   admin, and confirm the student's balance clears.

## Notes

- `render.yaml` already declares every required variable (`sync: false`
  for secrets) with `APP_ENV=production`, `APP_DEBUG=false` and the
  canonical `APP_BASE_URL`. The free plan sleeps when idle and loses its
  disk on restart — uploads are on Cloudinary, so nothing is lost, but a
  paid plan is recommended for a school taking payments (cold starts can
  delay a Paystack webhook).
- Never commit `backend/.env`. It is git-ignored; the examples
  (`.env.example`, `.env.production.example`) are the committed templates.
