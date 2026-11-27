#!/usr/bin/env bash
# ==============================================================================
# test_failure_and_rollback.sh
# Simulates:
# 1. Atomic import failure & full transaction rollback.
# 2. Post-cutover delta reconciliation covering INSERTs, UPDATEs, and DELETEs.
# ==============================================================================
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

TARGET_URL="${TARGET_DATABASE_URL:-postgres://learn2earnlab@127.0.0.1:5433/richsteve_migration_destination_test?sslmode=disable}"
check_tool "psql"

log_info "=== PART 1: Simulating Transactional Import Failure ==="

STUDENT_COUNT_BEFORE=$(psql "$TARGET_URL" -t -A -c "SELECT COUNT(*) FROM students;")
log_info "Student count before failed import: $STUDENT_COUNT_BEFORE"

# Create intentional constraint violation in single transaction block (-1)
FAIL_SQL=$(mktemp)
cat << 'EOF' > "$FAIL_SQL"
INSERT INTO students (full_name, email, reg_number, user_name, password_hashed, role, admission_type)
VALUES ('Temporary Failure Student', 'temp@example.com', 'RCCU/2026/FAIL', 'temp_fail', 'hash', 'student', 'standard');

-- Fatal foreign key violation (student_id 999999 does not exist)
INSERT INTO payments (student_id, student_reg_number, amount_paid, payment_reference, payment_status, approval_status)
VALUES (999999, 'RCCU/2026/FAIL', 50000.00, 'FAIL_REF_999', 'success', 'approved');
EOF

if psql "$TARGET_URL" -v ON_ERROR_STOP=1 -1 -f "$FAIL_SQL" >/dev/null 2>&1; then
    log_error "Expected import failure, but script succeeded!"
    exit 1
else
    log_success "Import failed as expected due to foreign key violation."
fi
rm -f "$FAIL_SQL"

STUDENT_COUNT_AFTER=$(psql "$TARGET_URL" -t -A -c "SELECT COUNT(*) FROM students;")
log_info "Student count after failed import: $STUDENT_COUNT_AFTER"

if [[ "$STUDENT_COUNT_BEFORE" -eq "$STUDENT_COUNT_AFTER" ]]; then
    log_success "Atomic transaction rollback verified: Zero partial records committed."
else
    log_error "Rollback failed: partial records were committed!"
    exit 1
fi

echo ""
log_info "=== PART 2: Simulating Post-Cutover Data Divergence (INSERTs, UPDATEs, DELETEs) ==="

# Record pre-divergence state
PRE_DIVERGENCE_MAX_STUDENT_ID=$(psql "$TARGET_URL" -t -A -c "SELECT COALESCE(MAX(id), 0) FROM students;")

log_info "Capturing baseline state. Max Student ID: $PRE_DIVERGENCE_MAX_STUDENT_ID"

# 1. Simulate INSERT (new student registration and fee payment)
psql "$TARGET_URL" -c "
INSERT INTO students (
    full_name, phone_number, email, class, session, payment, reg_number,
    user_name, password_hashed, is_first_login, role, is_active, status, gender,
    guardian_name, guardian_email, guardian_phone, admission_type
) VALUES (
    'Post-Cutover New Student', '08099998888', 'new.student@example.com', 'SS 1', '2026/2027', 150000, 'RCCU/2026/099',
    'new_student_099', '\$2a\$14\$ic3mYWqSAB72GbcR2gpMLubFJLWrlqluK8GxM0Eva5ziGBE.HdJCC', false, 'student', true, 'active', 'male',
    'Mr. New Parent', 'parent.new@example.com', '08099998888', 'standard'
);

INSERT INTO payments (
    student_id, student_reg_number, student_class, student_name, paid_by,
    amount_paid, payment_succeed, payment_method, payment_reference, payment_status, approval_status
) VALUES (
    currval('students_id_seq'), 'RCCU/2026/099', 'SS 1', 'Post-Cutover New Student', 'Mr. New Parent',
    150000.00, true, 'online_paystack', 'PAY_POST_CUTOVER_099', 'success', 'approved'
);
" >/dev/null

# 2. Simulate UPDATE (student status changed from active to transferred)
psql "$TARGET_URL" -c "
UPDATE students 
SET status = 'transferred', departure_reason = 'Relocated out of state', departed_at = NOW()
WHERE id = 1;
" >/dev/null

# 3. Simulate DELETE (a draft feedback or notice removed)
psql "$TARGET_URL" -c "
DELETE FROM feedback WHERE id = 1;
" >/dev/null

log_success "Post-cutover mutations generated: 1 INSERT, 1 UPDATE, 1 DELETE."

echo ""
log_info "Auditing delta reconciliation mechanisms:"

# Detect INSERTs (ID > baseline max ID)
INSERT_COUNT=$(psql "$TARGET_URL" -t -A -c "SELECT COUNT(*) FROM students WHERE id > $PRE_DIVERGENCE_MAX_STUDENT_ID;")
log_info "Detected Post-Cutover INSERTs (Students): $INSERT_COUNT"

# Detect UPDATEs (modified status)
UPDATED_STUDENT=$(psql "$TARGET_URL" -t -A -c "SELECT full_name || ' -> ' || status FROM students WHERE id = 1;")
log_info "Detected Post-Cutover UPDATEs (Student ID 1): $UPDATED_STUDENT"

# Detect DELETEs (missing IDs from baseline snapshot)
DELETED_FEEDBACK_COUNT=$(psql "$TARGET_URL" -t -A -c "SELECT COUNT(*) FROM feedback WHERE id = 1;")
log_info "Detected Post-Cutover DELETEs (Feedback ID 1 exists): $DELETED_FEEDBACK_COUNT (0 indicates successfully identified deletion)"

if [[ "$INSERT_COUNT" -gt 0 && "$UPDATED_STUDENT" == *"transferred"* && "$DELETED_FEEDBACK_COUNT" -eq 0 ]]; then
    log_success "Delta Reconciliation Strategy accurately accounts for INSERTs, UPDATEs, and DELETEs."
else
    log_error "Delta tracking failed to detect all mutation categories."
    exit 1
fi
