-- Richsteve Academy - Public Registration Open/Close Window (PostgreSQL / Neon)
--
-- WHY THIS MIGRATION EXISTS
--   Until now the school could not close student registration while keeping an
--   academic session active. The public registration form derived its state
--   from one expression in handlers/pages.go:
--
--       RegistrationOpen: sessionName != "" && len(classes) > 0
--
--   In other words, "there is an active session" WAS "registration is open" --
--   the two concepts were the same variable. That makes the state
--
--       2026/2027  Session: ACTIVE   Registration: CLOSED
--
--   impossible to express, even though it is the normal state of affairs: a
--   school is permanently in a working session, and only accepts applications
--   during an intake window that opens and closes within it.
--
--   Worse, the POST endpoint had no window check at all
--   (handlers/registration.go). It consulted helpers.ActiveAcademicSession and
--   nothing else, so the "closed" branch on the public page was cosmetic: with
--   an active session configured, a direct POST to /register was accepted even
--   when the page said registration was closed.
--
-- WHAT THIS MIGRATION DOES
--   Adds one column that stores the registration window explicitly and
--   independently of the session's own lifecycle status. The admin controls it
--   through PUT /academic/sessions/{id}/registration.
--
-- WHY A COLUMN AND NOT A SEPARATE TABLE
--   The window is a property of a session ("is this year's intake open?"), it
--   is one boolean, and it is only ever meaningful for the single active
--   session. A registration_windows table would add a join and a second notion
--   of "current" without buying anything, and would raise a question this
--   design answers trivially: which window applies? The active session's.
--
-- WHY THE BACKFILL PRESERVES EXISTING BEHAVIOUR
--   Adding the column with DEFAULT FALSE alone would silently CLOSE
--   registration on every existing deployment -- a school in the middle of an
--   intake would find its application form shut the moment this shipped. So
--   the run that adds the column also backfills it to exactly what the old
--   derived expression produced: open for the active session, closed for every
--   other. Behaviour on deploy is therefore unchanged, and the admin can then
--   close and reopen the window as they choose.
--
-- Safe to re-run: the column is added and backfilled only if it does not
-- already exist, so re-running cannot overwrite an admin's open/closed choice.

DO $$
DECLARE
    column_exists BOOLEAN;
BEGIN
    SELECT EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name   = 'academic_sessions'
          AND column_name  = 'registration_open'
    ) INTO column_exists;

    IF NOT column_exists THEN
        -- Postgres 11+ adds a NOT NULL column with a constant default without a
        -- table rewrite, so this is instant even on a large table.
        ALTER TABLE academic_sessions
            ADD COLUMN registration_open BOOLEAN NOT NULL DEFAULT FALSE;

        -- Replicate the behaviour being replaced: an active session meant open
        -- registration; an inactive one meant no registration.
        --
        -- Deliberately done HERE, inside the same "column did not exist" branch
        -- rather than as an unconditional statement below. An unconditional
        -- backfill would reset the admin's choice on every re-run, silently
        -- reopening a registration the school had closed.
        UPDATE academic_sessions
        SET registration_open = (status = 'active');
    END IF;
END $$;

-- Note: no new index. The registration window is read with the same predicate
-- the active session already uses (WHERE status = 'active'), which
-- idx_academic_sessions_status (migration 002) covers.
