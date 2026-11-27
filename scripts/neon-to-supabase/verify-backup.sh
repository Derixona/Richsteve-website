#!/usr/bin/env bash
# ==============================================================================
# verify-backup.sh
# Verifies the structural integrity and contents of a PostgreSQL backup file.
# ==============================================================================
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

BACKUP_FILE="${1:-}"

if [[ -z "$BACKUP_FILE" ]]; then
    log_error "Usage: $0 <path-to-backup-file>"
    exit 1
fi

if [[ ! -f "$BACKUP_FILE" ]]; then
    log_error "Backup file '$BACKUP_FILE' does not exist."
    exit 1
fi

if [[ ! -s "$BACKUP_FILE" ]]; then
    log_error "Backup file '$BACKUP_FILE' is empty (0 bytes)."
    exit 1
fi

log_info "Inspecting backup file: $BACKUP_FILE"
log_info "File size: $(du -h "$BACKUP_FILE" | cut -f1)"

# Check if file is custom archive or plain text
if head -c 5 "$BACKUP_FILE" | grep -q "PGDMP"; then
    check_tool "pg_restore"
    log_info "Detected PostgreSQL custom archive (pg_dump -Fc)."
    
    TOC_OUTPUT=$(mktemp)
    pg_restore --list "$BACKUP_FILE" > "$TOC_OUTPUT"
    
    log_info "Verifying presence of critical application tables in archive..."
    CRITICAL_TABLES=("teachers" "parents" "admin_credentials" "students" "classes" "payments" "schema_migrations")
    for tbl in "${CRITICAL_TABLES[@]}"; do
        if grep -q "TABLE DATA public $tbl " "$TOC_OUTPUT" || grep -q "TABLE public $tbl " "$TOC_OUTPUT"; then
            log_success "Found table entry: $tbl"
        else
            log_warn "Missing expected table entry: $tbl"
        fi
    done
    
    TOTAL_ITEMS=$(wc -l < "$TOC_OUTPUT")
    log_info "Archive Table of Contents contains $TOTAL_ITEMS items."
    rm -f "$TOC_OUTPUT"
else
    log_info "Detected plain text SQL backup file."
    log_info "Verifying critical table statements..."
    CRITICAL_TABLES=("teachers" "parents" "admin_credentials" "students" "classes" "payments")
    for tbl in "${CRITICAL_TABLES[@]}"; do
        if grep -qi "INSERT INTO .*$tbl " "$BACKUP_FILE" || grep -qi "COPY public\.$tbl " "$BACKUP_FILE"; then
            log_success "Found data stream for: $tbl"
        else
            log_warn "Did not find direct data stream for: $tbl"
        fi
    done
fi

log_success "Backup verification completed."
