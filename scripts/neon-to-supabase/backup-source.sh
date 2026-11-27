#!/usr/bin/env bash
# ==============================================================================
# backup-source.sh
# Creates a safe, timestamped backup of the source Neon PostgreSQL database.
# Restrictive umask 077 is enforced so backups are readable only by owner.
# ==============================================================================
set -euo pipefail
umask 077

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

SOURCE_URL="${SOURCE_DATABASE_URL:-${DATABASE_URL:-}}"
validate_db_url "SOURCE_DATABASE_URL (or DATABASE_URL)" "$SOURCE_URL"
check_tool "pg_dump"

BACKUP_DIR="${BACKUP_DIR:-$SCRIPT_DIR/../../backups}"
mkdir -p "$BACKUP_DIR"
chmod 700 "$BACKUP_DIR"

TIMESTAMP=$(date '+%Y%m%d_%H%M%S')
FULL_DUMP_FILE="$BACKUP_DIR/neon_full_${TIMESTAMP}.dump"
DATA_SQL_FILE="$BACKUP_DIR/neon_data_${TIMESTAMP}.sql"

if [[ -f "$FULL_DUMP_FILE" || -f "$DATA_SQL_FILE" ]]; then
    log_error "Target backup file already exists. Aborting to prevent overwrite."
    exit 1
fi

log_info "Initiating backup from source: $(sanitize_url "$SOURCE_URL")"
log_info "Full custom format dump: $FULL_DUMP_FILE"
log_info "Data-only plain SQL dump: $DATA_SQL_FILE"

# 1. Custom format dump (Strategy A & B compatible, excludes provider-specific catalogs)
log_info "Exporting full schema and data (PostgreSQL custom format, schema public)..."
pg_dump "$SOURCE_URL" \
    --format=custom \
    --schema=public \
    --no-owner \
    --no-privileges \
    --file="$FULL_DUMP_FILE"

# 2. Plain data-only dump (Strategy B specific, excludes schema_migrations)
log_info "Exporting data-only SQL script (excluding schema_migrations)..."
pg_dump "$SOURCE_URL" \
    --data-only \
    --schema=public \
    --exclude-table=schema_migrations \
    --no-owner \
    --no-privileges \
    --file="$DATA_SQL_FILE"

# Ensure permissions remain strictly 600
chmod 600 "$FULL_DUMP_FILE" "$DATA_SQL_FILE"

log_success "Backup completed successfully with restrictive permissions (0600)."
ls -lh "$FULL_DUMP_FILE" "$DATA_SQL_FILE"
echo ""
echo "Next step: Run verify-backup.sh $FULL_DUMP_FILE to validate integrity."
