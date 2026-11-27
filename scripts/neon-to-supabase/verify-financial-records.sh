#!/usr/bin/env bash
# ==============================================================================
# verify-financial-records.sh
# Verifies the financial integrity of payments and fees in the database.
# ==============================================================================
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

TARGET_URL="${TARGET_DATABASE_URL:-${SUPABASE_DATABASE_URL:-}}"
validate_db_url "TARGET_DATABASE_URL (or SUPABASE_DATABASE_URL)" "$TARGET_URL"
check_tool "psql"

log_info "Auditing Financial Records in target: $(sanitize_url "$TARGET_URL")"

log_info "1. Total payments grouped by approval status:"
psql "$TARGET_URL" -c "
SELECT 
    COALESCE(approval_status, 'NULL') AS status,
    COUNT(*) AS total_transactions,
    SUM(amount_paid) AS total_amount_naira
FROM payments
GROUP BY approval_status
ORDER BY total_transactions DESC;
" || log_warn "Could not query payments table."

echo ""
log_info "2. Checking for abnormal payment records (negative or NULL amount):"
psql "$TARGET_URL" -c "
SELECT id, student_id, amount_paid, payment_reference, date_paid
FROM payments
WHERE amount_paid IS NULL OR amount_paid <= 0;
"

echo ""
log_info "3. Duplicate reference audit (must be 0 duplicate transaction references):"
psql "$TARGET_URL" -c "
SELECT payment_reference, COUNT(*) AS count
FROM payments
WHERE payment_reference IS NOT NULL AND payment_reference <> ''
GROUP BY payment_reference
HAVING COUNT(*) > 1;
"

echo ""
log_info "4. Fee structures overview:"
psql "$TARGET_URL" -c "
SELECT id, class_id, term_id, amount, created_at
FROM fee_structures
ORDER BY class_id, term_id;
" || log_warn "Could not query fee_structures table."

log_success "Financial verification check complete."
