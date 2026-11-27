#!/usr/bin/env bash
# ==============================================================================
# inspect-destination.sh
# Inspects target Supabase PostgreSQL database via Session Pooler (port 5432).
# ==============================================================================
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

TARGET_URL="${TARGET_DATABASE_URL:-${SUPABASE_DATABASE_URL:-}}"
validate_db_url "TARGET_DATABASE_URL (or SUPABASE_DATABASE_URL)" "$TARGET_URL"
check_tool "psql"

log_info "Inspecting Destination Database: $(sanitize_url "$TARGET_URL")"

# Validate pooler port warning
if echo "$TARGET_URL" | grep -q ":6543"; then
    log_warn "TARGET_DATABASE_URL is configured on port 6543 (Transaction Pooler)."
    log_warn "The Go backend and migration runner require port 5432 (Session Pooler) to support advisory locks and prepared statements."
fi

log_info "Connecting to target Supabase database..."
psql "$TARGET_URL" -c "SELECT current_database(), current_user, version();"

echo ""
log_info "Checking existing schemas in target..."
psql "$TARGET_URL" -c "
SELECT schema_name 
FROM information_schema.schemata 
ORDER BY schema_name;
"

echo ""
log_info "Checking existing tables in 'public' schema..."
psql "$TARGET_URL" -c "
SELECT table_name 
FROM information_schema.tables 
WHERE table_schema = 'public' 
ORDER BY table_name;
"

echo ""
log_info "Checking migration ledger (schema_migrations) if present..."
psql "$TARGET_URL" -c "
SELECT COUNT(*) AS applied_migrations_count 
FROM schema_migrations;
" 2>/dev/null || log_info "schema_migrations table does not exist yet (clean destination)."

log_success "Destination inspection finished."
