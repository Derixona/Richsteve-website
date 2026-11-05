-- Migration 033: an append-only history of payment approval decisions (audit RSA-032).
-- payments.approved_by/approved_at hold only the latest decision.
CREATE TABLE IF NOT EXISTS payment_approval_events (
    id              BIGSERIAL    PRIMARY KEY,
    payment_id      INTEGER      NOT NULL REFERENCES payments(id) ON DELETE RESTRICT,
    previous_status VARCHAR(20)  NOT NULL,
    new_status      VARCHAR(20)  NOT NULL,
    decided_by      VARCHAR(128) NOT NULL,
    reason          TEXT         NOT NULL DEFAULT '',
    decided_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_payment_approval_events_payment
    ON payment_approval_events (payment_id, decided_at);

CREATE OR REPLACE FUNCTION payment_approval_events_immutable() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'payment_approval_events is append-only';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_payment_approval_events_immutable ON payment_approval_events;
CREATE TRIGGER trg_payment_approval_events_immutable
    BEFORE UPDATE OR DELETE ON payment_approval_events
    FOR EACH ROW EXECUTE FUNCTION payment_approval_events_immutable();
