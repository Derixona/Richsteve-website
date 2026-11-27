#!/usr/bin/env bash
# ==============================================================================
# prepare-rollback.sh
# Prepares rollback state and documents instant rollback procedure.
# ==============================================================================
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

TARGET_URL="${TARGET_DATABASE_URL:-${SUPABASE_DATABASE_URL:-}}"
BACKUP_DIR="${BACKUP_DIR:-$SCRIPT_DIR/../../backups}"
mkdir -p "$BACKUP_DIR"

TIMESTAMP=$(date '+%Y%m%d_%H%M%S')
ROLLBACK_DUMP="$BACKUP_DIR/target_pre_migration_${TIMESTAMP}.dump"

log_info "Preparing Rollback Package..."

if [[ -n "$TARGET_URL" ]] && command -v pg_dump >/dev/null 2>&1; then
    if psql "$TARGET_URL" -c "SELECT 1;" >/dev/null 2>&1; then
        log_info "Creating snapshot of current target database: $ROLLBACK_DUMP"
        pg_dump "$TARGET_URL" \
            --format=custom \
            --schema=public \
            --no-owner \
            --no-privileges \
            --file="$ROLLBACK_DUMP" || log_warn "Could not snapshot target database."
    fi
fi

cat << 'EOF'

================================================================================
ROLLBACK INSTRUCTIONS (RENDER ZERO-DOWNTIME SWITCHBACK)
================================================================================

If an unexpected production issue arises after migrating to Supabase:

1. Render Environment Variable Rollback:
   - Navigate to the Render Dashboard -> Services -> richsteve-academy -> Environment.
   - Edit DATABASE_URL:
     Revert the value back to your original Neon connection string:
     postgresql://<neon_user>:<neon_pass>@<neon_host>/<neon_db>?sslmode=require
   - Click "Save Changes".

2. Automatic Restart:
   - Render automatically triggers a zero-downtime rolling restart.
   - The Go server reconnects to the previous database instance.
   - The database-free /healthz liveness probe ensures Render will not prematurely kill
     the service during reconnection.

3. Verify Rollback:
   - Check Render service logs for: "database connection verified"
   - Check public website: https://richsteveschool.com.ng
   - Authenticate as admin and verify: /api/admin/health

================================================================================
EOF
