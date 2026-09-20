-- Richsteve Academy - Public Visitor Feedback (PostgreSQL / Neon)
--
-- WHY THIS MIGRATION EXISTS.
--
-- The public home page had a "Contact us" section whose form posted nowhere:
-- it had no action, no handler and no route, so a visitor who filled it in and
-- pressed Send saw the page sit still and their message was never stored
-- anywhere. The only working contact action on the site was a mailto: link,
-- which hands the visitor off to whatever mail client their device happens to
-- have -- and on a shared or locked-down machine, that is often none.
--
-- This table is the storage for the replacement: a public feedback form that
-- any visitor can submit WITHOUT signing in, and an admin-only screen that
-- reads back what they sent.
--
-- WHAT IT DELIBERATELY DOES NOT STORE.
--
-- No IP address, no user agent, no referrer, no visitor identifier. Feedback is
-- read by the school office to improve the website and its services; none of
-- that requires knowing who sent an anonymous message, and a school collecting
-- identifiable browsing records about parents and children who never signed in
-- would be collecting more than the feature needs. The throttle that slows
-- repeat submissions (see handlers/feedback.go) keeps its counts in memory for
-- exactly this reason: a rate limit needs a short-lived counter, not a
-- permanent record of who visited.
--
-- `name` and `email` are NULLABLE ON PURPOSE. Anonymous feedback is a first
-- class case, not a degraded one: a parent reporting a problem with the website
-- may reasonably not want their name attached, and requiring an email address
-- would exclude the visitor who has no intention of being contacted. Both are
-- length-capped rather than unbounded so a single submission cannot be used to
-- write megabytes of text into the column.
--
-- Safe for existing data: this migration only creates a new table and its
-- indexes. No existing row is read, rewritten or removed.

CREATE TABLE IF NOT EXISTS feedback (
    id          SERIAL PRIMARY KEY,
    -- Who wrote it. Both optional; the admin screen renders NULL as
    -- "Anonymous" rather than as an empty cell.
    name        VARCHAR(120),
    email       VARCHAR(254),
    -- What kind of feedback it is. Constrained to the fixed set the form
    -- offers, so an unrecognised value cannot be stored even if a request
    -- bypasses the form -- the handler validates too, but a CHECK is the one
    -- guarantee that survives a future caller that forgets to.
    category    VARCHAR(40) NOT NULL DEFAULT 'general'
                CHECK (category IN ('suggestion', 'complaint', 'website_issue',
                                    'school_service', 'compliment', 'general', 'other')),
    -- Optional 1-5 star rating. 'rating IS NULL' is spelled out because a
    -- CHECK whose expression evaluates to NULL is treated as satisfied, so
    -- "rating BETWEEN 1 AND 5" alone would accept NULL only by accident and
    -- would accept it silently.
    rating      SMALLINT CHECK (rating IS NULL OR (rating BETWEEN 1 AND 5)),
    -- The feedback itself. Required: it is the entire point of the row, and a
    -- blank submission is what a spam bot sends first. btrim() rather than a
    -- bare <> '' because a message of nothing but spaces is blank too.
    message     TEXT NOT NULL CHECK (btrim(message) <> ''),
    -- Review state. 'new' is the arrival state; the admin screen counts these
    -- for its sidebar badge. Nothing is ever DELETED from this table by the
    -- application -- 'archived' is the retirement state, so a decision to stop
    -- showing feedback never destroys the record of it.
    status      VARCHAR(20) NOT NULL DEFAULT 'new'
                CHECK (status IN ('new', 'reviewed', 'resolved', 'archived')),
    -- The office's internal note. NEVER rendered on any public page, and
    -- readable only through admin-only endpoints.
    admin_notes TEXT,
    -- Review audit. Nullable because a 'new' row genuinely has not been
    -- reviewed -- writing NOW() or a placeholder name at insert time would
    -- fabricate a review that never happened. reviewed_by is the account label
    -- ('admin'), matching how admin_credentials.account_id and the other audit
    -- columns in this schema (results.entered_by, teacher_attendance.marked_by)
    -- already record an author.
    reviewed_at TIMESTAMPTZ,
    reviewed_by VARCHAR(100),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- The admin list is read newest-first and paged. Without this the newest
-- feedback -- the only kind anyone is looking for -- is the most expensive
-- thing on the page to find.
CREATE INDEX IF NOT EXISTS idx_feedback_created_at ON feedback (created_at DESC);

-- The status filter and the "how many are new" badge both select on this, and
-- the badge count runs on every admin page render.
CREATE INDEX IF NOT EXISTS idx_feedback_status ON feedback (status);

CREATE INDEX IF NOT EXISTS idx_feedback_category ON feedback (category);

-- Filters by rating and the ordering the admin table uses for it.
CREATE INDEX IF NOT EXISTS idx_feedback_rating ON feedback (rating);

-- NO INDEX ON name/email/message, DELIBERATELY. The admin search matches a
-- substring (see services/feedback_service.go), and a substring match with a
-- leading wildcard cannot use a B-tree index at all -- adding one would be
-- dead weight that still leaves the query scanning. The alternative that would
-- work, a pg_trgm GIN index, needs CREATE EXTENSION on the database, which the
-- application's migration user is not guaranteed to hold on Neon; shipping a
-- migration that fails on a permissions error to make a school's feedback
-- search marginally faster is the wrong trade. The table holds one row per
-- visitor comment, so the scan is over a small set by construction.
