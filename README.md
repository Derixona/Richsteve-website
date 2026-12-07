# Richsteve Academy — Website & School Portal

The official website of **Richsteve Academy**, with a secure role-based
portal for students, teachers, parents, and school administrators/staff.

Visitors can explore the school, apply for admission online, and make
enquiries. Signed-in users get a personal dashboard: students check
results and pay fees, teachers enter scores and take attendance, parents
follow their children's progress, and the office runs admissions,
payments, promotions and records — all from a browser, with no paper
files to lose.

---

## The problem this solves

Running a school on paper creates the same headaches every term:

| The old way | The problem |
| --- | --- |
| Paper admission forms and files | Forms get lost, handwriting is misread, and there is no record of who applied or when |
| Manual fee collection and ledger books | Hard to prove who has paid, who is owing, or how much was collected this term |
| Hand-computed report cards | Slow, error-prone marking/transcription; results take weeks and mistakes reach parents |
| Parents travelling to school for updates | Checking a child's result or balance means a trip, a queue, and office hours |
| Results announced by noticeboard | Anybody can see a child's scores; nothing checks whether fees are cleared |
| Staff working from scattered notebooks | No clear record of which teacher entered which score, or when |

## How the portal solves it

- **Admissions online** — families apply from the public *Apply* page
  (personal details, class choice, passport photo). The office reviews,
  approves or rejects each application in the portal; approved students
  receive login credentials by email. Nothing depends on a paper file.
- **Fees you can prove** — fee structures are set per class/term, students
  pay by card through **Paystack**, and every payment is recorded,
  approved and exportable (CSV/ZIP) for the school's books. The balance a
  family sees is the same balance the office sees.
- **Scores entered once, checked by design** — teachers enter Continuous
  Assessment (0–30) and Exam (0–70) scores **only for the subjects they
  are assigned to teach**; the system refuses anything else. Class
  teachers review and publish results when they are ready.
- **Results that respect fees** — a student with outstanding fees sees a
  polite lock screen ("contact the school admin", showing the amount
  owed) instead of results — and the server sends **no marks at all**
  until the balance clears. No embarrassment, no leaked scores.
- **Parents stay connected** — a parent links their child(ren) once, then
  follows results, payments and announcements from home.
- **Attendance in the register, not a notebook** — class teachers mark
  the daily register for their own class only; the office can audit the
  history.
- **One source of truth** — PostgreSQL holds students, staff, sessions,
  terms, scores, payments and notices. Backups, exports and audits all
  read from the same place.

---

## Who uses it

| Role | What they get |
| --- | --- |
| **Visitor** | Public site: home, about, academics (Early Years → Senior Secondary), admissions, gallery, contact/feedback, online application |
| **Student** | Dashboard, published results, fee payment & receipts, attendance, timetable, noticeboard/news, profile & photo |
| **Teacher** | Score entry for assigned subjects, CA review, class attendance register, result publishing, my-class list |
| **Parent** | Linked children, each child's results and fee balance, noticeboard/news |
| **Admin / Office staff** | Everything: admissions approvals, people & classes, academic sessions/terms, assignments, fee structures, payment approval & exports, result compilation & remarks, promotion/graduation, gallery, noticeboard, feedback inbox, notification queue, settings |

Every role lands on its own dashboard after sign-in, and the interface
supports a **light and dark theme** (toggle in the header; the choice is
remembered).

## Feature highlights

- **Public website** — school overview, proprietor's corner, academics by
  level, admissions information, photo gallery, contact and feedback
  forms (with email delivery to the office).
- **Online admissions** — application with passport upload, document
  handling, office approval workflow, account activation by email link,
  credential resend, password reset.
- **Results & scoring** — CA 0–30 + Exam 0–70 per subject, grades
  (A ≥ 75, B ≥ 65, C ≥ 55, D ≥ 40, E < 40), batch entry, class-teacher
  review, publishing per class/term, admin compilation and remarks,
  official printable result sheets.
- **Fees & payments** — Paystack checkout (test and live modes), optional
  school charge percentage shown to families as its own line at checkout,
  automatic webhook reconciliation, one-pending-attempt protection
  against double charges, printable payment receipts, outstanding-balance
  tracking, office approval and CSV/ZIP exports.
- **Attendance** — class teachers mark their own class register; students
  can view their own attendance history.
- **People & academics** — students, teachers, parents and staff records;
  classes; academic sessions and terms (activate/close); subject and
  class-teacher assignments; student promotion and graduation between
  sessions.
- **Communication** — noticeboard and news per role, feedback inbox with
  internal notes and status tracking, email notifications (Brevo or SMTP)
  with a managed notification queue, optional SMS.
- **Media** — gallery and profile/passport photos stored on Cloudinary
  with authenticated (signed-URL) delivery; nothing sensitive is public.
- **Accessibility & polish** — measured WCAG colour contrast in both
  themes, responsive layout for phones, branded 404 page, friendly
  login redirects with safe return paths.

## Tech stack

