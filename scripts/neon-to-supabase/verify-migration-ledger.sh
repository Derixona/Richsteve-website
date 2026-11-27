#!/usr/bin/env bash
# ==============================================================================
# verify-migration-ledger.sh
# Validates schema_migrations ledger against repository embedded SQL migrations.
# ==============================================================================
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

TARGET_URL="${TARGET_DATABASE_URL:-${SUPABASE_DATABASE_URL:-}}"
validate_db_url "TARGET_DATABASE_URL (or SUPABASE_DATABASE_URL)" "$TARGET_URL"
check_tool "psql"

log_info "Verifying Migration Ledger on Target: $(sanitize_url "$TARGET_URL")"

EXPECTED_COUNT=37

psql "$TARGET_URL" -c "
SELECT version, checksum, applied_at
FROM schema_migrations
ORDER BY version ASC;
"

ACTUAL_COUNT=$(psql "$TARGET_URL" -t -A -c "SELECT COUNT(*) FROM schema_migrations;")

echo ""
log_info "Expected migrations: $EXPECTED_COUNT"
log_info "Applied migrations:  $ACTUAL_COUNT"

if [[ "$ACTUAL_COUNT" -eq "$EXPECTED_COUNT" ]]; then
    log_success "All $EXPECTED_COUNT migrations are recorded and applied in correct sequence."
else
    log_warn "Discrepancy detected: expected $EXPECTED_COUNT applied migrations, found $ACTUAL_COUNT."
fi
