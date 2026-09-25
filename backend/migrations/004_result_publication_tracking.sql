-- Richsteve Academy - Result Publication Tracking (PostgreSQL / Neon)

-- Result Publication Tracking (draft -> compiled -> published)
CREATE TABLE IF NOT EXISTS result_publications (
    id           SERIAL PRIMARY KEY,
    class_id     INTEGER NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    session_id   INTEGER NOT NULL REFERENCES academic_sessions(id) ON DELETE CASCADE,
    term_id      INTEGER NOT NULL REFERENCES terms(id) ON DELETE CASCADE,
    status       VARCHAR(20) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'compiled', 'published')),
    published_at TIMESTAMPTZ,
    published_by VARCHAR(100),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT unique_result_publication UNIQUE (class_id, session_id, term_id)
);

CREATE INDEX IF NOT EXISTS idx_result_publications_status ON result_publications (status);
CREATE INDEX IF NOT EXISTS idx_result_publications_class_session_term ON result_publications (class_id, session_id, term_id);

-- Trigger to keep updated_at current on result_publications
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_result_publications_updated_at ON result_publications;
CREATE TRIGGER trg_result_publications_updated_at
    BEFORE UPDATE ON result_publications
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

-- Result Audit Log (tracks all changes to results)
CREATE TABLE IF NOT EXISTS result_audit_logs (
    id         SERIAL PRIMARY KEY,
    result_id  INTEGER NOT NULL REFERENCES results(id) ON DELETE CASCADE,
    action     VARCHAR(20) NOT NULL CHECK (action IN ('created', 'updated', 'published')),
    changed_by VARCHAR(100),
    old_values JSONB,
    new_values JSONB,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_result_audit_logs_result_id ON result_audit_logs (result_id);
CREATE INDEX IF NOT EXISTS idx_result_audit_logs_changed_at ON result_audit_logs (changed_at);

-- Enhance results table with publication tracking columns
ALTER TABLE results ADD COLUMN IF NOT EXISTS is_published BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE results ADD COLUMN IF NOT EXISTS publication_id INTEGER DEFAULT NULL REFERENCES result_publications(id) ON DELETE SET NULL;
ALTER TABLE results ADD COLUMN IF NOT EXISTS updated_by VARCHAR(100);
ALTER TABLE results ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
ALTER TABLE results ADD COLUMN IF NOT EXISTS published_by VARCHAR(100);
ALTER TABLE results ADD COLUMN IF NOT EXISTS published_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_results_is_published ON results (is_published);
CREATE INDEX IF NOT EXISTS idx_results_publication_id ON results (publication_id);

DROP TRIGGER IF EXISTS trg_results_updated_at ON results;
CREATE TRIGGER trg_results_updated_at
    BEFORE UPDATE ON results
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();