| Layer | Technology |
| --- | --- |
| Backend | Go 1.27 (gorilla/mux, pgx v5, golang-jwt v5, bcrypt) |
| Database | PostgreSQL 17 (39 embedded migrations, applied deliberately — never automatically) |
| Frontend | Server-rendered HTML templates + vanilla CSS/JS (ES modules, no build step) |
| Payments | Paystack (checkout + signed webhooks) |
| Media | Cloudinary (authenticated delivery, signed URLs) |
| Email / SMS | Brevo or SMTP; SMS provider optional (off unless configured) |
| Hosting | Render (`render.yaml`); Neon for PostgreSQL |

## Project structure

```
backend/                 Go service: handlers, services, middleware, models
  migrations/            Numbered SQL migrations (embedded in the binary)
  scripts/check_cloudinary/  One-off Cloudinary health diagnostic
frontend/
  templates/             layouts/, components/, pages/public/, pages/portal/
  static/css/            styles.css (light & dark themes)
  static/js/             core/, public/, portal/, components/
  static/assets/img/     Site images (logo, photos, gallery defaults)
docs/                    DEPLOYMENT.md, REMEDIATION-2026-12-07.md
render.yaml              Render service definition
```

## Getting started (local development)

Prerequisites: **Go 1.27+**, **PostgreSQL 17**, Node 18+ (for JS tests).

```bash
git clone https://github.com/Derixona/Richsteve-website.git
cd Richsteve-website/backend

cp .env.example .env        # fill in your local values (see below)

go run . -migrate-status    # see pending migrations (read-only)
go run . -migrate           # apply them to your local database
go run .                    # http://localhost:3000
```

Generate the initial admin password hash:

```bash
go run scripts/generate_admin.go "your-strong-password"
# put the output in ADMIN_PASSWORD_HASH_B64 in .env
```

> **Never commit `backend/.env`.** It is git-ignored; the committed
> templates are `.env.example` (local) and `.env.production.example`.

### Key environment variables

| Variable | Purpose |
| --- | --- |
| `APP_ENV` | `development` / `production` (production boots only with a complete, safe config) |
| `APP_BASE_URL` | Canonical https origin, e.g. `https://richsteveschool.com.ng` |
| `DATABASE_URL` | PostgreSQL connection string |
| `JWT_SECRET` | Session signing secret (32+ chars in production) |
| `ADMIN_ID`, `ADMIN_PASSWORD_HASH_B64` | Bootstrap administrator login |
| `CLOUDINARY_CLOUD_NAME` / `_API_KEY` / `_API_SECRET` | Media storage (required in production) |
| `PAYSTACK_SECRET_KEY` / `PAYSTACK_PUBLIC_KEY` | Payments (both test or both live) |
| `PAYMENT_CHARGE_PERCENT` | Optional school charge at checkout, e.g. `2.5` |
| `MAIL_PROVIDER`, `BREVO_API_KEY`, `MAIL_FROM` | Email delivery |
| `PORT` | Listen port (default 3000) |

Full production checklist: **[docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)**.

## Deployment

The service deploys on **Render** from `render.yaml` (build: Go binary;
health check: `/health`). Before first production deploy:

1. Set every required variable (the server refuses to boot — and Render
   keeps the old instance serving — until the config is complete).
2. Point DNS for the school domain at Render and set `APP_BASE_URL`.
3. Run migrations once, deliberately:
   `go run . -migrate -confirm-production-migration`
4. Set the Paystack webhook URL to `https://<your-domain>/payment/webhook`.
5. Verify media with `go run ./scripts/check_cloudinary`.

See `docs/DEPLOYMENT.md` for the full walkthrough and smoke tests.

## Testing

```bash
cd backend && go vet ./... && go test -count=1 ./...
node --test frontend/tests/*.test.mjs     # from the repo root
```

CI (`.github/workflows/ci.yml`) runs the Go suite on PostgreSQL 17,
`govulncheck`, and the JS tests. Optional Playwright browser suites live
in `frontend/tests/e2e/` and run only with `RUN_BROWSER_TESTS=1`.

## Security notes

- Passwords hashed with bcrypt (cost 14); login uses a dummy-hash timing
  burn so unknown accounts take the same time as wrong passwords.
- JWT sessions (HS256, 24h, unique `jti`); role checks on every API route.
- Score entry is assignment-scoped server-side; the fee gate returns
  **no result data** to indebted students (fail-closed).
- Strict CSP and security headers; parameterized SQL throughout;
  uploads allow-listed by type and size; generic error messages (no
  internal details leaked); signed Cloudinary URLs generated server-side.
- Public forms explicitly POST (no credentials or personal data in URLs),
  and signed-out deep links redirect to login with a sanitized return
  path (open-redirect safe).

## Documentation

- `docs/DEPLOYMENT.md` — production deployment checklist.
- `docs/REMEDIATION-2026-12-07.md` — security/UI remediation log
  (payment charge split, assignment-based score entry, fee-locked
  results, contrast pass, repository history purge).

---

*Richsteve Academy — raising learners with character, curiosity and
excellence.* For enquiries, use the **Contact** page on the website.
