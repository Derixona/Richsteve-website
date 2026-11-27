#!/usr/bin/env bash
# ==============================================================================
# compare-row-counts.sh
# Compares table row counts between source (Neon) and target (Supabase).
# ==============================================================================
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

SOURCE_URL="${SOURCE_DATABASE_URL:-${DATABASE_URL:-}}"
TARGET_URL="${TARGET_DATABASE_URL:-${SUPABASE_DATABASE_URL:-}}"
validate_db_url "TARGET_DATABASE_URL (or SUPABASE_DATABASE_URL)" "$TARGET_URL"
check_tool "psql"

TABLES=(
    "academic_sessions"
    "account_activation_tokens"
    "admin_credentials"
    "admission_notifications"
    "classes"
    "class_subjects"
    "class_teacher_assignments"
    "fee_structures"
    "feedback"
    "gallery_items"
    "notices"
    "parent_activation_tokens"
    "parent_children"
    "parent_email_outbox"
    "parents"
    "password_reset_tokens"
    "payment_approval_events"
    "payments"
    "promotion_history"
    "result_audit_logs"
    "result_deletions"
    "result_publications"
    "result_remarks"
    "results"
    "schema_migrations"
    "school_royalty"
    "sessions"
    "sms_outbox"
    "student_attendance"
    "students"
    "subjects"
    "teacher_assignments"
    "teacher_attendance"
    "teachers"
    "terms"
)

log_info "Comparing table row counts..."
log_info "Target Database: $(sanitize_url "$TARGET_URL")"

SOURCE_AVAILABLE=true
if [[ -z "$SOURCE_URL" ]] || ! PGCONNECT_TIMEOUT=3 psql "$SOURCE_URL" -c "SELECT 1;" >/dev/null 2>&1; then
    SOURCE_AVAILABLE=false
    log_warn "Source database is unreachable or offline (Neon quota exhausted). Reporting target row counts only."
fi

printf "%-30s | %-15s | %-15s | %-10s\n" "Table Name" "Source Rows" "Target Rows" "Match?"
echo "-------------------------------------------------------------------------------"

for tbl in "${TABLES[@]}"; do
    SRC_COUNT="N/A"
    if [[ "$SOURCE_AVAILABLE" == "true" ]]; then
        SRC_COUNT=$(psql "$SOURCE_URL" -t -A -c "SELECT COUNT(*) FROM public.$tbl;" 2>/dev/null || echo "Error")
    fi
    
    TGT_COUNT=$(psql "$TARGET_URL" -t -A -c "SELECT COUNT(*) FROM public.$tbl;" 2>/dev/null || echo "Missing")
    
    MATCH="-"
    if [[ "$SRC_COUNT" != "N/A" && "$SRC_COUNT" != "Error" && "$TGT_COUNT" != "Missing" ]]; then
        if [[ "$SRC_COUNT" -eq "$TGT_COUNT" ]]; then
            MATCH="YES"
        else
            MATCH="NO"
        fi
    fi
    
    printf "%-30s | %-15s | %-15s | %-10s\n" "$tbl" "$SRC_COUNT" "$TGT_COUNT" "$MATCH"
done
echo "-------------------------------------------------------------------------------"
