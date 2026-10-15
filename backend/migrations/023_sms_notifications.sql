-- Richsteve Academy - Transactional SMS (Brevo) (PostgreSQL / Neon)
--
-- WHY THIS EXISTS. The school needs to reach families by text as well as by
-- email: a receipt for an approved payment, an acknowledgment that an
-- application arrived. Email already reaches them, and there is nothing wrong
-- with it -- but a fee receipt is time-sensitive in a way a welcome mail is not,
-- and a phone is the thing a Nigerian family actually has.
--
-- WHAT THIS ADDS. Two things that have to exist together: somewhere to record
-- that a person agreed to be texted, and a durable queue for the messages
-- themselves.
--
-- WHY CONSENT IS A COLUMN AND WHY IT DEFAULTS TO FALSE. There is no consent
-- mechanism anywhere in this application today, and adding SMS without one would
-- mean texting every phone number the school holds the moment the transport is
-- switched on -- including numbers collected for entirely different reasons,
-- and including numbers that belong to somebody other than the person the row
-- names. FALSE means the school texts exactly the people who opted in on a form,
-- and nobody else, on the day this migration runs and on every day after it.
--
-- There is deliberately NO BACKFILL. Existing rows keep FALSE. A backfill would
-- be the school deciding on a family's behalf that a number in the database is
-- consent to receive paid messages on it, which is precisely the assumption this
-- column exists to prevent. Numbers are also left exactly as they were entered;
-- normalisation happens on the way to the provider, never in storage.
--
-- ==========================================
-- SMS CONSENT
-- ==========================================
--
-- students: the applicant opting in on the public registration form.
--
-- parents: the guardian opting in when the office (or the office's own staff
-- panel) creates their account. Parents have no self-service settings page, so
-- this form is the only place their consent can be captured today.
--
-- teachers are deliberately absent. Nothing a teacher receives over SMS in this
-- application exists: their one notification is a one-time password, and
-- credentials are never sent by text. A column with no writer and no reader
-- would be a standing invitation to use it later without that decision being
-- made again.
ALTER TABLE students ADD COLUMN IF NOT EXISTS sms_consent BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE parents  ADD COLUMN IF NOT EXISTS sms_consent BOOLEAN NOT NULL DEFAULT FALSE;

-- ==========================================
-- SMS OUTBOX
-- ==========================================
--
-- The queue a worker drains. Why a table rather than a goroutine, and why
-- dedupe_key is unique rather than merely indexed, are argued in
-- backend/sms/outbox.go; the short version is that a row survives a redeploy, a
-- UNIQUE constraint is a real mutual exclusion across two application instances
-- where an in-process map is not, and nothing Brevo documents is an idempotency
-- key -- so the application has to be the thing that refuses to ask twice.
--
-- dedupe_key is TEXT, not a hash: it is the identity of one notification
-- ("payment_approved:412:student:7"), and when two rows collide an operator
-- reading the table should be able to see why, without re-deriving anything. It
-- is built as <event instance>:<who> -- see the callers in
-- services/notification_service.go and handlers/registration.go.
--
-- recipient stores E.164 ONLY -- "+" and digits. The value in students or
-- parents is untouched; this is the normalised form produced for the provider,
-- and keeping the two apart is what stops a bad guess from being written back
-- over what the family actually typed.
--
-- body is the message as it will be sent. It is stored because the row is the
-- unit of delivery: the worker must not reconstruct a message from data that may
-- have changed since the event, since a receipt that says a different amount
-- from the one approved would be worse than no receipt at all.
--
-- last_error is for the operator. Nothing writes a request body into it -- see
-- the redaction in backend/sms/brevo.go -- and the worker truncates it.
CREATE TABLE IF NOT EXISTS sms_outbox (
    id          BIGSERIAL PRIMARY KEY,
    dedupe_key  TEXT NOT NULL UNIQUE,
    event_type  TEXT NOT NULL,
    recipient   TEXT NOT NULL,
    body        TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending', 'sent', 'failed')),
    attempts    INTEGER NOT NULL DEFAULT 0,
    last_error  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at     TIMESTAMPTZ
);

-- The worker's only read: the oldest pending rows, a bounded number of them.
-- The partial form is what keeps the index proportional to the backlog rather
-- than to every message the school has ever sent -- a table that is 99%
-- 'sent' should not be 99% index.
CREATE INDEX IF NOT EXISTS idx_sms_outbox_pending
    ON sms_outbox (id)
    WHERE status = 'pending';
