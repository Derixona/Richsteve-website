-- Migration 038: separate the fee amount from the school payment charge.
--
-- WHY THIS EXISTS. A payment row used to carry one money figure, amount_paid:
-- the total the family was asked to pay on Paystack. That total is the right
-- figure to reconcile against Paystack, but it is the WRONG figure to settle a
-- fee with once the school adds its own payment charge
-- (PAYMENT_CHARGE_PERCENT). With a 2.5% charge, a family paying a 25,000
-- outstanding fee pays 25,625, and summing amount_paid against the 25,000 due
-- would count the 625 charge as fee money — masking a shortfall if the fee
-- were ever re-priced, and inflating every "amount paid towards fees" figure
-- the school reports.
--
-- WHAT THIS ADDS. Two columns that split amount_paid into its parts:
--
--   fee_amount     the outstanding fee the payment settles (before charge)
--   charge_amount  the school's own payment charge on that fee
--
-- amount_paid stays exactly what it was — the total charged on Paystack
-- (fee_amount + charge_amount) — so Paystack reconciliation, receipts for
-- the total paid, and TotalAmountPaid (money actually received) are
-- unchanged. Fee-balance queries now sum fee_amount: only the fee portion
-- settles a fee.
--
-- BACKFILL. Every existing row was written while the charge was 0, so for
-- those rows fee_amount = amount_paid and charge_amount = 0 is not an
-- approximation, it is the truth. The UPDATE is guarded so re-running this
-- migration after new rows exist cannot rewrite them: it only touches rows
-- that still carry the column defaults (both zero).
--
-- This migration is additive and safe to re-run. No column is dropped,
-- retyped or renamed, and no existing row's amount_paid is modified.

ALTER TABLE payments ADD COLUMN IF NOT EXISTS fee_amount NUMERIC(12, 2) NOT NULL DEFAULT 0
    CHECK (fee_amount >= 0);
ALTER TABLE payments ADD COLUMN IF NOT EXISTS charge_amount NUMERIC(12, 2) NOT NULL DEFAULT 0
    CHECK (charge_amount >= 0);

UPDATE payments
SET fee_amount = amount_paid, charge_amount = 0
WHERE fee_amount = 0 AND charge_amount = 0 AND amount_paid > 0;

COMMENT ON COLUMN payments.fee_amount IS
    'The outstanding fee portion of this payment (before the school payment charge). Fee balances sum this column: only the fee portion settles a fee.';
COMMENT ON COLUMN payments.charge_amount IS
    'The school''s own payment charge portion of this payment (PAYMENT_CHARGE_PERCENT of the outstanding fee at initialize time). amount_paid = fee_amount + charge_amount.';
