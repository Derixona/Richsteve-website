-- Migration 040: Payment Lease Fencing, Historical Principal Classification,
-- Fee Structure Soft Archival, and DB-Enforced Refund Lifecycle
-- Richsteve Academy School Management System (Spec v1.7 + Approved Corrections)
--
-- SAFETY & EXECUTION NOTES:
--   1. Migrations 001-039 remain byte-for-byte unmodified.
--   2. Executed inside database.RunMigrations single transaction
--      (pg_advisory_xact_lock(8265104472301), SET LOCAL lock_timeout = '15s').
--   3. Preflight checks abort cleanly without deleting or inventing financial rows.
--   4. All DDL, catalog queries, indexes, triggers, and SECURITY DEFINER functions
--      explicitly schema-qualify objects against pg_catalog.current_schema().
--   5. Database-wide schema privilege hardening (e.g., schema public CREATE
--      revocation) and runtime role grants/RLS policies belong strictly to
--      Checkpoint 4 DBA setup and are NOT executed here.

-- ============================================================================
-- 1. PREFLIGHT VALIDATION (ABORT ON CONFLICTS; NEVER DELETE FINANCIAL ROWS)
-- ============================================================================
DO $$
DECLARE
    v_schema                TEXT := pg_catalog.current_schema();
    v_invalid_fee_count     BIGINT;
    v_has_is_active         BOOLEAN;
    v_dup_fee_count         BIGINT;
    v_dup_payment_scopes    BIGINT;
    v_bad_init_state_count  BIGINT;
BEGIN
    EXECUTE pg_catalog.format($q$
        SELECT COUNT(*)
        FROM %I.fee_structures
        WHERE fee_type IS NULL
           OR pg_catalog.btrim(fee_type) = ''
           OR fee_type !~ '^[A-Za-z0-9](?:[A-Za-z0-9._-]| [A-Za-z0-9._-])*$'
           OR pg_catalog.char_length(fee_type) > 100
    $q$, v_schema) INTO v_invalid_fee_count;

    IF v_invalid_fee_count > 0 THEN
        RAISE EXCEPTION 'Migration 040 preflight failed: % invalid fee_structures.fee_type row(s) found (NULL, blank, non-ASCII, or >100 chars); clean manually before migrating', v_invalid_fee_count;
    END IF;

    SELECT EXISTS (
        SELECT 1
        FROM pg_catalog.pg_attribute a
        JOIN pg_catalog.pg_class rel ON rel.oid = a.attrelid
        JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
        WHERE n.nspname = v_schema
          AND rel.relname = 'fee_structures'
          AND a.attname = 'is_active'
          AND NOT a.attisdropped
    ) INTO v_has_is_active;

    IF v_has_is_active THEN
        EXECUTE pg_catalog.format($q$
            SELECT COUNT(*)
            FROM (
                SELECT 1
                FROM %I.fee_structures
                WHERE is_active = TRUE
                GROUP BY class_id, session_id, term_id, pg_catalog.lower(pg_catalog.btrim(fee_type))
                HAVING COUNT(*) > 1
            ) dup
        $q$, v_schema) INTO v_dup_fee_count;
    ELSE
        EXECUTE pg_catalog.format($q$
            SELECT COUNT(*)
            FROM (
                SELECT 1
                FROM %I.fee_structures
                GROUP BY class_id, session_id, term_id, pg_catalog.lower(pg_catalog.btrim(fee_type))
                HAVING COUNT(*) > 1
            ) dup
        $q$, v_schema) INTO v_dup_fee_count;
    END IF;

    IF v_dup_fee_count > 0 THEN
        RAISE EXCEPTION 'Migration 040 preflight failed: % duplicate normalized active fee_structures scope(s) found; resolve conflicts manually before migrating', v_dup_fee_count;
    END IF;

    EXECUTE pg_catalog.format($q$
        SELECT COUNT(*)
        FROM (
            SELECT 1
            FROM %I.payments
            WHERE init_state IN ('initializing', 'ready', 'init_uncertain', 'manual_review_required')
              AND payment_status IN ('pending', 'abandoned')
              AND academic_session_id IS NOT NULL
              AND term_id IS NOT NULL
            GROUP BY student_id, academic_session_id, term_id, pg_catalog.lower(pg_catalog.btrim(fee_type))
            HAVING COUNT(*) > 1
        ) dup_p
    $q$, v_schema) INTO v_dup_payment_scopes;

    IF v_dup_payment_scopes > 0 THEN
        RAISE EXCEPTION 'Migration 040 preflight failed: % duplicate active payment initialization scope(s) under LOWER(BTRIM(fee_type)); resolve manually before migrating', v_dup_payment_scopes;
    END IF;

    EXECUTE pg_catalog.format($q$
        SELECT COUNT(*)
        FROM %I.payments
        WHERE init_state IS NOT NULL
          AND init_state NOT IN ('initializing', 'ready', 'init_failed', 'init_uncertain', 'superseded', 'manual_review_required')
    $q$, v_schema) INTO v_bad_init_state_count;

    IF v_bad_init_state_count > 0 THEN
        RAISE EXCEPTION 'Migration 040 preflight failed: % payment row(s) contain unrecognized init_state values', v_bad_init_state_count;
    END IF;
END $$;

-- ============================================================================
-- 2. OVERFLOW-SAFE JSONB INTEGER EXTRACTION HELPER
-- ============================================================================
DO $$
DECLARE
    v_schema TEXT := pg_catalog.current_schema();
