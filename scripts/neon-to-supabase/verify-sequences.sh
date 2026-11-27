#!/usr/bin/env bash
# ==============================================================================
# verify-sequences.sh
# READ-ONLY inspection of PostgreSQL sequences against table MAX(id) values.
# Does NOT modify any sequences. Handles empty tables, SERIAL, and BIGSERIAL.
# ==============================================================================
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/common.sh"

TARGET_URL="${TARGET_DATABASE_URL:-${SUPABASE_DATABASE_URL:-}}"
validate_db_url "TARGET_DATABASE_URL (or SUPABASE_DATABASE_URL)" "$TARGET_URL"
check_tool "psql"

log_info "READ-ONLY Sequence Status Inspection on: $(sanitize_url "$TARGET_URL")"

psql "$TARGET_URL" -c "
WITH seq_info AS (
    SELECT 
        s.relname AS seq_name,
        t.relname AS table_name,
        c.attname AS col_name,
        n.nspname AS schema_name
    FROM pg_class s
    JOIN pg_depend d ON d.objid = s.oid AND d.classid = 'pg_class'::regclass
    JOIN pg_class t ON t.oid = d.refobjid AND d.refclassid = 'pg_class'::regclass
    JOIN pg_attribute c ON c.attrelid = t.oid AND c.attnum = d.refobjsubid
    JOIN pg_namespace n ON n.oid = s.relnamespace
    WHERE s.relkind = 'S'
      AND n.nspname = 'public'
)
SELECT 
    si.seq_name,
    si.table_name || '.' || si.col_name AS linked_column,
    ps.last_value AS seq_last_value,
    ps.is_called AS seq_is_called
FROM seq_info si
JOIN pg_sequences ps ON ps.schemaname = si.schema_name AND ps.sequencename = si.seq_name
ORDER BY si.table_name;
"

echo ""
log_info "Analyzing sequence alignment against table record counts..."

# Run detailed comparative check
psql "$TARGET_URL" -t -A -c "
DO \$\$
DECLARE
    r RECORD;
    v_max BIGINT;
    v_seq_val BIGINT;
    v_is_called BOOLEAN;
    v_status TEXT;
BEGIN
    RAISE NOTICE '%-30s | %-12s | %-12s | %-15s', 'Sequence Name', 'Table MAX', 'Seq Value', 'Status';
    RAISE NOTICE '-------------------------------------------------------------------------------';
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
        EXECUTE format('SELECT last_value, is_called FROM %I', r.seq_name) INTO v_seq_val, v_is_called;
        
        IF v_max IS NULL THEN
            IF v_seq_val = 1 AND NOT v_is_called THEN
                v_status := 'OK (Empty Table)';
            ELSE
                v_status := 'UNALIGNED (Empty)';
            END IF;
        ELSE
            IF v_seq_val >= v_max AND v_is_called THEN
                v_status := 'OK';
            ELSE
                v_status := 'LAGGING (RISK)';
            END IF;
        END IF;

        RAISE NOTICE '%-30s | %-12s | %-12s | %-15s', r.seq_name, COALESCE(v_max::text, 'NULL'), v_seq_val, v_status;
    END LOOP;
END \$\$;
"

echo ""
log_info "Read-only verification complete. To repair unaligned or lagging sequences, run:"
echo "  ./scripts/neon-to-supabase/repair-sequences.sh --confirm"
