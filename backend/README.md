# Richsteve Academy - School Management System (Backend)

Go backend for the Richsteve Academy School Management System: public
website, student portal, parent portal, teacher portal, and admin/staff
portal, backed by PostgreSQL (designed for [Neon](https://neon.tech)).

## Tech stack

- **Backend:** Go, `net/http`, [gorilla/mux](https://github.com/gorilla/mux)
- **Database:** PostgreSQL via [`jackc/pgx/v5/stdlib`](https://github.com/jackc/pgx)
  (standard `database/sql` interface)
- **Templates:** Go `html/template`, server-rendered dashboards per role
- **Auth:** Bcrypt password hashes + opaque bearer/cookie tokens persisted
  in a `sessions` table (role is fixed at login time, see
  [Authentication](#authentication) below)
- **Email:** SMTP via `gopkg.in/mail.v2`

## Project layout

```
school-backend/
  main.go              route wiring
  database/db.go       PostgreSQL connection (Neon-ready)
  migrations/          ordered, idempotent PostgreSQL schema (see migrations/README.md)
  handlers/            HTTP handlers (auth, students, teachers, parents, payments, results, pages, email)
  middleware/          auth + role-based authorization middleware
  models/              Go structs mirroring the database tables
  services/            result calculation/publication, notifications, parent/child linking
  helpers/             password hashing, tokens, reg-number/employee-number generation, notifications
  email/               SMTP sending + templated notification emails
  frontend/            server-rendered templates + static assets (CSS/JS/uploads)
  scripts/             one-off admin credential generator
  .env.example         documented environment variables
```

## Environment configuration

Copy `.env.example` to `.env` and fill in real values. `.env` is
git-ignored and must never be committed.

Required:

- `DATABASE_URL` — PostgreSQL connection string (Neon gives you this
  directly; it already includes `sslmode=require`).
- `ADMIN_ID` / `ADMIN_PASSWORD_HASH` — the admin account. There is no
  `admins` table; the admin (and admin-staff) accounts are configured
  entirely through environment variables. Generate the hash with:

  ```bash
  go run ./scripts/generate_admin.go "your-strong-password"
  ```

  **Important:** bcrypt hashes contain `$` characters that many `.env`
  loaders try to expand as variable references. Always wrap the hash in
  single quotes in `.env`:

  ```env
  ADMIN_PASSWORD_HASH='$2a$14$examplehashvaluegoeshere...'
  ```

- `ADMIN_STAFF_ID` / `ADMIN_STAFF_PASSWORD_HASH` — same idea, for the
  "admin staff" role.
- `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD` — used for welcome
  emails, one-time passwords, and payment/result notifications. Email
  failures are logged and never crash a request.

See `.env.example` for the full list and alternate discrete `DB_*`
variables (for local Postgres instances that don't use a single
connection string).

## Database setup (Neon)

1. Create a project on [Neon](https://neon.tech) and copy its connection
   string into `DATABASE_URL`.
2. Apply the migrations in order — see
   [`migrations/README.md`](migrations/README.md) for the full list and
   exact `psql` commands. In short:

   ```bash
   for f in migrations/*.sql; do psql "$DATABASE_URL" -f "$f"; done
   ```

   Every migration is idempotent (`CREATE TABLE IF NOT EXISTS`,
   `ADD COLUMN IF NOT EXISTS`, `ON CONFLICT DO NOTHING`), so this is safe
   to re-run.
3. Generate and set your admin credentials as described above.

The app itself also creates/upgrades a `sessions` table automatically on
startup (used to store bearer/cookie tokens) — that one table doesn't need
a manual migration step.

## Running locally

```bash
go run .
```

The server listens on `http://localhost:9000` and serves both the JSON
API and the server-rendered HTML pages. Static assets are served from
`frontend/static/` and `../img/`.

To build a binary instead of using `go run`:

```bash
go build -o richsteve-server .
./richsteve-server
```

## Authentication & authorization

- Passwords are hashed with bcrypt (`helpers.HashPassword` /
  `helpers.CheckPasswordMatch`). Password hashes are never serialized in
  API responses (`json:"-"` on all `PasswordHashed` fields).
- **One sign-in page for every account type.** `/login` asks for an
  identifier — an email, a registration number, an employee number or a
  username, according to the account — and a password, and nothing else.
  There is no role selector on the page and no role field the server
  honours: `AuthHandler.Login` finds the account the credentials belong to
  by checking the configured admin and admin-staff accounts and the
  `students`, `teachers` and `parents` tables in a fixed order, and accepts
  a match only once the password verifies against that row's own hash. The
  role is then read from the account the server found and turned into a
  landing page by `helpers.DashboardPathForRole`, the one place a role maps
  to a dashboard (see `helpers/roles.go`). A role that mapping does not
  recognise has no destination, and such an account is refused a session
  rather than defaulted to the admin dashboard.
- On login, a signed JWT is issued and recorded in the
  `sessions` table **together with the role that was authenticated**
  (`helpers.GenerateToken(userID, role)`). The role is deliberately fixed
  at login time rather than re-derived later by looking up `userID` in the
  `students`/`teachers`/`parents` tables in turn — those tables each have
  their own independent auto-incrementing ID, so the same numeric ID can
  legitimately exist in more than one table. Re-deriving the role from ID
  alone would misidentify a user whenever such a collision occurred.
- `middleware.AuthMiddleWare` validates the token (bearer header or
  `auth_token` cookie) on every protected route and attaches the user ID
  and role to the request context.
- `middleware.RequireRole` / `RequireAnyRole` enforce role-based access on
  top of that.
- Ownership checks (not just role checks) are enforced in handlers via
  `handlers/authz.go` (`canAccessStudent`, `canAccessTeacher`,
  `canAccessParent`) so that, for example, a student can only fetch their
  own record, and a parent can only view a child they are actually linked
  to via `parent_children` — even though the underlying routes accept an
  arbitrary `{id}`.

## Results workflow

Academic sessions → terms → classes → subjects → class-subject links are
all stored in dedicated tables (see `migrations/002_academic_structure.sql`).
Result entry validates `0 ≤ CA ≤ 30` and `0 ≤ exam ≤ 70` server-side,
computes `total = CA + exam`, a letter grade, and a remark
(`services/result_service.go`). Saving a result uses
`INSERT ... ON CONFLICT (student_id, subject, session, term) DO UPDATE`
against a unique constraint on `results`, so re-entering a score for the
same student/subject/session/term updates the existing row instead of
duplicating it.

Results are **not visible** to students/parents until an admin/staff user
calls `/result/publish` for a class/session/term, which also calculates
and persists each student's class position based on their average score
across all subjects.

## Tests

```bash
go vet ./...
go test ./...
gofmt -l .   # should print nothing
```

Unit tests cover the grading/remark logic (`services`) and the
role-based auth middleware (`middleware`). The full request flow
(registration, login, IDOR checks, payments, result publish/visibility)
was manually verified end-to-end against a real local PostgreSQL 16
instance during development; there is no automated integration-test
harness against a database in this repository yet — see "Known
limitations" below.

## Known limitations / suggested follow-ups

- No automated integration tests against a real database are checked in
  (would need a test database or `testcontainers`-style setup).
- Some student/parent-facing pages (timetable, payment history, results
  table on the dashboard) still render mostly static example content in
  their HTML; only the identity fields (name, class, reg number, term)
  and the already-existing JSON APIs are wired to real data. Wiring every
  remaining table/section to a dedicated JSON endpoint is straightforward
  follow-up work using the same pattern as `/result/my-results`.
- Admin avatar storage is filesystem-based with no accompanying database
  column (there is no `admins` table since the admin account lives in
  environment variables) — the path is currently just logged.
