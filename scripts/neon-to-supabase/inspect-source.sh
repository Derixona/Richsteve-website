#!/usr/bin/env bash
# ==============================================================================
# inspect-source.sh
# Inspects the source Neon PostgreSQL database safely without modifying data.
# ==============================================================================
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

SOURCE_URL="${SOURCE_DATABASE_URL:-${DATABASE_URL:-}}"
validate_db_url "SOURCE_DATABASE_URL (or DATABASE_URL)" "$SOURCE_URL"
check_tool "psql"

log_info "Inspecting Source Database: $(sanitize_url "$SOURCE_URL")"

# Safe connectivity test with 5s timeout to prevent hanging on paused Neon compute
log_info "Testing database connectivity (5s timeout)..."
if ! PGCONNECT_TIMEOUT=5 psql "$SOURCE_URL" -c "SELECT current_database(), current_user, version();" >/tmp/source_test.txt 2>&1; then
    log_warn "Connection to source database failed or timed out."
    cat /tmp/source_test.txt >&2
    echo ""
    log_warn "If using Neon, note that compute quota exhaustion will cause connection timeouts or rejection."
    exit 2
fi

log_success "Connected to Source Database successfully."
cat /tmp/source_test.txt

echo ""
log_info "Fetching schema migration ledger status..."
psql "$SOURCE_URL" -c "
SELECT version, checksum, applied_at
FROM schema_migrations
ORDER BY version ASC;
" || log_warn "Could not read schema_migrations table."

echo ""
log_info "Fetching table list and row counts..."
psql "$SOURCE_URL" -c "
SELECT
    schemaname,
    relname AS table_name,
    n_live_tup AS estimated_row_count
FROM pg_stat_user_tables
WHERE schemaname = 'public'
ORDER BY relname ASC;
"
