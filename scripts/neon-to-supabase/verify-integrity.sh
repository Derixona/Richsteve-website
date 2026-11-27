#!/usr/bin/env bash
# ==============================================================================
# verify-integrity.sh
# Performs foreign key and relational integrity audits across target database.
# ==============================================================================
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

TARGET_URL="${TARGET_DATABASE_URL:-${SUPABASE_DATABASE_URL:-}}"
validate_db_url "TARGET_DATABASE_URL (or SUPABASE_DATABASE_URL)" "$TARGET_URL"
check_tool "psql"

log_info "Performing Relational Integrity Checks: $(sanitize_url "$TARGET_URL")"

log_info "1. Checking orphaned results (results with non-existent student_id):"
psql "$TARGET_URL" -c "
SELECT r.id, r.student_id
FROM results r
LEFT JOIN students s ON r.student_id = s.id
WHERE s.id IS NULL;
"

echo ""
log_info "2. Checking orphaned payments (payments with invalid student_id):"
psql "$TARGET_URL" -c "
SELECT p.id, p.student_id, p.payment_reference
FROM payments p
LEFT JOIN students s ON p.student_id = s.id
WHERE p.student_id IS NOT NULL AND s.id IS NULL;
"

echo ""
log_info "3. Checking parent/guardian links (parent_children with invalid parent_id or student_id):"
psql "$TARGET_URL" -c "
SELECT pc.id, pc.parent_id, pc.student_id
FROM parent_children pc
LEFT JOIN parents p ON pc.parent_id = p.id
LEFT JOIN students s ON pc.student_id = s.id
WHERE p.id IS NULL OR s.id IS NULL;
"

echo ""
log_info "4. Checking student attendance links:"
psql "$TARGET_URL" -c "
SELECT sa.id, sa.student_id
FROM student_attendance sa
LEFT JOIN students s ON sa.student_id = s.id
WHERE s.id IS NULL;
"

log_success "Integrity verification check completed."
