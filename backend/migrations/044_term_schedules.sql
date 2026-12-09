-- Additive only: no changes to results, pupils, files, payments or inboxes.
-- One revisioned document per term: editing a draft never changes the live copy.
CREATE TABLE term_schedules (
 term_id INTEGER PRIMARY KEY REFERENCES terms(id),
 revision INTEGER NOT NULL DEFAULT 0 CHECK(revision >= 0),
 draft JSONB NOT NULL DEFAULT '{"lessons":[],"breaks":[],"events":[]}'::jsonb,
 published JSONB,
 published_at TIMESTAMPTZ,
 published_revision INTEGER,
 updated_by TEXT NOT NULL DEFAULT '',
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE term_schedule_history (
 id BIGSERIAL PRIMARY KEY,
 term_id INTEGER NOT NULL REFERENCES terms(id),
 revision INTEGER NOT NULL,
 action TEXT NOT NULL CHECK(action IN ('save','publish','withdraw')),
 actor_role TEXT NOT NULL CHECK(actor_role IN ('admin','staff')),
 actor_id TEXT NOT NULL,
 document JSONB NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX term_schedule_history_term ON term_schedule_history(term_id,id DESC);
