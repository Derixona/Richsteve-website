#!/usr/bin/env bash
# ==============================================================================
# restore-schema.sh
# Strategy A: Restores schema and objects from verified backup to Supabase.
# ==============================================================================
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

TARGET_URL="${TARGET_DATABASE_URL:-${SUPABASE_DATABASE_URL:-}}"
validate_db_url "TARGET_DATABASE_URL (or SUPABASE_DATABASE_URL)" "$TARGET_URL"
check_tool "pg_restore"

BACKUP_FILE="${1:-}"
CONFIRM_FLAG="${2:-}"

if [[ -z "$BACKUP_FILE" || ! -f "$BACKUP_FILE" ]]; then
    log_error "Usage: $0 <path-to-custom-dump-file> [--confirm]"
    exit 1
fi

confirm_action "STRATEGY A: You are about to restore the FULL SCHEMA and DATA into $(sanitize_url "$TARGET_URL"). This will modify existing tables." "$CONFIRM_FLAG"

log_info "Starting Schema Restoration into Supabase..."
# Restore public schema, omitting owners and privileges to preserve Supabase role hierarchy
pg_restore \
    --dbname="$TARGET_URL" \
    --schema=public \
    --clean \
    --if-exists \
    --no-owner \
    --no-privileges \
    --single-transaction \
    "$BACKUP_FILE"

log_success "Strategy A Schema Restoration completed successfully."
echo "Please run verify-migration-ledger.sh and verify-sequences.sh next."
