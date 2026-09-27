-- Richsteve Academy - School approval of payments (PostgreSQL / Neon)
--
-- WHY THIS EXISTS. Until this migration a successful Paystack transaction WAS
-- the school's approval of it. reconcilePayment wrote payment_status = 'success'
-- and, in the same statement, approved_by = 'paystack' and approved_at = NOW().
-- Every balance query sums rows WHERE payment_status = 'success', so a student's
-- dashboard showed PAID the instant the checkout closed -- before anyone at the
-- school had looked at the payment at all, and with the school's own approval
-- columns stamped by the payment gateway.
--
-- Paystack confirming that money moved is not the same decision as the school
-- accepting it, and the two were the same column. There was nowhere to record
-- "verified, but not yet approved", so there was no state in which a payment
-- could wait for the Main Admin.
--
-- WHAT THIS ADDS. A second, independent state. payment_status keeps exactly the
-- meaning it already had -- the state of the Paystack transaction, written only
-- by Paystack verification and the webhook. approval_status records what the
-- SCHOOL decided about that transaction, and is written only by the Main Admin.
--
-- A payment therefore has to satisfy BOTH to count toward a student's paid
-- balance: payment_status = 'success' AND approval_status = 'approved'.
--
-- WHY THE DEFAULT IS 'approved', AND WHY THAT IS THE WHOLE BACKWARD
-- COMPATIBILITY STORY. Every row that already exists -- every historic payment,
-- and every manually recorded one -- becomes 'approved' the instant this runs.
-- Nothing that already counts toward a balance stops counting, no student's
-- status changes, and no historical record is rewritten. Only rows the Paystack
-- flow creates from now on start at 'pending', and they do so because
-- InitializePayment and reconcilePayment both name it explicitly rather than
-- relying on this default.
--
-- THIS MIGRATION IS ADDITIVE AND SAFE TO RE-RUN. No column is dropped, retyped
-- or renamed, no table is created, no existing row is modified, and no existing
-- migration is touched. ADD COLUMN ... NOT NULL DEFAULT on PostgreSQL 11+ does
-- not rewrite the table.

ALTER TABLE payments ADD COLUMN IF NOT EXISTS approval_status VARCHAR(20) NOT NULL DEFAULT 'approved'
    CHECK (approval_status IN ('pending', 'approved', 'rejected'));

CREATE INDEX IF NOT EXISTS idx_payments_approval_status ON payments (approval_status);

COMMENT ON COLUMN payments.approval_status IS
    'The school''s decision about a payment. pending = Paystack verified it and the office has not reviewed it yet; approved/rejected = the Main Admin has decided. Independent of payment_status, which is the Paystack transaction state. Only payment_status = ''success'' AND approval_status = ''approved'' counts toward a student''s paid balance.';