BEGIN
    EXECUTE pg_catalog.format($fn$
        CREATE OR REPLACE FUNCTION %I.try_extract_nonneg_bigint(obj JSONB, key TEXT)
        RETURNS BIGINT
        LANGUAGE plpgsql
        IMMUTABLE
        SET search_path = pg_catalog
        AS $body$
        DECLARE
            v_elem JSONB;
            v_num  NUMERIC;
        BEGIN
            IF obj IS NULL OR pg_catalog.jsonb_typeof(obj) <> 'object' OR NOT (obj ? key) THEN
                RETURN NULL;
            END IF;
            v_elem := obj -> key;
            IF v_elem IS NULL OR pg_catalog.jsonb_typeof(v_elem) <> 'number' THEN
                RETURN NULL;
            END IF;
            v_num := (v_elem #>> '{}')::NUMERIC;
            IF v_num <> pg_catalog.trunc(v_num) OR v_num < 0 OR v_num > 9223372036854775807 THEN
                RETURN NULL;
            END IF;
            RETURN v_num::BIGINT;
        EXCEPTION
            WHEN OTHERS THEN
                RETURN NULL;
        END;
        $body$;
    $fn$, v_schema);
END $$;

-- ============================================================================
-- 3. FEE STRUCTURES SOFT ARCHIVAL, PARTIAL ACTIVE UNIQUENESS & ASCII CHECK
-- ============================================================================
DO $$
DECLARE
    v_schema             TEXT := pg_catalog.current_schema();
    v_uniq_name          TEXT;
    v_uniq_cols          TEXT[];
    v_uniq_count         INTEGER;
    v_has_partial_idx    BOOLEAN;
    v_ascii_count        INTEGER;
    v_ascii_def          TEXT;
BEGIN
    EXECUTE pg_catalog.format(
        'ALTER TABLE %I.fee_structures ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT TRUE',
        v_schema
    );

    -- Inspect and replace legacy full unique_fee_structure constraint so archived
    -- structures (is_active = FALSE) can coexist with replacement active structures.
    SELECT COUNT(*), MIN(c.conname)
    INTO v_uniq_count, v_uniq_name
    FROM pg_catalog.pg_constraint c
    JOIN pg_catalog.pg_class rel ON rel.oid = c.conrelid
    JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
    WHERE n.nspname = v_schema
      AND rel.relname = 'fee_structures'
      AND c.contype = 'u'
      AND c.conname = 'unique_fee_structure';

    IF v_uniq_count = 1 THEN
        SELECT ARRAY(
            SELECT a.attname::TEXT
            FROM pg_catalog.unnest(c.conkey) WITH ORDINALITY AS k(attnum, ord)
            JOIN pg_catalog.pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum
            ORDER BY k.ord
        )
        INTO v_uniq_cols
        FROM pg_catalog.pg_constraint c
        JOIN pg_catalog.pg_class rel ON rel.oid = c.conrelid
        JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
        WHERE n.nspname = v_schema
          AND rel.relname = 'fee_structures'
          AND c.conname = v_uniq_name;

        IF v_uniq_cols IS DISTINCT FROM ARRAY['class_id', 'session_id', 'term_id', 'fee_type'] THEN
            RAISE EXCEPTION 'Migration 040 failed: unexpected columns (%) on unique_fee_structure', v_uniq_cols;
        END IF;

        EXECUTE pg_catalog.format('ALTER TABLE %I.fee_structures DROP CONSTRAINT %I', v_schema, v_uniq_name);
    END IF;

    EXECUTE pg_catalog.format('DROP INDEX IF EXISTS %I.idx_fee_structures_unique_normalized', v_schema);
    EXECUTE pg_catalog.format($sql$
        CREATE UNIQUE INDEX IF NOT EXISTS idx_fee_structures_active_unique_normalized
            ON %I.fee_structures (class_id, session_id, term_id, pg_catalog.lower(pg_catalog.btrim(fee_type)))
            WHERE is_active = TRUE
    $sql$, v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE INDEX IF NOT EXISTS idx_fee_structures_scope_lookup
            ON %I.fee_structures (class_id, session_id, term_id, pg_catalog.lower(pg_catalog.btrim(fee_type)), is_active)
    $sql$, v_schema);

    SELECT EXISTS (
        SELECT 1
        FROM pg_catalog.pg_indexes
        WHERE schemaname = v_schema
          AND tablename = 'fee_structures'
          AND indexname = 'idx_fee_structures_active_unique_normalized'
          AND indexdef LIKE '%WHERE (is_active = true)%'
    ) INTO v_has_partial_idx;

    IF NOT v_has_partial_idx THEN
        RAISE EXCEPTION 'Migration 040 failed: idx_fee_structures_active_unique_normalized missing or not partial on is_active = TRUE';
    END IF;

    -- Verify/add chk_fee_structures_fee_type_ascii
    SELECT COUNT(*), MIN(pg_catalog.pg_get_constraintdef(c.oid))
    INTO v_ascii_count, v_ascii_def
    FROM pg_catalog.pg_constraint c
    JOIN pg_catalog.pg_class rel ON rel.oid = c.conrelid
    JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
    WHERE n.nspname = v_schema
      AND rel.relname = 'fee_structures'
      AND c.contype = 'c'
      AND c.conname = 'chk_fee_structures_fee_type_ascii';

    IF v_ascii_count = 0 THEN
        EXECUTE pg_catalog.format($sql$
            ALTER TABLE %I.fee_structures
            ADD CONSTRAINT chk_fee_structures_fee_type_ascii
            CHECK (
                fee_type IS NOT NULL
                AND pg_catalog.btrim(fee_type) <> ''
                AND fee_type ~ '^[A-Za-z0-9](?:[A-Za-z0-9._-]| [A-Za-z0-9._-])*$'
                AND pg_catalog.char_length(fee_type) <= 100
            )
        $sql$, v_schema);
    ELSIF v_ascii_count <> 1 OR v_ascii_def IS NULL OR v_ascii_def NOT LIKE '%btrim%' OR v_ascii_def NOT LIKE '%IS NOT NULL%' THEN
        RAISE EXCEPTION 'Migration 040 failed: unexpected chk_fee_structures_fee_type_ascii state (count=%, def=%)', v_ascii_count, v_ascii_def;
    END IF;
END $$;

-- ============================================================================
-- 4. PAYMENTS LEASE FENCING, ALLOCATION COLUMNS & VERIFIED CONSTRAINTS
-- ============================================================================
DO $$
DECLARE
    v_schema            TEXT := pg_catalog.current_schema();
    v_init_chk_count    INTEGER;
    v_init_chk_name     TEXT;
    v_init_chk_def      TEXT;
    v_init_col_type     TEXT;
    v_verify_count      INTEGER;
    v_verify_def        TEXT;
BEGIN
    EXECUTE pg_catalog.format($sql$
        ALTER TABLE %I.payments
            ADD COLUMN IF NOT EXISTS init_lease_token VARCHAR(64),
            ADD COLUMN IF NOT EXISTS allocated_principal_kobo BIGINT NOT NULL DEFAULT 0,
            ADD COLUMN IF NOT EXISTS excess_amount_kobo BIGINT NOT NULL DEFAULT 0,
            ADD COLUMN IF NOT EXISTS principal_allocation_status VARCHAR(40) NOT NULL DEFAULT 'unallocated',
            ADD COLUMN IF NOT EXISTS manual_review_reason TEXT
    $sql$, v_schema);

    -- Inspect exact existing init_state CHECK constraint in target schema
    SELECT COUNT(*), MIN(c.conname), MIN(pg_catalog.pg_get_constraintdef(c.oid))
    INTO v_init_chk_count, v_init_chk_name, v_init_chk_def
    FROM pg_catalog.pg_constraint c
    JOIN pg_catalog.pg_class rel ON rel.oid = c.conrelid
    JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
    JOIN pg_catalog.pg_attribute a ON a.attrelid = rel.oid AND a.attnum = ANY(c.conkey)
    WHERE n.nspname = v_schema
      AND rel.relname = 'payments'
      AND c.contype = 'c'
      AND pg_catalog.array_length(c.conkey, 1) = 1
      AND a.attname = 'init_state';

    IF v_init_chk_count <> 1 OR v_init_chk_name IS NULL OR v_init_chk_def IS NULL
       OR v_init_chk_def NOT LIKE '%initializing%' OR v_init_chk_def NOT LIKE '%ready%' THEN
        RAISE EXCEPTION 'Migration 040 failed: expected exactly 1 valid init_state CHECK constraint on %.payments (found count=%, name=%, def=%)',
            v_schema, v_init_chk_count, v_init_chk_name, v_init_chk_def;
    END IF;

    EXECUTE pg_catalog.format('ALTER TABLE %I.payments DROP CONSTRAINT %I', v_schema, v_init_chk_name);
    -- Drop Migration 039 partial index referencing init_state before widening column type (rebuilt in Section 6)
    EXECUTE pg_catalog.format('DROP INDEX IF EXISTS %I.idx_payments_active_init_scope', v_schema);

    SELECT pg_catalog.format_type(a.atttypid, a.atttypmod)
    INTO v_init_col_type
    FROM pg_catalog.pg_attribute a
    JOIN pg_catalog.pg_class rel ON rel.oid = a.attrelid
    JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
    WHERE n.nspname = v_schema
      AND rel.relname = 'payments'
      AND a.attname = 'init_state'
      AND NOT a.attisdropped;

    IF v_init_col_type IS NULL THEN
        RAISE EXCEPTION 'Migration 040 failed: payments.init_state column not found in schema %', v_schema;
    END IF;

    IF v_init_col_type <> 'character varying(30)' THEN
        EXECUTE pg_catalog.format('ALTER TABLE %I.payments ALTER COLUMN init_state TYPE VARCHAR(30)', v_schema);
    END IF;

    SELECT pg_catalog.format_type(a.atttypid, a.atttypmod)
    INTO v_init_col_type
    FROM pg_catalog.pg_attribute a
    JOIN pg_catalog.pg_class rel ON rel.oid = a.attrelid
    JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
    WHERE n.nspname = v_schema
      AND rel.relname = 'payments'
      AND a.attname = 'init_state'
      AND NOT a.attisdropped;

    IF v_init_col_type IS DISTINCT FROM 'character varying(30)' THEN
        RAISE EXCEPTION 'Migration 040 failed: payments.init_state type verification failed (got=%)', v_init_col_type;
    END IF;

    EXECUTE pg_catalog.format($sql$
        ALTER TABLE %I.payments
        ADD CONSTRAINT chk_payments_init_state
        CHECK (init_state IS NULL OR init_state IN (
            'initializing', 'ready', 'init_failed', 'init_uncertain', 'superseded', 'manual_review_required'
        ))
    $sql$, v_schema);

    SELECT COUNT(*), MIN(pg_catalog.pg_get_constraintdef(c.oid))
    INTO v_verify_count, v_verify_def
    FROM pg_catalog.pg_constraint c
    JOIN pg_catalog.pg_class rel ON rel.oid = c.conrelid
    JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
    WHERE n.nspname = v_schema
      AND rel.relname = 'payments'
      AND c.contype = 'c'
      AND c.conname = 'chk_payments_init_state';

    IF v_verify_count <> 1 OR v_verify_def IS NULL OR v_verify_def NOT LIKE '%manual_review_required%' OR v_verify_def NOT LIKE '%IS NULL%' THEN
        RAISE EXCEPTION 'Migration 040 failed: chk_payments_init_state verification failed (count=%, def=%)', v_verify_count, v_verify_def;
    END IF;

    IF NOT EXISTS (
        SELECT 1
        FROM pg_catalog.pg_constraint c
        JOIN pg_catalog.pg_class rel ON rel.oid = c.conrelid
        JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
        WHERE c.conname = 'chk_payments_alloc_non_negative'
          AND rel.relname = 'payments'
          AND n.nspname = v_schema
          AND c.contype = 'c'
    ) THEN
        EXECUTE pg_catalog.format($sql$
            ALTER TABLE %I.payments
            ADD CONSTRAINT chk_payments_alloc_non_negative
            CHECK (allocated_principal_kobo >= 0 AND excess_amount_kobo >= 0)
        $sql$, v_schema);
    END IF;

    IF NOT EXISTS (
        SELECT 1
        FROM pg_catalog.pg_constraint c
        JOIN pg_catalog.pg_class rel ON rel.oid = c.conrelid
        JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
        WHERE c.conname = 'chk_payments_alloc_status'
          AND rel.relname = 'payments'
          AND n.nspname = v_schema
          AND c.contype = 'c'
    ) THEN
        EXECUTE pg_catalog.format($sql$
            ALTER TABLE %I.payments
            ADD CONSTRAINT chk_payments_alloc_status
            CHECK (principal_allocation_status IN (
                'unallocated',
                'verified_awaiting_approval',
                'reconstructed_awaiting_approval',
                'allocated_verified',
                'reconstructed_verified',
                'manual_reconciliation_required',
                'rejected_no_allocation'
            ))
        $sql$, v_schema);
    END IF;
END $$;

-- ============================================================================
-- 5. EXHAUSTIVE CATEGORY A / B / C BACKFILL (STRICTLY WHERE 'unallocated')
-- ============================================================================
-- Preserves amount_paid untouched; sets excess_amount_kobo = 0 for all historical
-- rows; never fabricates principal/charges breakdown on Category C rows.
DO $$
DECLARE
    v_schema            TEXT := pg_catalog.current_schema();
    v_unallocated_count BIGINT;
BEGIN
    EXECUTE pg_catalog.format($sql$
        WITH candidate AS (
            SELECT
                p.id,
                p.approval_status,
                p.config_version,
                p.principal_kobo,
                p.total_charges_kobo,
                p.gross_amount_kobo,
                pg_catalog.round(p.amount_paid * 100)::NUMERIC AS paid_kobo_num,
                p.calculation_snapshot,
                %I.try_extract_nonneg_bigint(p.calculation_snapshot, 'principal_kobo') AS snap_principal_kobo,
                %I.try_extract_nonneg_bigint(p.calculation_snapshot, 'total_charges_kobo') AS snap_charges_kobo,
                %I.try_extract_nonneg_bigint(p.calculation_snapshot, 'gross_payable_kobo') AS snap_gross_kobo,
                ps.id AS settlement_id,
                ps.main_account_share_kobo AS ps_main_kobo,
                ps.subaccount_share_kobo AS ps_sub_kobo
            FROM %I.payments p
            LEFT JOIN %I.payment_settlements ps ON ps.payment_id = p.id
            WHERE p.payment_status = 'success'
              AND p.principal_allocation_status = 'unallocated'
        ),
        classified AS (
            SELECT
                id,
                approval_status,
                principal_kobo,
                total_charges_kobo,
                gross_amount_kobo,
                snap_principal_kobo,
                snap_charges_kobo,
                snap_gross_kobo,
                CASE
                    WHEN approval_status = 'rejected' THEN 'REJECTED'
                    WHEN approval_status IS NULL OR approval_status NOT IN ('approved', 'pending') THEN 'C_BAD_APPROVAL'
                    WHEN config_version IS NOT NULL
                     AND config_version <> 'legacy'
                     AND principal_kobo IS NOT NULL AND principal_kobo > 0
                     AND total_charges_kobo IS NOT NULL AND total_charges_kobo >= 0
                     AND gross_amount_kobo IS NOT NULL
                     AND principal_kobo::NUMERIC + total_charges_kobo::NUMERIC = gross_amount_kobo::NUMERIC
                     AND gross_amount_kobo::NUMERIC = paid_kobo_num
                     AND (
                         calculation_snapshot IS NULL OR (
                             snap_principal_kobo = principal_kobo
                             AND snap_charges_kobo = total_charges_kobo
                             AND snap_gross_kobo = gross_amount_kobo
                         )
                     )
                     AND (
                         settlement_id IS NULL OR (
                             ps_main_kobo = principal_kobo AND ps_sub_kobo = total_charges_kobo
                         )
                     )
                    THEN 'A'
                    WHEN calculation_snapshot IS NOT NULL
                     AND pg_catalog.jsonb_typeof(calculation_snapshot) = 'object'
                     AND snap_principal_kobo IS NOT NULL AND snap_principal_kobo > 0
                     AND snap_charges_kobo IS NOT NULL AND snap_charges_kobo >= 0
                     AND snap_gross_kobo IS NOT NULL AND snap_gross_kobo > 0
                     AND snap_principal_kobo::NUMERIC + snap_charges_kobo::NUMERIC = snap_gross_kobo::NUMERIC
                     AND snap_gross_kobo::NUMERIC = paid_kobo_num
                     AND (
                         settlement_id IS NULL OR (
                             ps_main_kobo = snap_principal_kobo AND ps_sub_kobo = snap_charges_kobo
                         )
                     )
                    THEN 'B'
                    ELSE 'C_LEGACY'
                END AS category
            FROM candidate
        )
        UPDATE %I.payments p
        SET
            principal_kobo = CASE
                WHEN c.category = 'B' THEN c.snap_principal_kobo
                ELSE p.principal_kobo
            END,
            total_charges_kobo = CASE
                WHEN c.category = 'B' THEN c.snap_charges_kobo
                ELSE p.total_charges_kobo
            END,
            gross_amount_kobo = CASE
                WHEN c.category = 'B' THEN c.snap_gross_kobo
                ELSE p.gross_amount_kobo
            END,
            allocated_principal_kobo = CASE
                WHEN c.category = 'A' AND c.approval_status = 'approved' THEN c.principal_kobo
                WHEN c.category = 'B' AND c.approval_status = 'approved' THEN c.snap_principal_kobo
                ELSE 0
            END,
            excess_amount_kobo = 0,
            principal_allocation_status = CASE
                WHEN c.category = 'REJECTED' THEN 'rejected_no_allocation'
                WHEN c.category = 'A' AND c.approval_status = 'approved' THEN 'allocated_verified'
                WHEN c.category = 'A' AND c.approval_status = 'pending' THEN 'verified_awaiting_approval'
                WHEN c.category = 'B' AND c.approval_status = 'approved' THEN 'reconstructed_verified'
                WHEN c.category = 'B' AND c.approval_status = 'pending' THEN 'reconstructed_awaiting_approval'
                ELSE 'manual_reconciliation_required'
            END,
            manual_review_reason = CASE
                WHEN c.category = 'C_BAD_APPROVAL' THEN 'inconsistent_approval_metadata'
                WHEN c.category = 'C_LEGACY' THEN 'legacy_gross_without_principal_breakdown'
                ELSE p.manual_review_reason
            END
        FROM classified c
        WHERE p.id = c.id
          AND p.principal_allocation_status = 'unallocated'
    $sql$, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema);

    EXECUTE pg_catalog.format($q$
        SELECT COUNT(*)
        FROM %I.payments
        WHERE payment_status = 'success'
          AND principal_allocation_status = 'unallocated'
    $q$, v_schema) INTO v_unallocated_count;

    IF v_unallocated_count > 0 THEN
        RAISE EXCEPTION 'Migration 040 backfill invariant violated: % successful payment(s) remain unallocated', v_unallocated_count;
    END IF;
END $$;

-- ============================================================================
-- 6. ATOMIC REPLACEMENT OF MIGRATION 039 SCOPE INDEXES (SCHEMA-QUALIFIED)
-- ============================================================================
DO $$
DECLARE
    v_schema      TEXT := pg_catalog.current_schema();
    v_active_def  TEXT;
    v_scope_def   TEXT;
BEGIN
    EXECUTE pg_catalog.format('DROP INDEX IF EXISTS %I.idx_payments_active_init_scope', v_schema);
    EXECUTE pg_catalog.format('DROP INDEX IF EXISTS %I.idx_payments_scope_init_state', v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE UNIQUE INDEX idx_payments_active_init_scope
            ON %I.payments (student_id, academic_session_id, term_id, pg_catalog.lower(pg_catalog.btrim(fee_type)))
            WHERE init_state IN ('initializing', 'ready', 'init_uncertain', 'manual_review_required')
              AND payment_status IN ('pending', 'abandoned')
              AND academic_session_id IS NOT NULL
              AND term_id IS NOT NULL
    $sql$, v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE INDEX idx_payments_scope_init_state
            ON %I.payments (student_id, academic_session_id, term_id, pg_catalog.lower(pg_catalog.btrim(fee_type)), id DESC)
    $sql$, v_schema);

    SELECT indexdef INTO v_active_def
    FROM pg_catalog.pg_indexes
    WHERE schemaname = v_schema
      AND tablename = 'payments'
      AND indexname = 'idx_payments_active_init_scope';

    SELECT indexdef INTO v_scope_def
    FROM pg_catalog.pg_indexes
    WHERE schemaname = v_schema
      AND tablename = 'payments'
      AND indexname = 'idx_payments_scope_init_state';

    IF v_active_def IS NULL OR v_active_def NOT LIKE '%manual_review_required%' OR v_active_def NOT LIKE '%btrim%'
       OR v_scope_def IS NULL OR v_scope_def NOT LIKE '%btrim%' THEN
        RAISE EXCEPTION 'Migration 040 failed: scope index verification failed (active=%, scope=%)', v_active_def, v_scope_def;
    END IF;
END $$;

-- ============================================================================
-- 7. SAFE PAYMENT_SETTLEMENTS CHECK CONSTRAINT REPLACEMENT (PRESERVE 038)
-- ============================================================================
DO $$
DECLARE
    v_schema         TEXT := pg_catalog.current_schema();
    v_match_count    INTEGER;
    v_conname        TEXT;
    v_existing_def   TEXT;
    v_verified_count INTEGER;
    v_verified_def   TEXT;
BEGIN
    SELECT COUNT(*), MIN(c.conname), MIN(pg_catalog.pg_get_constraintdef(c.oid))
    INTO v_match_count, v_conname, v_existing_def
    FROM pg_catalog.pg_constraint c
    JOIN pg_catalog.pg_class rel ON rel.oid = c.conrelid
    JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
    JOIN pg_catalog.pg_attribute a ON a.attrelid = rel.oid AND a.attnum = ANY(c.conkey)
    WHERE n.nspname = v_schema
      AND rel.relname = 'payment_settlements'
      AND c.contype = 'c'
      AND pg_catalog.array_length(c.conkey, 1) = 1
      AND a.attname = 'settlement_status';

    IF v_match_count <> 1 OR v_conname IS NULL OR v_existing_def IS NULL
       OR v_existing_def NOT LIKE '%pending%' OR v_existing_def NOT LIKE '%settled%' THEN
        RAISE EXCEPTION 'Migration 040 failed: expected exactly 1 valid CHECK constraint on %.payment_settlements.settlement_status (count=%, name=%, def=%)',
            v_schema, v_match_count, v_conname, v_existing_def;
    END IF;

    EXECUTE pg_catalog.format('ALTER TABLE %I.payment_settlements DROP CONSTRAINT %I', v_schema, v_conname);
    EXECUTE pg_catalog.format($sql$
        ALTER TABLE %I.payment_settlements
        ADD CONSTRAINT chk_payment_settlements_status
        CHECK (settlement_status IN (
            'pending', 'processing', 'settled', 'failed', 'refunded', 'partially_refunded', 'disputed'
        ))
    $sql$, v_schema);

    SELECT COUNT(*), MIN(pg_catalog.pg_get_constraintdef(c.oid))
    INTO v_verified_count, v_verified_def
    FROM pg_catalog.pg_constraint c
    JOIN pg_catalog.pg_class rel ON rel.oid = c.conrelid
    JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
    WHERE n.nspname = v_schema
      AND rel.relname = 'payment_settlements'
      AND c.contype = 'c'
      AND c.conname = 'chk_payment_settlements_status';

    IF v_verified_count <> 1 OR v_verified_def IS NULL OR v_verified_def NOT LIKE '%partially_refunded%' THEN
        RAISE EXCEPTION 'Migration 040 failed: chk_payment_settlements_status verification failed (count=%, def=%)', v_verified_count, v_verified_def;
    END IF;
END $$;

-- ============================================================================
-- 8. REFUND CASES & APPEND-ONLY REFUND EVENTS TABLES (SCHEMA-QUALIFIED)
-- ============================================================================
DO $$
DECLARE
    v_schema TEXT := pg_catalog.current_schema();
BEGIN
    EXECUTE pg_catalog.format($sql$
        CREATE TABLE IF NOT EXISTS %I.payment_refund_cases (
            id                          BIGSERIAL    PRIMARY KEY,
            payment_id                  BIGINT       NOT NULL REFERENCES %I.payments(id) ON DELETE RESTRICT,
            case_sequence               INTEGER      NOT NULL CHECK (case_sequence > 0),
            payment_reference           VARCHAR(100) NOT NULL,
            case_type                   VARCHAR(30)  NOT NULL CHECK (case_type IN (
                                            'duplicate_payment',
                                            'excess_overpayment',
                                            'rejected_settled_payment',
                                            'provider_dispute'
                                        )),
            status                      VARCHAR(30)  NOT NULL CHECK (status IN (
                                            'excess_identified',
                                            'manual_review_required',
                                            'refund_requested',
                                            'refund_processing',
                                            'disputed',
                                            'refund_confirmed',
                                            'refund_partially_confirmed',
                                            'resolved_no_refund'
                                        )),
            split_classification        VARCHAR(30)  NOT NULL CHECK (split_classification IN (
                                            'verified_split',
                                            'unclassified_legacy'
                                        )),
            refund_amount_kobo          BIGINT       NOT NULL CHECK (refund_amount_kobo > 0),
            cumulative_refunded_kobo    BIGINT       NOT NULL DEFAULT 0 CHECK (
                                            cumulative_refunded_kobo >= 0
                                            AND cumulative_refunded_kobo <= refund_amount_kobo
                                        ),
            principal_refund_kobo       BIGINT,
            charges_refund_kobo         BIGINT,
            unclassified_refund_kobo    BIGINT,
            provider_refund_ref         VARCHAR(120),
            provider_dispute_ref        VARCHAR(120),
            dispute_verification_source VARCHAR(40),
            dispute_verified_at         TIMESTAMPTZ,
            dispute_payload_hash        CHAR(64),
            reason                      TEXT         NOT NULL DEFAULT '',
            created_by                  VARCHAR(128) NOT NULL CHECK (pg_catalog.btrim(created_by) <> ''),
            updated_by                  VARCHAR(128) NOT NULL DEFAULT '',
            created_at                  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
            updated_at                  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
            CONSTRAINT chk_payment_refund_cases_split_math CHECK (
                (
                    split_classification = 'verified_split'
                    AND principal_refund_kobo IS NOT NULL AND principal_refund_kobo >= 0
                    AND charges_refund_kobo IS NOT NULL AND charges_refund_kobo >= 0
                    AND unclassified_refund_kobo IS NULL
                    AND principal_refund_kobo::NUMERIC + charges_refund_kobo::NUMERIC = refund_amount_kobo::NUMERIC
                )
                OR (
                    split_classification = 'unclassified_legacy'
                    AND principal_refund_kobo IS NULL
                    AND charges_refund_kobo IS NULL
                    AND unclassified_refund_kobo IS NOT NULL
                    AND unclassified_refund_kobo = refund_amount_kobo
                )
            ),
            CONSTRAINT chk_payment_refund_cases_dispute_evidence CHECK (
                (
                    case_type <> 'provider_dispute'
                    AND status <> 'disputed'
                    AND provider_dispute_ref IS NULL
                    AND dispute_verification_source IS NULL
                    AND dispute_verified_at IS NULL
                    AND dispute_payload_hash IS NULL
                )
                OR (
                    provider_dispute_ref IS NOT NULL
                    AND pg_catalog.btrim(provider_dispute_ref) <> ''
                    AND dispute_verification_source IS NOT NULL
                    AND dispute_verification_source IN ('paystack_dispute_webhook', 'paystack_dispute_fetch')
                    AND dispute_verified_at IS NOT NULL
                    AND dispute_payload_hash IS NOT NULL
                    AND dispute_payload_hash ~ '^[0-9a-f]{64}$'
                )
            )
        )
    $sql$, v_schema, v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_refund_cases_active_payment
            ON %I.payment_refund_cases (payment_id)
            WHERE status NOT IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund')
    $sql$, v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_refund_cases_payment_seq
            ON %I.payment_refund_cases (payment_id, case_sequence)
    $sql$, v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE INDEX IF NOT EXISTS idx_payment_refund_cases_status
            ON %I.payment_refund_cases (status, updated_at DESC)
    $sql$, v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE TABLE IF NOT EXISTS %I.payment_refund_events (
            id                        BIGSERIAL    PRIMARY KEY,
            refund_case_id            BIGINT       NOT NULL REFERENCES %I.payment_refund_cases(id) ON DELETE RESTRICT,
            event_type                VARCHAR(40)  NOT NULL CHECK (event_type IN (
                                          'case_created',
                                          'case_status_changed',
                                          'duplicate_replayed',
                                          'dispute_updated',
                                          'rejected_transition',
                                          'tranche_submitted',
                                          'tranche_retried',
                                          'tranche_confirmed',
                                          'tranche_failed'
                                      )),
            previous_status           VARCHAR(30)  CHECK (previous_status IS NULL OR previous_status IN (
                                          'excess_identified', 'manual_review_required', 'refund_requested',
                                          'refund_processing', 'disputed', 'refund_confirmed',
                                          'refund_partially_confirmed', 'resolved_no_refund'
                                      )),
            new_status                VARCHAR(30)  NOT NULL CHECK (new_status IN (
                                          'excess_identified', 'manual_review_required', 'refund_requested',
                                          'refund_processing', 'disputed', 'refund_confirmed',
                                          'refund_partially_confirmed', 'resolved_no_refund'
                                      )),
            tranche_key               VARCHAR(80),
            tranche_amount_kobo       BIGINT       CHECK (tranche_amount_kobo IS NULL OR tranche_amount_kobo > 0),
            retry_attempt             INTEGER      CHECK (retry_attempt IS NULL OR retry_attempt > 0),
            provider_refund_ref       VARCHAR(120),
            provider_refund_id        BIGINT       CHECK (provider_refund_id IS NULL OR provider_refund_id > 0),
            provider_status           VARCHAR(30),
            verified_amount_kobo      BIGINT       CHECK (verified_amount_kobo IS NULL OR verified_amount_kobo > 0),
            verified_currency         VARCHAR(10),
            provider_verified_at      TIMESTAMPTZ,
            verification_source       VARCHAR(40),
            provider_payload_hash     CHAR(64),
            operation_idempotency_key VARCHAR(128),
            event_idempotency_key     VARCHAR(128),
            actor                     VARCHAR(128) NOT NULL CHECK (pg_catalog.btrim(actor) <> ''),
            actor_role                VARCHAR(30)  NOT NULL DEFAULT 'system',
            note                      TEXT         NOT NULL DEFAULT '',
            metadata                  JSONB        NOT NULL DEFAULT '{}'::jsonb,
            created_at                TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
            CONSTRAINT chk_refund_events_status_pairing CHECK (
                (event_type = 'case_created' AND previous_status IS NULL)
                OR (event_type = 'case_status_changed' AND previous_status IS NOT NULL AND previous_status <> new_status)
                OR (event_type = 'rejected_transition' AND previous_status IS NOT NULL)
                OR (
                    event_type IN (
                        'duplicate_replayed', 'dispute_updated',
                        'tranche_submitted', 'tranche_retried', 'tranche_confirmed', 'tranche_failed'
                    )
                    AND previous_status IS NOT NULL
                    AND previous_status = new_status
                )
            ),
            CONSTRAINT chk_refund_events_tranche_fields CHECK (
                (
                    event_type IN ('tranche_submitted', 'tranche_retried', 'tranche_confirmed', 'tranche_failed')
                    AND tranche_key IS NOT NULL AND pg_catalog.btrim(tranche_key) <> ''
                    AND tranche_amount_kobo IS NOT NULL AND tranche_amount_kobo > 0
                    AND operation_idempotency_key IS NOT NULL AND pg_catalog.btrim(operation_idempotency_key) <> ''
                    AND event_idempotency_key IS NOT NULL AND pg_catalog.btrim(event_idempotency_key) <> ''
                    AND (
                        (event_type = 'tranche_retried' AND retry_attempt IS NOT NULL)
                        OR (event_type <> 'tranche_retried' AND retry_attempt IS NULL)
                    )
                )
                OR (
                    event_type NOT IN ('tranche_submitted', 'tranche_retried', 'tranche_confirmed', 'tranche_failed')
                    AND tranche_key IS NULL
                    AND tranche_amount_kobo IS NULL
                    AND retry_attempt IS NULL
                    AND operation_idempotency_key IS NULL
                    AND provider_refund_ref IS NULL
                    AND provider_refund_id IS NULL
                    AND provider_status IS NULL
                    AND verified_amount_kobo IS NULL
                    AND verified_currency IS NULL
                    AND provider_verified_at IS NULL
                    AND verification_source IS NULL
                    AND provider_payload_hash IS NULL
                )
            ),
            CONSTRAINT chk_refund_events_confirmed_evidence CHECK (
                event_type <> 'tranche_confirmed'
                OR (
                    provider_refund_ref IS NOT NULL AND pg_catalog.btrim(provider_refund_ref) <> ''
                    AND provider_refund_id IS NOT NULL AND provider_refund_id > 0
                    AND provider_status IS NOT NULL AND provider_status = 'processed'
                    AND verified_amount_kobo IS NOT NULL AND verified_amount_kobo = tranche_amount_kobo
                    AND verified_currency IS NOT NULL AND pg_catalog.upper(pg_catalog.btrim(verified_currency)) = 'NGN'
                    AND provider_verified_at IS NOT NULL
                    AND verification_source IS NOT NULL AND verification_source IN ('paystack_refund_fetch', 'paystack_refund_list')
                    AND provider_payload_hash IS NOT NULL
                    AND provider_payload_hash ~ '^[0-9a-f]{64}$'
                )
            )
        )
    $sql$, v_schema, v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE INDEX IF NOT EXISTS idx_payment_refund_events_case
            ON %I.payment_refund_events (refund_case_id, id ASC)
    $sql$, v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_events_op_submitted_unique
            ON %I.payment_refund_events (refund_case_id, operation_idempotency_key)
            WHERE event_type = 'tranche_submitted' AND operation_idempotency_key IS NOT NULL
    $sql$, v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_events_op_retry_attempt
            ON %I.payment_refund_events (refund_case_id, operation_idempotency_key, retry_attempt)
            WHERE event_type = 'tranche_retried' AND operation_idempotency_key IS NOT NULL
    $sql$, v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_events_op_terminal_outcome
            ON %I.payment_refund_events (refund_case_id, operation_idempotency_key)
            WHERE event_type IN ('tranche_confirmed', 'tranche_failed') AND operation_idempotency_key IS NOT NULL
    $sql$, v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_events_event_idem
            ON %I.payment_refund_events (refund_case_id, event_idempotency_key)
            WHERE event_idempotency_key IS NOT NULL AND pg_catalog.btrim(event_idempotency_key) <> ''
    $sql$, v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_events_confirmed_provider_ref
            ON %I.payment_refund_events (provider_refund_ref)
            WHERE event_type = 'tranche_confirmed' AND provider_refund_ref IS NOT NULL
    $sql$, v_schema);

    EXECUTE pg_catalog.format($sql$
        CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_events_confirmed_tranche_key
            ON %I.payment_refund_events (refund_case_id, tranche_key)
            WHERE event_type = 'tranche_confirmed' AND tranche_key IS NOT NULL
    $sql$, v_schema);
END $$;

-- ============================================================================
-- 9. VERIFIED GROSS HELPER, TRIGGERS & SECURITY DEFINER API FUNCTIONS
-- ============================================================================
DO $$
DECLARE
    v_schema TEXT := pg_catalog.current_schema();
BEGIN
    -- 9.0 Authoritative verified refundable gross helper (zero ROUND(amount_paid*100) fallback)
    -- Returns NULL if the payment lacks verified snapshot/gross integrity or remains Category C.
    EXECUTE pg_catalog.format($fn$
        CREATE OR REPLACE FUNCTION %I.fn_verified_refundable_gross_kobo(p_payment_id BIGINT)
        RETURNS BIGINT
        LANGUAGE plpgsql
        STABLE
        SET search_path = pg_catalog
        AS $body$
        DECLARE
            v_alloc_status   VARCHAR(40);
            v_config_ver     VARCHAR(50);
            v_principal_kobo BIGINT;
            v_charges_kobo   BIGINT;
            v_gross_kobo     BIGINT;
            v_amount_paid    NUMERIC(12, 2);
            v_snapshot       JSONB;
            v_snap_principal BIGINT;
            v_snap_charges   BIGINT;
            v_snap_gross     BIGINT;
            v_ps_id          BIGINT;
            v_ps_main        BIGINT;
            v_ps_sub         BIGINT;
        BEGIN
            SELECT
                p.principal_allocation_status,
                p.config_version,
                p.principal_kobo,
                p.total_charges_kobo,
                p.gross_amount_kobo,
                p.amount_paid,
                p.calculation_snapshot,
                ps.id,
                ps.main_account_share_kobo,
                ps.subaccount_share_kobo
            INTO
                v_alloc_status,
                v_config_ver,
                v_principal_kobo,
                v_charges_kobo,
                v_gross_kobo,
                v_amount_paid,
                v_snapshot,
                v_ps_id,
                v_ps_main,
                v_ps_sub
            FROM %I.payments p
            LEFT JOIN %I.payment_settlements ps ON ps.payment_id = p.id
            WHERE p.id = p_payment_id;

            IF NOT FOUND THEN
                RETURN NULL;
            END IF;

            IF v_alloc_status IS NULL OR v_alloc_status IN ('unallocated', 'manual_reconciliation_required') THEN
                RETURN NULL;
            END IF;

            IF v_gross_kobo IS NULL OR v_gross_kobo <= 0
               OR v_principal_kobo IS NULL OR v_principal_kobo <= 0
               OR v_charges_kobo IS NULL OR v_charges_kobo < 0 THEN
                RETURN NULL;
            END IF;

            IF v_principal_kobo::NUMERIC + v_charges_kobo::NUMERIC <> v_gross_kobo::NUMERIC THEN
                RETURN NULL;
            END IF;

            IF v_amount_paid IS NULL OR v_gross_kobo::NUMERIC <> pg_catalog.round(v_amount_paid * 100)::NUMERIC THEN
                RETURN NULL;
            END IF;

            IF v_snapshot IS NOT NULL THEN
                v_snap_principal := %I.try_extract_nonneg_bigint(v_snapshot, 'principal_kobo');
                v_snap_charges   := %I.try_extract_nonneg_bigint(v_snapshot, 'total_charges_kobo');
                v_snap_gross     := %I.try_extract_nonneg_bigint(v_snapshot, 'gross_payable_kobo');
                IF v_snap_principal IS NULL OR v_snap_charges IS NULL OR v_snap_gross IS NULL
                   OR v_snap_principal <> v_principal_kobo
                   OR v_snap_charges <> v_charges_kobo
                   OR v_snap_gross <> v_gross_kobo THEN
                    RETURN NULL;
                END IF;
            ELSIF v_config_ver IS NULL OR v_config_ver = 'legacy' THEN
                RETURN NULL;
            END IF;

            IF v_ps_id IS NOT NULL THEN
                IF v_ps_main IS NULL OR v_ps_sub IS NULL
                   OR v_ps_main <> v_principal_kobo
                   OR v_ps_sub <> v_charges_kobo THEN
                    RETURN NULL;
                END IF;
            END IF;

            RETURN v_gross_kobo;
        END;
        $body$;
    $fn$, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema);

    -- 9.1 Append-only immutability trigger on payment_refund_events
    EXECUTE pg_catalog.format($fn$
        CREATE OR REPLACE FUNCTION %I.payment_refund_events_immutable()
        RETURNS TRIGGER
        LANGUAGE plpgsql
        SET search_path = pg_catalog
        AS $body$
        BEGIN
            RAISE EXCEPTION 'payment_refund_events is append-only';
        END;
        $body$;
    $fn$, v_schema);

    EXECUTE pg_catalog.format('DROP TRIGGER IF EXISTS trg_payment_refund_events_immutable ON %I.payment_refund_events', v_schema);
    EXECUTE pg_catalog.format($trg$
        CREATE TRIGGER trg_payment_refund_events_immutable
            BEFORE UPDATE OR DELETE ON %I.payment_refund_events
            FOR EACH ROW
            EXECUTE FUNCTION %I.payment_refund_events_immutable()
    $trg$, v_schema, v_schema);

    -- 9.2 Refund-case protection trigger (initial status, immutability, transition matrix, terminal invariants)
    EXECUTE pg_catalog.format($fn$
        CREATE OR REPLACE FUNCTION %I.trg_payment_refund_cases_protect()
        RETURNS TRIGGER
        LANGUAGE plpgsql
        SET search_path = pg_catalog
        AS $body$
        DECLARE
            v_confirmed_sum        BIGINT;
            v_has_confirmed        BOOLEAN;
            v_has_open_submitted   BOOLEAN;
            v_allowed_transition   BOOLEAN := FALSE;
            v_verified_gross       BIGINT;
        BEGIN
            IF TG_OP = 'INSERT' THEN
                IF NEW.cumulative_refunded_kobo <> 0 THEN
                    RAISE EXCEPTION 'payment_refund_cases must be created with cumulative_refunded_kobo = 0';
                END IF;

                v_verified_gross := %I.fn_verified_refundable_gross_kobo(NEW.payment_id);
                IF v_verified_gross IS NULL THEN
                    IF NEW.split_classification IS DISTINCT FROM 'unclassified_legacy' THEN
                        RAISE EXCEPTION 'Unclassified payment %% requires split_classification = unclassified_legacy', NEW.payment_id;
                    END IF;
                    IF NOT (NEW.status = 'manual_review_required' OR (NEW.case_type = 'provider_dispute' AND NEW.status = 'disputed')) THEN
                        RAISE EXCEPTION 'Unclassified payment %% only permits manual_review_required or authenticated provider_dispute creation (got case_type=%%, status=%%)',
                            NEW.payment_id, NEW.case_type, NEW.status;
                    END IF;
                END IF;

                IF NEW.case_type IN ('duplicate_payment', 'excess_overpayment') THEN
                    IF NEW.status IS NULL OR NEW.status NOT IN ('excess_identified', 'manual_review_required') THEN
                        RAISE EXCEPTION 'Invalid initial status %% for case_type %%', NEW.status, NEW.case_type;
                    END IF;
                ELSIF NEW.case_type = 'rejected_settled_payment' THEN
                    IF NEW.status IS DISTINCT FROM 'manual_review_required' THEN
                        RAISE EXCEPTION 'Invalid initial status %% for rejected_settled_payment', NEW.status;
                    END IF;
                ELSIF NEW.case_type = 'provider_dispute' THEN
                    IF NEW.status IS NULL OR NEW.status NOT IN ('disputed', 'manual_review_required') THEN
                        RAISE EXCEPTION 'Invalid initial status %% for provider_dispute', NEW.status;
                    END IF;
                    IF NEW.provider_dispute_ref IS NULL OR pg_catalog.btrim(NEW.provider_dispute_ref) = ''
                       OR NEW.dispute_verification_source IS NULL
                       OR NEW.dispute_verification_source NOT IN ('paystack_dispute_webhook', 'paystack_dispute_fetch')
                       OR NEW.dispute_verified_at IS NULL
                       OR NEW.dispute_payload_hash IS NULL
                       OR NEW.dispute_payload_hash !~ '^[0-9a-f]{64}$' THEN
                        RAISE EXCEPTION 'provider_dispute case requires complete authenticated Paystack dispute evidence';
                    END IF;
                ELSE
                    RAISE EXCEPTION 'Unsupported case_type %%', NEW.case_type;
                END IF;

                RETURN NEW;
            END IF;

            -- TG_OP = 'UPDATE'
            IF NEW.id IS DISTINCT FROM OLD.id
               OR NEW.payment_id IS DISTINCT FROM OLD.payment_id
               OR NEW.case_sequence IS DISTINCT FROM OLD.case_sequence
               OR NEW.payment_reference IS DISTINCT FROM OLD.payment_reference
               OR NEW.case_type IS DISTINCT FROM OLD.case_type
               OR NEW.split_classification IS DISTINCT FROM OLD.split_classification
               OR NEW.refund_amount_kobo IS DISTINCT FROM OLD.refund_amount_kobo
               OR NEW.principal_refund_kobo IS DISTINCT FROM OLD.principal_refund_kobo
               OR NEW.charges_refund_kobo IS DISTINCT FROM OLD.charges_refund_kobo
               OR NEW.unclassified_refund_kobo IS DISTINCT FROM OLD.unclassified_refund_kobo
               OR NEW.created_by IS DISTINCT FROM OLD.created_by
               OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
                RAISE EXCEPTION 'Immutable columns on payment_refund_cases cannot be modified';
            END IF;

            IF OLD.status IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund') THEN
                RAISE EXCEPTION 'Terminal refund case %% (status=%%) cannot be modified', OLD.id, OLD.status;
            END IF;

            IF NEW.cumulative_refunded_kobo IS DISTINCT FROM OLD.cumulative_refunded_kobo THEN
                SELECT COALESCE(pg_catalog.sum(e.tranche_amount_kobo::NUMERIC), 0)::BIGINT
                INTO v_confirmed_sum
                FROM %I.payment_refund_events e
                WHERE e.refund_case_id = NEW.id
                  AND e.event_type = 'tranche_confirmed';

                IF NEW.cumulative_refunded_kobo <> v_confirmed_sum THEN
                    RAISE EXCEPTION 'cumulative_refunded_kobo (%%) does not match confirmed tranche sum (%%)', NEW.cumulative_refunded_kobo, v_confirmed_sum;
                END IF;
            END IF;

            IF NEW.status IS DISTINCT FROM OLD.status THEN
                v_allowed_transition := CASE
                    WHEN OLD.status = 'excess_identified' AND NEW.status IN ('manual_review_required', 'refund_requested', 'disputed', 'resolved_no_refund') THEN TRUE
                    WHEN OLD.status = 'manual_review_required' AND NEW.status IN ('refund_requested', 'disputed', 'resolved_no_refund') THEN TRUE
                    WHEN OLD.status = 'refund_requested' AND NEW.status IN ('refund_processing', 'disputed', 'resolved_no_refund') THEN TRUE
                    WHEN OLD.status = 'refund_processing' AND NEW.status IN ('refund_requested', 'disputed', 'refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund') THEN TRUE
                    WHEN OLD.status = 'disputed' AND NEW.status IN ('refund_requested', 'refund_processing', 'refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund') THEN TRUE
                    ELSE FALSE
                END;

                IF NOT v_allowed_transition THEN
                    RAISE EXCEPTION 'Disallowed refund case transition: %% -> %%', OLD.status, NEW.status;
                END IF;

                IF NEW.status = 'refund_requested' AND OLD.cumulative_refunded_kobo > 0 THEN
                    RAISE EXCEPTION 'Cannot return refund case %% to refund_requested after partial confirmation', OLD.id;
                END IF;

                IF NEW.status IN ('refund_requested', 'refund_processing', 'refund_confirmed', 'refund_partially_confirmed') THEN
                    v_verified_gross := %I.fn_verified_refundable_gross_kobo(NEW.payment_id);
                    IF v_verified_gross IS NULL THEN
                        RAISE EXCEPTION 'Payment %% lacks verified refundable gross amount; cannot transition refund case %% to %%',
                            NEW.payment_id, NEW.id, NEW.status;
                    END IF;
                END IF;

                IF NEW.status = 'disputed' THEN
                    IF NEW.provider_dispute_ref IS NULL OR pg_catalog.btrim(NEW.provider_dispute_ref) = ''
                       OR NEW.dispute_verification_source IS NULL
                       OR NEW.dispute_verification_source NOT IN ('paystack_dispute_webhook', 'paystack_dispute_fetch')
                       OR NEW.dispute_verified_at IS NULL
                       OR NEW.dispute_payload_hash IS NULL
                       OR NEW.dispute_payload_hash !~ '^[0-9a-f]{64}$' THEN
                        RAISE EXCEPTION 'Transition to disputed requires authenticated Paystack dispute evidence';
                    END IF;
                END IF;

                IF NEW.status IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund') THEN
                    SELECT EXISTS (
                        SELECT 1
                        FROM %I.payment_refund_events sub
                        WHERE sub.refund_case_id = NEW.id
                          AND sub.event_type = 'tranche_submitted'
                          AND NOT EXISTS (
                              SELECT 1
                              FROM %I.payment_refund_events term
                              WHERE term.refund_case_id = sub.refund_case_id
                                AND term.operation_idempotency_key = sub.operation_idempotency_key
                                AND term.event_type IN ('tranche_confirmed', 'tranche_failed')
                          )
                    ) INTO v_has_open_submitted;

                    IF v_has_open_submitted THEN
                        RAISE EXCEPTION 'Cannot close refund case %% while submitted tranche operations remain unresolved', NEW.id;
                    END IF;

                    SELECT
                        EXISTS (
                            SELECT 1
                            FROM %I.payment_refund_events e
                            WHERE e.refund_case_id = NEW.id
                              AND e.event_type = 'tranche_confirmed'
                              AND pg_catalog.btrim(COALESCE(e.provider_refund_ref, '')) <> ''
                        ),
                        COALESCE(pg_catalog.sum(e.tranche_amount_kobo::NUMERIC), 0)::BIGINT
                    INTO v_has_confirmed, v_confirmed_sum
                    FROM %I.payment_refund_events e
                    WHERE e.refund_case_id = NEW.id
                      AND e.event_type = 'tranche_confirmed';

                    IF NEW.status = 'refund_confirmed' THEN
                        IF NOT v_has_confirmed OR NEW.cumulative_refunded_kobo <= 0 OR NEW.cumulative_refunded_kobo <> OLD.refund_amount_kobo OR v_confirmed_sum <> NEW.cumulative_refunded_kobo THEN
                            RAISE EXCEPTION 'refund_confirmed requires full confirmed payout proof (cumulative=%%, refund_amount=%%)', NEW.cumulative_refunded_kobo, OLD.refund_amount_kobo;
                        END IF;
                    ELSIF NEW.status = 'refund_partially_confirmed' THEN
                        IF NOT v_has_confirmed OR NEW.cumulative_refunded_kobo <= 0 OR NEW.cumulative_refunded_kobo >= OLD.refund_amount_kobo OR v_confirmed_sum <> NEW.cumulative_refunded_kobo THEN
                            RAISE EXCEPTION 'refund_partially_confirmed requires 0 < cumulative (%%) < refund_amount (%%) and confirmed proof', NEW.cumulative_refunded_kobo, OLD.refund_amount_kobo;
                        END IF;
                        IF NEW.reason IS NULL OR pg_catalog.btrim(NEW.reason) = '' THEN
                            RAISE EXCEPTION 'refund_partially_confirmed requires a non-empty reason closing the remainder';
                        END IF;
                    ELSIF NEW.status = 'resolved_no_refund' THEN
                        IF v_has_confirmed OR NEW.cumulative_refunded_kobo <> 0 OR v_confirmed_sum <> 0 THEN
                            RAISE EXCEPTION 'resolved_no_refund requires cumulative_refunded_kobo = 0 and zero confirmed tranches';
                        END IF;
                    END IF;
                END IF;
            END IF;

            RETURN NEW;
        END;
        $body$;
    $fn$, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema);

    EXECUTE pg_catalog.format('DROP TRIGGER IF EXISTS trg_payment_refund_cases_protect ON %I.payment_refund_cases', v_schema);
    EXECUTE pg_catalog.format($trg$
        CREATE TRIGGER trg_payment_refund_cases_protect
            BEFORE INSERT OR UPDATE ON %I.payment_refund_cases
            FOR EACH ROW
            EXECUTE FUNCTION %I.trg_payment_refund_cases_protect()
    $trg$, v_schema, v_schema);

    -- 9.3 Row-locked BEFORE INSERT tranche guard on payment_refund_events
    EXECUTE pg_catalog.format($fn$
        CREATE OR REPLACE FUNCTION %I.trg_payment_refund_events_block_closed_tranches()
        RETURNS TRIGGER
        LANGUAGE plpgsql
        SET search_path = pg_catalog
        AS $body$
        DECLARE
            v_payment_id          BIGINT;
            v_case_status         TEXT;
            v_cum_kobo            BIGINT;
            v_refund_kobo         BIGINT;
            v_verified_gross      BIGINT;
            v_confirmed_num       NUMERIC;
            v_active_res_num      NUMERIC;
            v_total_exposure_num  NUMERIC;
            v_in_flight_num       NUMERIC;
            v_sub_tranche_key     VARCHAR(80);
            v_sub_amount_kobo     BIGINT;
            v_max_retry           INTEGER;
            v_has_terminal_op     BOOLEAN;
            v_open_same_key       BOOLEAN;
            v_conf_same_key       BOOLEAN;
        BEGIN
            IF NEW.event_type NOT IN ('tranche_submitted', 'tranche_retried', 'tranche_confirmed', 'tranche_failed') THEN
                RETURN NEW;
            END IF;

            -- Unlocked immutable payment_id lookup, then enforce Tier 4 -> Tier 5 lock hierarchy
            SELECT payment_id
            INTO v_payment_id
            FROM %I.payment_refund_cases
            WHERE id = NEW.refund_case_id;

            IF NOT FOUND THEN
                RAISE EXCEPTION 'Refund case %% not found', NEW.refund_case_id;
            END IF;

            PERFORM 1
            FROM %I.payments p
            WHERE p.id = v_payment_id
            FOR UPDATE;

            PERFORM 1
            FROM %I.payment_refund_cases c
            WHERE c.payment_id = v_payment_id
            ORDER BY c.id ASC
            FOR UPDATE;

            SELECT status, cumulative_refunded_kobo, refund_amount_kobo
            INTO v_case_status, v_cum_kobo, v_refund_kobo
            FROM %I.payment_refund_cases
            WHERE id = NEW.refund_case_id;

            v_verified_gross := %I.fn_verified_refundable_gross_kobo(v_payment_id);
            IF v_verified_gross IS NULL THEN
                RAISE EXCEPTION 'Payment %% lacks verified refundable gross amount; automated tranche events are blocked', v_payment_id;
            END IF;

            IF v_case_status IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund') THEN
                RAISE EXCEPTION 'Cannot record tranche event on terminal refund case %% (status=%%)', NEW.refund_case_id, v_case_status;
            END IF;

            IF v_case_status IS NULL OR v_case_status NOT IN ('refund_requested', 'refund_processing', 'disputed') THEN
                RAISE EXCEPTION 'Tranche events require refund_requested, refund_processing, or disputed status (current status=%%)', v_case_status;
            END IF;

            IF NEW.event_type = 'tranche_confirmed' AND v_case_status NOT IN ('refund_processing', 'disputed') THEN
                RAISE EXCEPTION 'tranche_confirmed is only allowed in refund_processing or disputed (current status=%%)', v_case_status;
            END IF;

            IF NEW.event_type IN ('tranche_retried', 'tranche_confirmed', 'tranche_failed') THEN
                SELECT e.tranche_key, e.tranche_amount_kobo
                INTO v_sub_tranche_key, v_sub_amount_kobo
                FROM %I.payment_refund_events e
                WHERE e.refund_case_id = NEW.refund_case_id
                  AND e.operation_idempotency_key = NEW.operation_idempotency_key
                  AND e.event_type = 'tranche_submitted';

                IF NOT FOUND THEN
                    RAISE EXCEPTION 'Tranche event %% requires an existing tranche_submitted for operation %%', NEW.event_type, NEW.operation_idempotency_key;
                END IF;

                IF NEW.tranche_key IS DISTINCT FROM v_sub_tranche_key OR NEW.tranche_amount_kobo IS DISTINCT FROM v_sub_amount_kobo THEN
                    RAISE EXCEPTION 'Tranche event %% parameters (key=%%, amount=%%) do not match tranche_submitted (key=%%, amount=%%)',
                        NEW.event_type, NEW.tranche_key, NEW.tranche_amount_kobo, v_sub_tranche_key, v_sub_amount_kobo;
                END IF;
            END IF;

            IF NEW.event_type = 'tranche_retried' THEN
                SELECT EXISTS (
                    SELECT 1 FROM %I.payment_refund_events e
                    WHERE e.refund_case_id = NEW.refund_case_id
                      AND e.operation_idempotency_key = NEW.operation_idempotency_key
                      AND e.event_type IN ('tranche_confirmed', 'tranche_failed')
                ) INTO v_has_terminal_op;

                IF v_has_terminal_op THEN
                    RAISE EXCEPTION 'Cannot retry operation %% after terminal outcome', NEW.operation_idempotency_key;
                END IF;

                SELECT COALESCE(pg_catalog.max(e.retry_attempt), 0)
                INTO v_max_retry
                FROM %I.payment_refund_events e
                WHERE e.refund_case_id = NEW.refund_case_id
                  AND e.operation_idempotency_key = NEW.operation_idempotency_key
                  AND e.event_type = 'tranche_retried';

                IF NEW.retry_attempt <> v_max_retry + 1 THEN
                    RAISE EXCEPTION 'Retry attempt must be sequential (expected %%, got %%)', v_max_retry + 1, NEW.retry_attempt;
                END IF;
            END IF;

            IF NEW.event_type = 'tranche_submitted' THEN
                SELECT EXISTS (
                    SELECT 1
                    FROM %I.payment_refund_events sub
                    WHERE sub.refund_case_id = NEW.refund_case_id
                      AND sub.tranche_key = NEW.tranche_key
                      AND sub.event_type = 'tranche_submitted'
                      AND NOT EXISTS (
                          SELECT 1
                          FROM %I.payment_refund_events term
                          WHERE term.refund_case_id = sub.refund_case_id
                            AND term.operation_idempotency_key = sub.operation_idempotency_key
                            AND term.event_type IN ('tranche_confirmed', 'tranche_failed')
                      )
                ) INTO v_open_same_key;

                IF v_open_same_key THEN
                    RAISE EXCEPTION 'Duplicate unresolved submission for tranche_key %% on refund case %%', NEW.tranche_key, NEW.refund_case_id;
                END IF;

                SELECT EXISTS (
                    SELECT 1
                    FROM %I.payment_refund_events e
                    WHERE e.refund_case_id = NEW.refund_case_id
                      AND e.tranche_key = NEW.tranche_key
                      AND e.event_type = 'tranche_confirmed'
                ) INTO v_conf_same_key;

                IF v_conf_same_key THEN
                    RAISE EXCEPTION 'tranche_key %% on refund case %% is already confirmed', NEW.tranche_key, NEW.refund_case_id;
                END IF;

                SELECT COALESCE(pg_catalog.sum(sub.tranche_amount_kobo::NUMERIC), 0)
                INTO v_in_flight_num
                FROM %I.payment_refund_events sub
                WHERE sub.refund_case_id = NEW.refund_case_id
                  AND sub.event_type = 'tranche_submitted'
                  AND NOT EXISTS (
                      SELECT 1
                      FROM %I.payment_refund_events term
                      WHERE term.refund_case_id = sub.refund_case_id
                        AND term.operation_idempotency_key = sub.operation_idempotency_key
                        AND term.event_type IN ('tranche_confirmed', 'tranche_failed')
                  );

                IF v_cum_kobo::NUMERIC + v_in_flight_num + NEW.tranche_amount_kobo::NUMERIC > v_refund_kobo::NUMERIC THEN
                    RAISE EXCEPTION 'Submitted tranche exceeds remaining unreserved case amount (confirmed=%%, in_flight=%%, new=%%, limit=%%)',
                        v_cum_kobo, v_in_flight_num, NEW.tranche_amount_kobo, v_refund_kobo;
                END IF;
            END IF;

            IF NEW.event_type = 'tranche_confirmed' THEN
                IF v_cum_kobo::NUMERIC + NEW.tranche_amount_kobo::NUMERIC > v_refund_kobo::NUMERIC THEN
                    RAISE EXCEPTION 'Confirmed tranche (%%) would exceed refund_amount_kobo (%%)',
                        v_cum_kobo::NUMERIC + NEW.tranche_amount_kobo::NUMERIC, v_refund_kobo;
                END IF;
            END IF;

            IF NEW.event_type IN ('tranche_submitted', 'tranche_retried', 'tranche_confirmed') THEN
                SELECT
                    COALESCE(pg_catalog.sum(c.cumulative_refunded_kobo::NUMERIC), 0),
                    COALESCE(pg_catalog.sum(
                        CASE
                            WHEN c.status NOT IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund')
                            THEN c.refund_amount_kobo::NUMERIC - c.cumulative_refunded_kobo::NUMERIC
                            ELSE 0
                        END
                    ), 0)
                INTO v_confirmed_num, v_active_res_num
                FROM %I.payment_refund_cases c
                WHERE c.payment_id = v_payment_id;

                v_total_exposure_num := v_confirmed_num + v_active_res_num;
                IF v_total_exposure_num > v_verified_gross::NUMERIC THEN
                    RAISE EXCEPTION 'Payment-wide refund exposure cap exceeded (exposure=%%, verified_gross_limit=%%)',
                        v_total_exposure_num, v_verified_gross::NUMERIC;
                END IF;
            END IF;

            RETURN NEW;
        END;
        $body$;
    $fn$, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema);

    EXECUTE pg_catalog.format('DROP TRIGGER IF EXISTS trg_payment_refund_events_block_closed_tranches ON %I.payment_refund_events', v_schema);
    EXECUTE pg_catalog.format($trg$
        CREATE TRIGGER trg_payment_refund_events_block_closed_tranches
            BEFORE INSERT ON %I.payment_refund_events
            FOR EACH ROW
            EXECUTE FUNCTION %I.trg_payment_refund_events_block_closed_tranches()
    $trg$, v_schema, v_schema);

    -- 9.4 AFTER INSERT reconciliation trigger on payment_refund_events
    EXECUTE pg_catalog.format($fn$
        CREATE OR REPLACE FUNCTION %I.trg_payment_refund_events_reconcile_case()
        RETURNS TRIGGER
        LANGUAGE plpgsql
        SECURITY DEFINER
        SET search_path = pg_catalog
        AS $body$
        DECLARE
            v_confirmed_num NUMERIC;
        BEGIN
            SELECT COALESCE(pg_catalog.sum(e.tranche_amount_kobo::NUMERIC), 0)
            INTO v_confirmed_num
            FROM %I.payment_refund_events e
            WHERE e.refund_case_id = NEW.refund_case_id
              AND e.event_type = 'tranche_confirmed';

            UPDATE %I.payment_refund_cases
            SET cumulative_refunded_kobo = v_confirmed_num::BIGINT,
                provider_refund_ref = COALESCE(NULLIF(pg_catalog.btrim(NEW.provider_refund_ref), ''), provider_refund_ref),
                updated_by = NEW.actor,
                updated_at = pg_catalog.now()
            WHERE id = NEW.refund_case_id;

            RETURN NEW;
        END;
        $body$;
    $fn$, v_schema, v_schema, v_schema);

    EXECUTE pg_catalog.format('DROP TRIGGER IF EXISTS trg_payment_refund_events_reconcile_case ON %I.payment_refund_events', v_schema);
    EXECUTE pg_catalog.format($trg$
        CREATE TRIGGER trg_payment_refund_events_reconcile_case
            AFTER INSERT ON %I.payment_refund_events
            FOR EACH ROW
            WHEN (NEW.event_type = 'tranche_confirmed')
            EXECUTE FUNCTION %I.trg_payment_refund_events_reconcile_case()
    $trg$, v_schema, v_schema);

    -- 9.5 Trusted API: fn_create_refund_case (Tier 4 -> Tier 5)
    EXECUTE pg_catalog.format($fn$
        CREATE OR REPLACE FUNCTION %I.fn_create_refund_case(
            p_payment_id                  BIGINT,
            p_case_type                   VARCHAR(30),
            p_initial_status              VARCHAR(30),
            p_split_classification        VARCHAR(30),
            p_refund_amount_kobo          BIGINT,
            p_principal_refund_kobo       BIGINT,
            p_charges_refund_kobo         BIGINT,
            p_unclassified_refund_kobo    BIGINT,
            p_provider_dispute_ref        VARCHAR(120),
            p_dispute_verification_source VARCHAR(40),
            p_dispute_verified_at         TIMESTAMPTZ,
            p_dispute_payload_hash        CHAR(64),
            p_reason                      TEXT,
            p_actor                       VARCHAR(128),
            p_actor_role                  VARCHAR(30),
            p_metadata                    JSONB DEFAULT '{}'::jsonb
        )
        RETURNS TABLE (
            case_id            BIGINT,
            case_sequence      INTEGER,
            case_status        VARCHAR(30),
            replayed_existing  BOOLEAN
        )
        LANGUAGE plpgsql
        SECURITY DEFINER
        SET search_path = pg_catalog
        AS $body$
        DECLARE
            v_pay_ref               VARCHAR(100);
            v_pay_status            VARCHAR(20);
            v_alloc_status          VARCHAR(40);
            v_config_ver            VARCHAR(50);
            v_snapshot              JSONB;
            v_verified_gross        BIGINT;
            v_gross_limit_num       NUMERIC;
            v_confirmed_num         NUMERIC := 0;
            v_active_res_num        NUMERIC := 0;
            v_total_exposure_num    NUMERIC := 0;
            v_active_id             BIGINT;
            v_active_seq            INTEGER;
            v_active_status         VARCHAR(30);
            v_next_seq              INTEGER;
            v_new_id                BIGINT;
            v_actor                 VARCHAR(128) := pg_catalog.btrim(COALESCE(p_actor, ''));
            v_role                  VARCHAR(30)  := COALESCE(NULLIF(pg_catalog.btrim(p_actor_role), ''), 'system');
            v_reason                TEXT         := COALESCE(p_reason, '');
            v_meta                  JSONB        := COALESCE(p_metadata, '{}'::jsonb);
            v_has_verified_split    BOOLEAN;
            v_principal_ins         BIGINT;
            v_charges_ins           BIGINT;
            v_unclassified_ins      BIGINT;
        BEGIN
            IF v_actor = '' THEN
                RAISE EXCEPTION 'actor is required';
            END IF;
            IF p_case_type IS NULL OR p_case_type NOT IN ('duplicate_payment', 'excess_overpayment', 'rejected_settled_payment', 'provider_dispute') THEN
                RAISE EXCEPTION 'Invalid case_type %%', p_case_type;
            END IF;
            IF p_initial_status IS NULL OR pg_catalog.btrim(p_initial_status) = '' THEN
                RAISE EXCEPTION 'initial_status is required';
            END IF;
            IF p_refund_amount_kobo IS NULL OR p_refund_amount_kobo <= 0 THEN
                RAISE EXCEPTION 'refund_amount_kobo must be positive';
            END IF;

            IF p_case_type = 'provider_dispute' THEN
                IF p_provider_dispute_ref IS NULL OR pg_catalog.btrim(p_provider_dispute_ref) = ''
                   OR p_dispute_verification_source IS NULL
                   OR p_dispute_verification_source NOT IN ('paystack_dispute_webhook', 'paystack_dispute_fetch')
                   OR p_dispute_verified_at IS NULL
                   OR p_dispute_payload_hash IS NULL
                   OR p_dispute_payload_hash !~ '^[0-9a-f]{64}$' THEN
                    RAISE EXCEPTION 'provider_dispute case requires complete authenticated Paystack dispute evidence';
                END IF;
            END IF;

            -- Tier 4 lock: payments FOR UPDATE
            SELECT p.payment_reference, p.payment_status, p.principal_allocation_status, p.config_version, p.calculation_snapshot
            INTO v_pay_ref, v_pay_status, v_alloc_status, v_config_ver, v_snapshot
            FROM %I.payments p
            WHERE p.id = p_payment_id
            FOR UPDATE;

            IF NOT FOUND THEN
                RAISE EXCEPTION 'Payment %% not found', p_payment_id;
            END IF;
            IF v_pay_status <> 'success' THEN
                RAISE EXCEPTION 'Refund cases require payment_status = success (current=%%)', v_pay_status;
            END IF;

            -- Authoritative verified refundable gross (NULL for Category C / unclassified rows; never falls back to ROUND(amount_paid*100))
            v_verified_gross := %I.fn_verified_refundable_gross_kobo(p_payment_id);

            IF v_verified_gross IS NULL THEN
                -- Unclassified / Category C payment: permit manual_review_required or authenticated provider_dispute
                -- without inventing a principal/charges split. Automated payouts stay blocked until reconciliation.
                IF NOT (
                    p_initial_status = 'manual_review_required'
                    OR (p_case_type = 'provider_dispute' AND p_initial_status = 'disputed')
                ) THEN
                    RAISE EXCEPTION 'Unclassified payment %% without verified refundable gross only permits manual_review_required or authenticated provider_dispute creation (case_type=%%, initial_status=%%)',
                        p_payment_id, p_case_type, p_initial_status;
                END IF;
                IF p_split_classification IS DISTINCT FROM 'unclassified_legacy' THEN
                    RAISE EXCEPTION 'Legacy/unclassified payment %% requires split_classification = unclassified_legacy', p_payment_id;
                END IF;
                IF p_principal_refund_kobo IS NOT NULL OR p_charges_refund_kobo IS NOT NULL THEN
                    RAISE EXCEPTION 'Unclassified refund case on payment %% requires NULL principal_refund_kobo and charges_refund_kobo', p_payment_id;
                END IF;
                IF p_unclassified_refund_kobo IS NOT NULL AND p_unclassified_refund_kobo <> p_refund_amount_kobo THEN
                    RAISE EXCEPTION 'unclassified_refund_kobo (%%) must equal refund_amount_kobo (%%)', p_unclassified_refund_kobo, p_refund_amount_kobo;
                END IF;

                v_principal_ins := NULL;
                v_charges_ins := NULL;
                v_unclassified_ins := p_refund_amount_kobo;
            ELSE
                v_gross_limit_num := v_verified_gross::NUMERIC;

                -- Determine whether verified principal/charges split exists from source evidence
                v_has_verified_split := (
                    v_alloc_status IN ('allocated_verified', 'reconstructed_verified', 'verified_awaiting_approval', 'reconstructed_awaiting_approval')
                ) OR (
                    v_alloc_status = 'rejected_no_allocation'
                    AND ((v_config_ver IS NOT NULL AND v_config_ver <> 'legacy') OR v_snapshot IS NOT NULL)
                );

                IF v_has_verified_split THEN
                    IF p_split_classification IS DISTINCT FROM 'verified_split' THEN
                        RAISE EXCEPTION 'Verified payment %% requires split_classification = verified_split', p_payment_id;
                    END IF;
                ELSE
                    IF p_split_classification IS DISTINCT FROM 'unclassified_legacy' THEN
                        RAISE EXCEPTION 'Legacy/unclassified payment %% requires split_classification = unclassified_legacy', p_payment_id;
                    END IF;
                END IF;

                v_principal_ins := p_principal_refund_kobo;
                v_charges_ins := p_charges_refund_kobo;
                v_unclassified_ins := p_unclassified_refund_kobo;
            END IF;

            -- Tier 5 lock: lock all existing cases for payment_id in deterministic ID order
            PERFORM 1
            FROM %I.payment_refund_cases c
            WHERE c.payment_id = p_payment_id
            ORDER BY c.id ASC
            FOR UPDATE;

            SELECT c.id, c.case_sequence, c.status
            INTO v_active_id, v_active_seq, v_active_status
            FROM %I.payment_refund_cases c
            WHERE c.payment_id = p_payment_id
              AND c.status NOT IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund')
            LIMIT 1;

            IF FOUND THEN
                INSERT INTO %I.payment_refund_events (
                    refund_case_id, event_type, previous_status, new_status,
                    actor, actor_role, note, metadata
                ) VALUES (
                    v_active_id, 'duplicate_replayed', v_active_status, v_active_status,
                    v_actor, v_role, v_reason, v_meta
                );

                case_id := v_active_id;
                case_sequence := v_active_seq;
                case_status := v_active_status;
                replayed_existing := TRUE;
                RETURN NEXT;
                RETURN;
            END IF;

            SELECT
                COALESCE(pg_catalog.sum(c.cumulative_refunded_kobo::NUMERIC), 0),
                COALESCE(pg_catalog.sum(
                    CASE
                        WHEN c.status NOT IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund')
                        THEN c.refund_amount_kobo::NUMERIC - c.cumulative_refunded_kobo::NUMERIC
                        ELSE 0
                    END
                ), 0),
                COALESCE(pg_catalog.max(c.case_sequence), 0) + 1
            INTO v_confirmed_num, v_active_res_num, v_next_seq
            FROM %I.payment_refund_cases c
            WHERE c.payment_id = p_payment_id;

            v_total_exposure_num := v_confirmed_num + v_active_res_num;

            IF v_gross_limit_num IS NOT NULL AND v_total_exposure_num + p_refund_amount_kobo::NUMERIC > v_gross_limit_num THEN
                RAISE EXCEPTION 'Payment-wide refund exposure cap exceeded (existing=%%, new=%%, verified_gross_limit=%%)',
                    v_total_exposure_num, p_refund_amount_kobo, v_gross_limit_num;
            END IF;

            INSERT INTO %I.payment_refund_cases (
                payment_id, case_sequence, payment_reference, case_type, status,
                split_classification, refund_amount_kobo, cumulative_refunded_kobo,
                principal_refund_kobo, charges_refund_kobo, unclassified_refund_kobo,
                provider_dispute_ref, dispute_verification_source, dispute_verified_at, dispute_payload_hash,
                reason, created_by, updated_by
            ) VALUES (
                p_payment_id, v_next_seq, COALESCE(v_pay_ref, ''), p_case_type, p_initial_status,
                p_split_classification, p_refund_amount_kobo, 0,
                v_principal_ins, v_charges_ins, v_unclassified_ins,
                NULLIF(pg_catalog.btrim(COALESCE(p_provider_dispute_ref, '')), ''),
                NULLIF(pg_catalog.btrim(COALESCE(p_dispute_verification_source, '')), ''),
                p_dispute_verified_at,
                NULLIF(pg_catalog.btrim(COALESCE(p_dispute_payload_hash, '')), ''),
                v_reason, v_actor, v_actor
            )
            RETURNING id INTO v_new_id;

            INSERT INTO %I.payment_refund_events (
                refund_case_id, event_type, previous_status, new_status,
                actor, actor_role, note, metadata
            ) VALUES (
                v_new_id, 'case_created', NULL, p_initial_status,
                v_actor, v_role, v_reason, v_meta
            );

            -- Only authenticated provider_dispute cases update settlement_status to 'disputed' (never overwriting failed/refunded)
            IF p_case_type = 'provider_dispute' AND p_initial_status = 'disputed' THEN
                UPDATE %I.payment_settlements ps
                SET settlement_status = 'disputed',
                    updated_at = pg_catalog.now()
                WHERE ps.payment_id = p_payment_id
                  AND ps.settlement_status NOT IN ('failed', 'refunded')
                  AND ps.settlement_status IN ('pending', 'processing', 'settled', 'partially_refunded', 'disputed');
            END IF;

            case_id := v_new_id;
            case_sequence := v_next_seq;
            case_status := p_initial_status;
            replayed_existing := FALSE;
            RETURN NEXT;
        END;
        $body$;
    $fn$, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema);

    -- 9.6 Trusted API: fn_transition_refund_case (Tier 4 -> Tier 5)
    EXECUTE pg_catalog.format($fn$
        CREATE OR REPLACE FUNCTION %I.fn_transition_refund_case(
            p_case_id                     BIGINT,
            p_expected_from_status        VARCHAR(30),
            p_to_status                   VARCHAR(30),
            p_provider_dispute_ref        VARCHAR(120),
            p_dispute_verification_source VARCHAR(40),
            p_dispute_verified_at         TIMESTAMPTZ,
            p_dispute_payload_hash        CHAR(64),
            p_actor                       VARCHAR(128),
            p_actor_role                  VARCHAR(30),
            p_note                        TEXT,
            p_metadata                    JSONB DEFAULT '{}'::jsonb
        )
        RETURNS TABLE (
            applied           BOOLEAN,
            resulting_status  VARCHAR(30),
            event_id          BIGINT,
            rejection_reason  TEXT
        )
        LANGUAGE plpgsql
        SECURITY DEFINER
        SET search_path = pg_catalog
        AS $body$
        DECLARE
            v_payment_id          BIGINT;
            v_cur_status          VARCHAR(30);
            v_cum_kobo            BIGINT;
            v_refund_kobo         BIGINT;
            v_pay_status          VARCHAR(20);
            v_verified_gross      BIGINT;
            v_refundable_gross    NUMERIC;
            v_payment_confirmed   NUMERIC;
            v_payment_exposure    NUMERIC;
            v_has_open_submitted  BOOLEAN;
            v_has_confirmed       BOOLEAN;
            v_allowed             BOOLEAN := FALSE;
            v_reject_msg          TEXT := '';
            v_event_id            BIGINT;
            v_actor               VARCHAR(128) := pg_catalog.btrim(COALESCE(p_actor, ''));
            v_role                VARCHAR(30)  := COALESCE(NULLIF(pg_catalog.btrim(p_actor_role), ''), 'system');
            v_note                TEXT         := COALESCE(p_note, '');
            v_meta                JSONB        := COALESCE(p_metadata, '{}'::jsonb);
        BEGIN
            IF v_actor = '' THEN
                RAISE EXCEPTION 'actor is required';
            END IF;
            IF p_to_status IS NULL OR pg_catalog.btrim(p_to_status) = '' THEN
                RAISE EXCEPTION 'to_status is required';
            END IF;

            SELECT c.payment_id INTO v_payment_id
            FROM %I.payment_refund_cases c
            WHERE c.id = p_case_id;

            IF NOT FOUND THEN
                RAISE EXCEPTION 'Refund case %% not found', p_case_id;
            END IF;

            -- Tier 4 lock first, then Tier 5 locks in deterministic order
            SELECT p.payment_status
            INTO v_pay_status
            FROM %I.payments p
            WHERE p.id = v_payment_id
            FOR UPDATE;

            PERFORM 1
            FROM %I.payment_refund_cases c
            WHERE c.payment_id = v_payment_id
            ORDER BY c.id ASC
            FOR UPDATE;

            SELECT c.status, c.cumulative_refunded_kobo, c.refund_amount_kobo
            INTO v_cur_status, v_cum_kobo, v_refund_kobo
            FROM %I.payment_refund_cases c
            WHERE c.id = p_case_id;

            v_verified_gross := %I.fn_verified_refundable_gross_kobo(v_payment_id);

            IF v_cur_status IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund') THEN
                v_reject_msg := 'Terminal refund case cannot be transitioned';
            ELSIF p_expected_from_status IS NOT NULL AND pg_catalog.btrim(p_expected_from_status) <> '' AND v_cur_status <> p_expected_from_status THEN
                v_reject_msg := 'Expected status ' || p_expected_from_status || ', actual status ' || v_cur_status;
            ELSE
                v_allowed := CASE
                    WHEN v_cur_status = 'excess_identified' AND p_to_status IN ('manual_review_required', 'refund_requested', 'disputed', 'resolved_no_refund') THEN TRUE
                    WHEN v_cur_status = 'manual_review_required' AND p_to_status IN ('refund_requested', 'disputed', 'resolved_no_refund') THEN TRUE
                    WHEN v_cur_status = 'refund_requested' AND p_to_status IN ('refund_processing', 'disputed', 'resolved_no_refund') THEN TRUE
                    WHEN v_cur_status = 'refund_processing' AND p_to_status IN ('refund_requested', 'disputed', 'refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund') THEN TRUE
                    WHEN v_cur_status = 'disputed' AND p_to_status IN ('refund_requested', 'refund_processing', 'refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund') THEN TRUE
                    ELSE FALSE
                END;

                IF NOT v_allowed THEN
                    v_reject_msg := 'Transition ' || v_cur_status || ' -> ' || p_to_status || ' is not permitted';
                ELSIF p_to_status IN ('refund_requested', 'refund_processing', 'refund_confirmed', 'refund_partially_confirmed') AND v_verified_gross IS NULL THEN
                    v_reject_msg := 'Payment lacks verified refundable gross amount; manual reconciliation required';
                ELSIF p_to_status IN ('refund_requested', 'refund_processing', 'refund_confirmed', 'refund_partially_confirmed') THEN
                    SELECT
                        COALESCE(pg_catalog.sum(c.cumulative_refunded_kobo::NUMERIC), 0)
                        + COALESCE(pg_catalog.sum(
                            CASE
                                WHEN c.status NOT IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund')
                                THEN c.refund_amount_kobo::NUMERIC - c.cumulative_refunded_kobo::NUMERIC
                                ELSE 0
                            END
                        ), 0)
                    INTO v_payment_exposure
                    FROM %I.payment_refund_cases c
                    WHERE c.payment_id = v_payment_id;

                    IF v_payment_exposure > v_verified_gross::NUMERIC THEN
                        v_reject_msg := 'Payment-wide refund exposure exceeds verified refundable gross amount';
                    END IF;
                END IF;

                IF v_reject_msg = '' AND p_to_status = 'refund_requested' AND v_cum_kobo > 0 THEN
                    v_reject_msg := 'Cannot return to refund_requested after a partial tranche has been confirmed';
                ELSIF v_reject_msg = '' AND p_to_status = 'disputed' AND (
                    p_provider_dispute_ref IS NULL OR pg_catalog.btrim(p_provider_dispute_ref) = ''
                    OR p_dispute_verification_source IS NULL
                    OR p_dispute_verification_source NOT IN ('paystack_dispute_webhook', 'paystack_dispute_fetch')
                    OR p_dispute_verified_at IS NULL
                    OR p_dispute_payload_hash IS NULL
                    OR p_dispute_payload_hash !~ '^[0-9a-f]{64}$'
                ) THEN
                    v_reject_msg := 'Transition to disputed requires complete authenticated Paystack dispute evidence';
                END IF;
            END IF;

            IF v_reject_msg = '' AND p_to_status IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund') THEN
                SELECT EXISTS (
                    SELECT 1
                    FROM %I.payment_refund_events sub
                    WHERE sub.refund_case_id = p_case_id
                      AND sub.event_type = 'tranche_submitted'
                      AND NOT EXISTS (
                          SELECT 1
                          FROM %I.payment_refund_events term
                          WHERE term.refund_case_id = sub.refund_case_id
                            AND term.operation_idempotency_key = sub.operation_idempotency_key
                            AND term.event_type IN ('tranche_confirmed', 'tranche_failed')
                      )
                ) INTO v_has_open_submitted;

                SELECT EXISTS (
                    SELECT 1
                    FROM %I.payment_refund_events e
                    WHERE e.refund_case_id = p_case_id
                      AND e.event_type = 'tranche_confirmed'
                      AND pg_catalog.btrim(COALESCE(e.provider_refund_ref, '')) <> ''
                ) INTO v_has_confirmed;

                IF v_has_open_submitted THEN
                    v_reject_msg := 'Cannot close refund case while submitted tranche operations remain unresolved';
                ELSIF p_to_status = 'refund_confirmed' AND (NOT v_has_confirmed OR v_cum_kobo <= 0 OR v_cum_kobo <> v_refund_kobo) THEN
                    v_reject_msg := 'refund_confirmed requires cumulative_refunded_kobo = refund_amount_kobo > 0 with confirmed payout proof';
                ELSIF p_to_status = 'refund_partially_confirmed' AND (NOT v_has_confirmed OR v_cum_kobo <= 0 OR v_cum_kobo >= v_refund_kobo OR pg_catalog.btrim(v_note) = '') THEN
                    v_reject_msg := 'refund_partially_confirmed requires 0 < cumulative < refund_amount, confirmed payout proof, and a closing reason';
                ELSIF p_to_status = 'resolved_no_refund' AND (v_has_confirmed OR v_cum_kobo <> 0) THEN
                    v_reject_msg := 'resolved_no_refund requires cumulative_refunded_kobo = 0 and no confirmed tranches';
                END IF;
            END IF;

            IF v_reject_msg <> '' THEN
                INSERT INTO %I.payment_refund_events (
                    refund_case_id, event_type, previous_status, new_status,
                    actor, actor_role, note, metadata
                ) VALUES (
                    p_case_id, 'rejected_transition', v_cur_status, p_to_status,
                    v_actor, v_role, v_reject_msg, v_meta
                )
                RETURNING id INTO v_event_id;

                applied := FALSE;
                resulting_status := v_cur_status;
                event_id := v_event_id;
                rejection_reason := v_reject_msg;
                RETURN NEXT;
                RETURN;
            END IF;

            UPDATE %I.payment_refund_cases
            SET status = p_to_status,
                provider_dispute_ref = CASE
                    WHEN p_to_status = 'disputed' THEN pg_catalog.btrim(p_provider_dispute_ref)
                    ELSE provider_dispute_ref
                END,
                dispute_verification_source = CASE
                    WHEN p_to_status = 'disputed' THEN p_dispute_verification_source
                    ELSE dispute_verification_source
                END,
                dispute_verified_at = CASE
                    WHEN p_to_status = 'disputed' THEN p_dispute_verified_at
                    ELSE dispute_verified_at
                END,
                dispute_payload_hash = CASE
                    WHEN p_to_status = 'disputed' THEN p_dispute_payload_hash
                    ELSE dispute_payload_hash
                END,
                reason = CASE
                    WHEN pg_catalog.btrim(v_note) <> '' THEN v_note
                    ELSE reason
                END,
                updated_by = v_actor,
                updated_at = pg_catalog.now()
            WHERE id = p_case_id;

            INSERT INTO %I.payment_refund_events (
                refund_case_id, event_type, previous_status, new_status,
                actor, actor_role, note, metadata
            ) VALUES (
                p_case_id, 'case_status_changed', v_cur_status, p_to_status,
                v_actor, v_role, v_note, v_meta
            )
            RETURNING id INTO v_event_id;

            -- Semantically accurate settlement synchronization with protected 'failed'/'refunded' states
            v_refundable_gross := v_verified_gross::NUMERIC;
            SELECT COALESCE(pg_catalog.sum(c.cumulative_refunded_kobo::NUMERIC), 0)
            INTO v_payment_confirmed
            FROM %I.payment_refund_cases c
            WHERE c.payment_id = v_payment_id;

            IF p_to_status = 'disputed' THEN
                UPDATE %I.payment_settlements ps
                SET settlement_status = 'disputed',
                    updated_at = pg_catalog.now()
                WHERE ps.payment_id = v_payment_id
                  AND ps.settlement_status NOT IN ('failed', 'refunded')
                  AND ps.settlement_status IN ('pending', 'processing', 'settled', 'partially_refunded', 'disputed');
            ELSIF p_to_status IN ('refund_confirmed', 'refund_partially_confirmed') AND v_refundable_gross IS NOT NULL THEN
                UPDATE %I.payment_settlements ps
                SET settlement_status = CASE
                        WHEN v_payment_confirmed >= v_refundable_gross
                             AND v_pay_status = 'success'
                             AND (
                                 ps.settlement_status IN ('settled', 'disputed', 'processing', 'partially_refunded')
                                 OR (
                                     ps.settlement_status = 'pending'
                                     AND (ps.settled_at IS NOT NULL OR ps.actual_main_settled_kobo IS NOT NULL OR ps.provider_settlement_ref IS NOT NULL)
                                 )
                             )
                        THEN 'refunded'
                        WHEN v_payment_confirmed > 0
                             AND v_payment_confirmed < v_refundable_gross
                             AND ps.settlement_status IN ('settled', 'disputed', 'processing', 'partially_refunded')
                             AND (
                                 ps.settled_at IS NOT NULL
                                 OR ps.actual_main_settled_kobo IS NOT NULL
                                 OR ps.provider_settlement_ref IS NOT NULL
                             )
                        THEN 'partially_refunded'
                        ELSE ps.settlement_status
                    END,
                    updated_at = pg_catalog.now()
                WHERE ps.payment_id = v_payment_id
                  AND ps.settlement_status NOT IN ('failed', 'refunded');
            ELSIF p_to_status = 'resolved_no_refund' THEN
                UPDATE %I.payment_settlements ps
                SET settlement_status = CASE
                        WHEN v_refundable_gross IS NOT NULL
                             AND v_payment_confirmed >= v_refundable_gross
                             AND v_pay_status = 'success'
                             AND (ps.settled_at IS NOT NULL OR ps.actual_main_settled_kobo IS NOT NULL OR ps.provider_settlement_ref IS NOT NULL)
                        THEN 'refunded'
                        WHEN v_refundable_gross IS NOT NULL
                             AND v_payment_confirmed > 0
                             AND v_payment_confirmed < v_refundable_gross
                             AND (ps.settled_at IS NOT NULL OR ps.actual_main_settled_kobo IS NOT NULL OR ps.provider_settlement_ref IS NOT NULL)
                        THEN 'partially_refunded'
                        WHEN ps.settled_at IS NOT NULL OR ps.actual_main_settled_kobo IS NOT NULL OR ps.provider_settlement_ref IS NOT NULL THEN 'settled'
                        WHEN v_pay_status = 'success' THEN 'processing'
                        ELSE 'pending'
                    END,
                    updated_at = pg_catalog.now()
                WHERE ps.payment_id = v_payment_id
                  AND ps.settlement_status = 'disputed';
            END IF;

            applied := TRUE;
            resulting_status := p_to_status;
            event_id := v_event_id;
            rejection_reason := '';
            RETURN NEXT;
        END;
        $body$;
    $fn$, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema);

    -- 9.7 Trusted API: fn_record_refund_tranche_event (Tier 4 -> Tier 5)
    EXECUTE pg_catalog.format($fn$
        CREATE OR REPLACE FUNCTION %I.fn_record_refund_tranche_event(
            p_case_id                   BIGINT,
            p_event_type                VARCHAR(40),
            p_tranche_key               VARCHAR(80),
            p_tranche_amount_kobo       BIGINT,
            p_retry_attempt             INTEGER,
            p_operation_idempotency_key VARCHAR(128),
            p_event_idempotency_key     VARCHAR(128),
            p_provider_refund_ref       VARCHAR(120),
            p_provider_refund_id        BIGINT,
            p_provider_status           VARCHAR(30),
            p_verified_amount_kobo      BIGINT,
            p_verified_currency         VARCHAR(10),
            p_provider_verified_at      TIMESTAMPTZ,
            p_verification_source       VARCHAR(40),
            p_provider_payload_hash     CHAR(64),
            p_actor                     VARCHAR(128),
            p_actor_role                VARCHAR(30),
            p_note                      TEXT,
            p_metadata                  JSONB DEFAULT '{}'::jsonb
        )
        RETURNS TABLE (
            recorded                  BOOLEAN,
            replayed                  BOOLEAN,
            event_id                  BIGINT,
            cumulative_refunded_kobo  BIGINT
        )
        LANGUAGE plpgsql
        SECURITY DEFINER
        SET search_path = pg_catalog
        AS $body$
        DECLARE
            v_payment_id          BIGINT;
            v_case_status         VARCHAR(30);
            v_cum_kobo            BIGINT;
            v_refund_kobo         BIGINT;
            v_verified_gross      BIGINT;
            v_gross_limit_num     NUMERIC;
            v_confirmed_num       NUMERIC;
            v_active_res_num      NUMERIC;
            v_total_exposure_num  NUMERIC;
            v_existing_ev         RECORD;
            v_new_ev_id           BIGINT;
            v_new_cum_kobo        BIGINT;
            v_actor               VARCHAR(128) := pg_catalog.btrim(COALESCE(p_actor, ''));
            v_role                VARCHAR(30)  := COALESCE(NULLIF(pg_catalog.btrim(p_actor_role), ''), 'system');
            v_note                TEXT         := COALESCE(p_note, '');
            v_meta                JSONB        := COALESCE(p_metadata, '{}'::jsonb);
            v_tranche_key         VARCHAR(80)  := NULLIF(pg_catalog.btrim(COALESCE(p_tranche_key, '')), '');
            v_op_idem             VARCHAR(128) := NULLIF(pg_catalog.btrim(COALESCE(p_operation_idempotency_key, '')), '');
            v_ev_idem             VARCHAR(128) := NULLIF(pg_catalog.btrim(COALESCE(p_event_idempotency_key, '')), '');
            v_prov_ref            VARCHAR(120) := NULLIF(pg_catalog.btrim(COALESCE(p_provider_refund_ref, '')), '');
            v_prov_status         VARCHAR(30)  := NULLIF(pg_catalog.btrim(COALESCE(p_provider_status, '')), '');
            v_ver_curr            VARCHAR(10)  := NULLIF(pg_catalog.upper(pg_catalog.btrim(COALESCE(p_verified_currency, ''))), '');
            v_ver_src             VARCHAR(40)  := NULLIF(pg_catalog.btrim(COALESCE(p_verification_source, '')), '');
            v_hash                CHAR(64)     := NULLIF(pg_catalog.btrim(COALESCE(p_provider_payload_hash, '')), '');
        BEGIN
            IF v_actor = '' THEN
                RAISE EXCEPTION 'actor is required';
            END IF;
            IF p_event_type IS NULL OR p_event_type NOT IN ('tranche_submitted', 'tranche_retried', 'tranche_confirmed', 'tranche_failed') THEN
                RAISE EXCEPTION 'Invalid tranche event_type %%', p_event_type;
            END IF;
            IF v_tranche_key IS NULL OR p_tranche_amount_kobo IS NULL OR p_tranche_amount_kobo <= 0 THEN
                RAISE EXCEPTION 'Valid tranche_key and positive tranche_amount_kobo are required';
            END IF;
            IF v_op_idem IS NULL OR v_ev_idem IS NULL THEN
                RAISE EXCEPTION 'operation_idempotency_key and event_idempotency_key are required';
            END IF;

            SELECT c.payment_id INTO v_payment_id
            FROM %I.payment_refund_cases c
            WHERE c.id = p_case_id;

            IF NOT FOUND THEN
                RAISE EXCEPTION 'Refund case %% not found', p_case_id;
            END IF;

            -- Tier 4 -> Tier 5 lock ordering
            PERFORM 1
            FROM %I.payments p
            WHERE p.id = v_payment_id
            FOR UPDATE;

            PERFORM 1
            FROM %I.payment_refund_cases c
            WHERE c.payment_id = v_payment_id
            ORDER BY c.id ASC
            FOR UPDATE;

            SELECT c.status, c.cumulative_refunded_kobo, c.refund_amount_kobo
            INTO v_case_status, v_cum_kobo, v_refund_kobo
            FROM %I.payment_refund_cases c
            WHERE c.id = p_case_id;

            -- Strict idempotent event replay check (reject mismatched payloads reusing event_idempotency_key)
            SELECT e.* INTO v_existing_ev
            FROM %I.payment_refund_events e
            WHERE e.refund_case_id = p_case_id
              AND e.event_idempotency_key = v_ev_idem;

            IF FOUND THEN
                IF v_existing_ev.event_type IS DISTINCT FROM p_event_type
                   OR v_existing_ev.tranche_key IS DISTINCT FROM v_tranche_key
                   OR v_existing_ev.tranche_amount_kobo IS DISTINCT FROM p_tranche_amount_kobo
                   OR v_existing_ev.retry_attempt IS DISTINCT FROM p_retry_attempt
                   OR v_existing_ev.operation_idempotency_key IS DISTINCT FROM v_op_idem
                   OR v_existing_ev.provider_refund_ref IS DISTINCT FROM v_prov_ref
                   OR v_existing_ev.provider_refund_id IS DISTINCT FROM p_provider_refund_id
                   OR v_existing_ev.provider_status IS DISTINCT FROM v_prov_status
                   OR v_existing_ev.verified_amount_kobo IS DISTINCT FROM p_verified_amount_kobo
                   OR v_existing_ev.verified_currency IS DISTINCT FROM v_ver_curr
                   OR v_existing_ev.provider_verified_at IS DISTINCT FROM p_provider_verified_at
                   OR v_existing_ev.verification_source IS DISTINCT FROM v_ver_src
                   OR v_existing_ev.provider_payload_hash IS DISTINCT FROM v_hash THEN
                    RAISE EXCEPTION 'Idempotency conflict on event_idempotency_key %% for refund case %%: request parameters do not match existing event %%',
                        v_ev_idem, p_case_id, v_existing_ev.id
                        USING ERRCODE = '23505';
                END IF;

                recorded := TRUE;
                replayed := TRUE;
                event_id := v_existing_ev.id;
                cumulative_refunded_kobo := v_cum_kobo;
                RETURN NEXT;
                RETURN;
            END IF;

            -- Authoritative verified refundable gross required for all automated tranche operations
            v_verified_gross := %I.fn_verified_refundable_gross_kobo(v_payment_id);
            IF v_verified_gross IS NULL THEN
                RAISE EXCEPTION 'Payment %% lacks verified refundable gross amount; manual reconciliation required', v_payment_id;
            END IF;
            v_gross_limit_num := v_verified_gross::NUMERIC;

            IF p_event_type = 'tranche_confirmed' THEN
                IF v_prov_ref IS NULL
                   OR p_provider_refund_id IS NULL OR p_provider_refund_id <= 0
                   OR v_prov_status IS NULL OR v_prov_status <> 'processed'
                   OR p_verified_amount_kobo IS NULL OR p_verified_amount_kobo <> p_tranche_amount_kobo
                   OR v_ver_curr IS NULL OR v_ver_curr <> 'NGN'
                   OR p_provider_verified_at IS NULL
                   OR v_ver_src IS NULL OR v_ver_src NOT IN ('paystack_refund_fetch', 'paystack_refund_list')
                   OR v_hash IS NULL OR v_hash !~ '^[0-9a-f]{64}$' THEN
                    RAISE EXCEPTION 'tranche_confirmed requires complete Paystack provider verification evidence';
                END IF;
            END IF;

            IF p_event_type IN ('tranche_submitted', 'tranche_retried', 'tranche_confirmed') THEN
                SELECT
                    COALESCE(pg_catalog.sum(c.cumulative_refunded_kobo::NUMERIC), 0),
                    COALESCE(pg_catalog.sum(
                        CASE
                            WHEN c.status NOT IN ('refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund')
                            THEN c.refund_amount_kobo::NUMERIC - c.cumulative_refunded_kobo::NUMERIC
                            ELSE 0
                        END
                    ), 0)
                INTO v_confirmed_num, v_active_res_num
                FROM %I.payment_refund_cases c
                WHERE c.payment_id = v_payment_id;

                v_total_exposure_num := v_confirmed_num + v_active_res_num;
                IF v_total_exposure_num > v_gross_limit_num THEN
                    RAISE EXCEPTION 'Payment-wide refund exposure cap exceeded (exposure=%%, verified_gross_limit=%%)',
                        v_total_exposure_num, v_gross_limit_num;
                END IF;
            END IF;

            INSERT INTO %I.payment_refund_events (
                refund_case_id, event_type, previous_status, new_status,
                tranche_key, tranche_amount_kobo, retry_attempt,
                provider_refund_ref, provider_refund_id, provider_status,
                verified_amount_kobo, verified_currency, provider_verified_at,
                verification_source, provider_payload_hash,
                operation_idempotency_key, event_idempotency_key,
                actor, actor_role, note, metadata
            ) VALUES (
                p_case_id, p_event_type, v_case_status, v_case_status,
                v_tranche_key, p_tranche_amount_kobo, p_retry_attempt,
                v_prov_ref, p_provider_refund_id, v_prov_status,
                p_verified_amount_kobo, v_ver_curr, p_provider_verified_at,
                v_ver_src, v_hash,
                v_op_idem, v_ev_idem,
                v_actor, v_role, v_note, v_meta
            )
            RETURNING id INTO v_new_ev_id;

            SELECT c.cumulative_refunded_kobo INTO v_new_cum_kobo
            FROM %I.payment_refund_cases c
            WHERE c.id = p_case_id;

            recorded := TRUE;
            replayed := FALSE;
            event_id := v_new_ev_id;
            cumulative_refunded_kobo := v_new_cum_kobo;
            RETURN NEXT;
        END;
        $body$;
    $fn$, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema, v_schema);
END $$;

-- ============================================================================
-- 10. DEFAULT-DENY RLS & OBJECT-LEVEL PRIVILEGE RESTRICTIONS (LOCAL TO 040)
-- ============================================================================
-- Note: Runtime role SELECT grants, RLS policies, and schema-wide privilege
-- hardening belong strictly to Checkpoint 4 DBA setup.
DO $$
DECLARE
    v_schema TEXT := pg_catalog.current_schema();
BEGIN
    EXECUTE pg_catalog.format('REVOKE ALL ON %I.payment_refund_cases, %I.payment_refund_events FROM PUBLIC', v_schema, v_schema);
    EXECUTE pg_catalog.format('REVOKE ALL ON SEQUENCE %I.payment_refund_cases_id_seq, %I.payment_refund_events_id_seq FROM PUBLIC', v_schema, v_schema);

    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'anon') THEN
        EXECUTE pg_catalog.format('REVOKE ALL ON %I.payment_refund_cases, %I.payment_refund_events FROM anon', v_schema, v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON SEQUENCE %I.payment_refund_cases_id_seq, %I.payment_refund_events_id_seq FROM anon', v_schema, v_schema);
    END IF;
    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'authenticated') THEN
        EXECUTE pg_catalog.format('REVOKE ALL ON %I.payment_refund_cases, %I.payment_refund_events FROM authenticated', v_schema, v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON SEQUENCE %I.payment_refund_cases_id_seq, %I.payment_refund_events_id_seq FROM authenticated', v_schema, v_schema);
    END IF;

    EXECUTE pg_catalog.format('ALTER TABLE %I.payment_refund_cases ENABLE ROW LEVEL SECURITY', v_schema);
    EXECUTE pg_catalog.format('ALTER TABLE %I.payment_refund_events ENABLE ROW LEVEL SECURITY', v_schema);

    EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.try_extract_nonneg_bigint(JSONB, TEXT) FROM PUBLIC', v_schema);
    EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.fn_verified_refundable_gross_kobo(BIGINT) FROM PUBLIC', v_schema);
    EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.payment_refund_events_immutable() FROM PUBLIC', v_schema);
    EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.trg_payment_refund_cases_protect() FROM PUBLIC', v_schema);
    EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.trg_payment_refund_events_block_closed_tranches() FROM PUBLIC', v_schema);
    EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.trg_payment_refund_events_reconcile_case() FROM PUBLIC', v_schema);
    EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.fn_create_refund_case(BIGINT, VARCHAR, VARCHAR, VARCHAR, BIGINT, BIGINT, BIGINT, BIGINT, VARCHAR, VARCHAR, TIMESTAMPTZ, CHAR, TEXT, VARCHAR, VARCHAR, JSONB) FROM PUBLIC', v_schema);
    EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.fn_transition_refund_case(BIGINT, VARCHAR, VARCHAR, VARCHAR, VARCHAR, TIMESTAMPTZ, CHAR, VARCHAR, VARCHAR, TEXT, JSONB) FROM PUBLIC', v_schema);
    EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.fn_record_refund_tranche_event(BIGINT, VARCHAR, VARCHAR, BIGINT, INTEGER, VARCHAR, VARCHAR, VARCHAR, BIGINT, VARCHAR, BIGINT, VARCHAR, TIMESTAMPTZ, VARCHAR, CHAR, VARCHAR, VARCHAR, TEXT, JSONB) FROM PUBLIC', v_schema);

    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'anon') THEN
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.try_extract_nonneg_bigint(JSONB, TEXT) FROM anon', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.fn_verified_refundable_gross_kobo(BIGINT) FROM anon', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.payment_refund_events_immutable() FROM anon', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.trg_payment_refund_cases_protect() FROM anon', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.trg_payment_refund_events_block_closed_tranches() FROM anon', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.trg_payment_refund_events_reconcile_case() FROM anon', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.fn_create_refund_case(BIGINT, VARCHAR, VARCHAR, VARCHAR, BIGINT, BIGINT, BIGINT, BIGINT, VARCHAR, VARCHAR, TIMESTAMPTZ, CHAR, TEXT, VARCHAR, VARCHAR, JSONB) FROM anon', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.fn_transition_refund_case(BIGINT, VARCHAR, VARCHAR, VARCHAR, VARCHAR, TIMESTAMPTZ, CHAR, VARCHAR, VARCHAR, TEXT, JSONB) FROM anon', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.fn_record_refund_tranche_event(BIGINT, VARCHAR, VARCHAR, BIGINT, INTEGER, VARCHAR, VARCHAR, VARCHAR, BIGINT, VARCHAR, BIGINT, VARCHAR, TIMESTAMPTZ, VARCHAR, CHAR, VARCHAR, VARCHAR, TEXT, JSONB) FROM anon', v_schema);
    END IF;
    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'authenticated') THEN
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.try_extract_nonneg_bigint(JSONB, TEXT) FROM authenticated', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.fn_verified_refundable_gross_kobo(BIGINT) FROM authenticated', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.payment_refund_events_immutable() FROM authenticated', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.trg_payment_refund_cases_protect() FROM authenticated', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.trg_payment_refund_events_block_closed_tranches() FROM authenticated', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.trg_payment_refund_events_reconcile_case() FROM authenticated', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.fn_create_refund_case(BIGINT, VARCHAR, VARCHAR, VARCHAR, BIGINT, BIGINT, BIGINT, BIGINT, VARCHAR, VARCHAR, TIMESTAMPTZ, CHAR, TEXT, VARCHAR, VARCHAR, JSONB) FROM authenticated', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.fn_transition_refund_case(BIGINT, VARCHAR, VARCHAR, VARCHAR, VARCHAR, TIMESTAMPTZ, CHAR, VARCHAR, VARCHAR, TEXT, JSONB) FROM authenticated', v_schema);
        EXECUTE pg_catalog.format('REVOKE ALL ON FUNCTION %I.fn_record_refund_tranche_event(BIGINT, VARCHAR, VARCHAR, BIGINT, INTEGER, VARCHAR, VARCHAR, VARCHAR, BIGINT, VARCHAR, BIGINT, VARCHAR, TIMESTAMPTZ, VARCHAR, CHAR, VARCHAR, VARCHAR, TEXT, JSONB) FROM authenticated', v_schema);
    END IF;
END $$;
