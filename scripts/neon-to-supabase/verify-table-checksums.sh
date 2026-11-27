#!/usr/bin/env bash
# ==============================================================================
# verify-table-checksums.sh
# Deterministic data equivalence verification using cryptographic row-hash sums.
# Proves exact equivalence beyond row counts.
# ==============================================================================
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

SOURCE_URL="${SOURCE_DATABASE_URL:-${DATABASE_URL:-}}"
TARGET_URL="${TARGET_DATABASE_URL:-${SUPABASE_DATABASE_URL:-}}"
validate_db_url "SOURCE_DATABASE_URL" "$SOURCE_URL"
validate_db_url "TARGET_DATABASE_URL" "$TARGET_URL"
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

log_info "Comparing deterministic cryptographic table content hashes..."
printf "%-25s | %-32s | %-32s | %-10s\n" "Table Name" "Source Content Hash (MD5)" "Target Content Hash (MD5)" "Equivalence"
echo "-------------------------------------------------------------------------------------------------------------------"

ALL_MATCH=true
for tbl in "${TABLES[@]}"; do
    if [[ "$tbl" == "schema_migrations" ]]; then
        # Exclude applied_at timestamp which naturally differs by migration run time
        QUERY="SELECT COALESCE(md5(string_agg(version || ':' || checksum, ',' ORDER BY version)), 'empty') FROM public.schema_migrations;"
    else
        QUERY="SELECT COALESCE(md5(string_agg(md5(t::text), '' ORDER BY t::text)), 'empty') FROM public.$tbl t;"
    fi

    SRC_HASH=$(psql "$SOURCE_URL" -t -A -c "$QUERY" 2>/dev/null || echo "ERROR")
    TGT_HASH=$(psql "$TARGET_URL" -t -A -c "$QUERY" 2>/dev/null || echo "ERROR")

    STATUS="MATCH"
    if [[ "$SRC_HASH" != "$TGT_HASH" ]]; then
        STATUS="MISMATCH"
        ALL_MATCH=false
    fi

    printf "%-25s | %-32s | %-32s | %-10s\n" "$tbl" "$SRC_HASH" "$TGT_HASH" "$STATUS"
done

echo "-------------------------------------------------------------------------------------------------------------------"
if [[ "$ALL_MATCH" == "true" ]]; then
    log_success "100% Deterministic Data Equivalence Verified Across All Application Tables."
else
    log_error "Data divergence detected between source and destination."
    exit 1
fi
