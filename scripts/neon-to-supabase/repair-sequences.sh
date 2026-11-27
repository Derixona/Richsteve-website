#!/usr/bin/env bash
# ==============================================================================
# repair-sequences.sh
# Safely synchronizes PostgreSQL sequences with table MAX(id) values.
# Requires EXPLICIT user confirmation before executing modifications.
# Correctly handles:
# - Empty tables (sets is_called = false so next value is 1)
# - Non-empty tables (sets is_called = true so next value is MAX + 1)
# - SERIAL and BIGSERIAL identity columns
# ==============================================================================
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

TARGET_URL="${TARGET_DATABASE_URL:-${SUPABASE_DATABASE_URL:-}}"
validate_db_url "TARGET_DATABASE_URL (or SUPABASE_DATABASE_URL)" "$TARGET_URL"
check_tool "psql"

CONFIRM_FLAG="${1:-}"

confirm_action "You are about to REPAIR and SYNCHRONIZE all application sequences in $(sanitize_url "$TARGET_URL")." "$CONFIRM_FLAG"

log_info "Executing Sequence Synchronization..."

psql "$TARGET_URL" -v ON_ERROR_STOP=1 -1 -c "
DO \$\$
DECLARE
    r RECORD;
    v_max BIGINT;
    v_repaired_count INT := 0;
BEGIN
    FOR r IN (
        SELECT 
            s.relname AS seq_name,
            t.relname AS table_name,
            c.attname AS col_name
        FROM pg_class s
        JOIN pg_depend d ON d.objid = s.oid AND d.classid = 'pg_class'::regclass
        JOIN pg_class t ON t.oid = d.refobjid AND d.refclassid = 'pg_class'::regclass
        JOIN pg_attribute c ON c.attrelid = t.oid AND c.attnum = d.refobjsubid
        JOIN pg_namespace n ON n.oid = s.relnamespace
        WHERE s.relkind = 'S' AND n.nspname = 'public'
        ORDER BY t.relname
    ) LOOP
        EXECUTE format('SELECT MAX(%I) FROM %I', r.col_name, r.table_name) INTO v_max;
        
        IF v_max IS NULL THEN
            -- Table is empty: set sequence value to 1 and is_called = false
            -- Next call to nextval() will return exactly 1
            EXECUTE format('SELECT setval(%L, 1, false)', r.seq_name);
            RAISE NOTICE 'Reset empty table sequence: % (nextval will return 1)', r.seq_name;
        ELSE
            -- Table has rows: set sequence to MAX(id) and is_called = true
            -- Next call to nextval() will return MAX(id) + 1
            EXECUTE format('SELECT setval(%L, %s, true)', r.seq_name, v_max);
            RAISE NOTICE 'Synchronized sequence: % -> % (nextval will return %)', r.seq_name, v_max, v_max + 1;
        END IF;
        
        v_repaired_count := v_repaired_count + 1;
    END LOOP;
    
    RAISE NOTICE 'Total sequences successfully synchronized: %', v_repaired_count;
END \$\$;
"

log_success "All application sequences have been synchronized successfully."
