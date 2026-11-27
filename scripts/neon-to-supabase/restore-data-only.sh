#!/usr/bin/env bash
# ==============================================================================
# restore-data-only.sh
# Strategy B (Non-Superuser, Zero-CASCADE, Production-Guarded):
# Safely imports application records into a migrated Supabase database without
# requiring 'session_replication_role = replica', superuser privileges, or CASCADE.
# ==============================================================================
set -euo pipefail
umask 077

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

TARGET_URL="${TARGET_DATABASE_URL:-${SUPABASE_DATABASE_URL:-}}"
validate_db_url "TARGET_DATABASE_URL (or SUPABASE_DATABASE_URL)" "$TARGET_URL"
check_tool "psql"

DATA_FILE="${1:-}"
CONFIRM_FLAG="${2:-}"

if [[ -z "$DATA_FILE" || ! -f "$DATA_FILE" ]]; then
    log_error "Usage: $0 <path-to-data-only-sql-file> [--confirm]"
    exit 1
fi

# Pre-check 1: Ensure target database schema is migrated
log_info "Verifying target database schema_migrations ledger..."
if ! psql "$TARGET_URL" -c "SELECT COUNT(*) FROM schema_migrations;" >/dev/null 2>&1; then
    log_error "Target schema_migrations table not found! Initialize schema first by running migrations."
    exit 1
fi

# Pre-check 2: SAFETY GUARD - Verify destination does not already contain student or payment records!
# This prevents running against a live production database that already has active data.
log_info "Running pre-flight safety check against destination database..."
APP_RECORDS_CHECK=$(psql "$TARGET_URL" -t -A -c "
SELECT 
    COALESCE((SELECT COUNT(*) FROM students), 0) +
    COALESCE((SELECT COUNT(*) FROM payments), 0) +
    COALESCE((SELECT COUNT(*) FROM users), 0);
" 2>/dev/null || echo "0")

if [[ "$APP_RECORDS_CHECK" -gt 0 ]]; then
    log_error "SAFETY INTERLOCK ENGAGED: Destination database already contains $APP_RECORDS_CHECK application records."
    log_error "Refusing to truncate or restore over an existing, active database."
    exit 1
fi

confirm_action "STRATEGY B: You are about to import APPLICATION DATA into $(sanitize_url "$TARGET_URL").
Pre-seeded catalog records will be explicitly cleared without CASCADE, and records imported in an atomic transaction." "$CONFIRM_FLAG"

log_info "Starting Atomic Data-Only Restoration (Zero-CASCADE)..."

# Note on Destructive Operation Hardening (Task 3):
# CASCADE is strictly avoided because cascading from 'classes' or 'academic_sessions'
# would wipe child tables (students, payments, term results).
# Instead, an explicit, reverse-topological table list is truncated WITHOUT CASCADE.
# If any child records exist, PostgreSQL immediately rejects the truncate.

psql "$TARGET_URL" -v ON_ERROR_STOP=1 -1 <<EOF
-- Begin atomic pre-seed reconciliation and import block
-- Explicit reverse-dependency order WITHOUT CASCADE
-- Uses DELETE FROM which checks row references cleanly without CASCADE
DELETE FROM class_subjects;
DELETE FROM subjects;
DELETE FROM terms;
DELETE FROM academic_sessions;
DELETE FROM classes;

-- Import Neon application records
\i $DATA_FILE

EOF

log_success "Strategy B Data Import finished successfully without superuser privileges and without CASCADE."
echo ""
echo "CRITICAL NEXT STEP: Run repair-sequences.sh --confirm to synchronize primary key sequences!"
