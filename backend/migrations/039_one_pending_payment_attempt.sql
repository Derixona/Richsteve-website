-- Migration 039: at most ONE pending payment attempt per student and fee.
--
-- WHY. InitializePayment retires superseded pending attempts and inserts a
-- new one, as two separate statements. Two concurrent requests (a double
-- click, two browser tabs, a retry racing the original) could both retire,
-- both insert, and both send a live Paystack checkout for the same fee. A
-- student completing both would pay twice for one fee; the office approving
-- both would credit the fee twice. The retire-then-insert sequence narrows
-- the window but cannot close it -- only the database can.
--
-- WHAT. A partial unique index over the pending rows only:
--
--   (student_id, fee_type, academic_session_id, term_id)
--   WHERE payment_status = 'pending'
--
-- Settled, failed and abandoned rows are untouched and unlimited -- a
-- student may have any history, just one live attempt per fee. The handler
-- treats a violation of this index as "another attempt won the race",
-- retires that attempt (reconcilePayment can still revive an abandoned row
-- if Paystack confirms money moved, so no payment can be lost this way)
-- and retries its own insert once.
--
-- EXISTING DUPLICATES. Rows written before this migration may already
-- contain more than one pending attempt for the same fee (that is the race
-- above, already happened). Creating the index over them would fail, so
-- they are retired first, keeping the NEWEST attempt per fee -- the one the
-- student most recently started. Retired attempts become 'abandoned', which
-- reconcilePayment accepts as revivable, so a student who paid on an older
-- checkout still settles correctly.
--
-- Additive and safe to re-run. No column is dropped, retyped or renamed.

UPDATE payments p
SET payment_status = 'abandoned'
WHERE p.payment_status = 'pending'
  AND EXISTS (
      SELECT 1 FROM payments q
      WHERE q.payment_status = 'pending'
        AND q.student_id = p.student_id
        AND q.fee_type IS NOT DISTINCT FROM p.fee_type
        AND q.academic_session_id IS NOT DISTINCT FROM p.academic_session_id
        AND q.term_id IS NOT DISTINCT FROM p.term_id
        AND q.id > p.id
  );

CREATE UNIQUE INDEX IF NOT EXISTS idx_payments_one_pending_attempt
    ON payments (student_id, fee_type, academic_session_id, term_id)
    WHERE payment_status = 'pending';

COMMENT ON INDEX idx_payments_one_pending_attempt IS
    'At most one live (pending) Paystack attempt per student and fee. Prevents double-click / two-tab double payment for the same fee; superseded attempts are retired to abandoned by InitializePayment.';
