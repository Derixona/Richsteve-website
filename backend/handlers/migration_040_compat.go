package handlers

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"

	"school-backend/services"
)

var migration040Active atomic.Bool

// SetMigration040Active allows tests to explicitly enable or disable migration 040 behavior.
func SetMigration040Active(active bool) {
	migration040Active.Store(active)
	services.SetMigration040Active(active)
}

func isMigration040Applied(_ *sql.DB) bool {
	return migration040Active.Load()
}

const migration040Version = "040_payment_lease_fencing_and_refund_states.sql"

// migration040RequiredIndexMethod is the access method every required index
// must use. Migration 040 creates only btree indexes; checking the method
// prevents a same-named non-btree index from satisfying the structural checks.
const migration040RequiredIndexMethod = "btree"

const migration040LedgerQuery = `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`

const migration040ColumnsQuery = `
	SELECT c.relname,
	       a.attname,
	       pg_catalog.format_type(a.atttypid, a.atttypmod),
	       a.attnotnull,
	       a.atthasdef,
	       COALESCE(pg_catalog.pg_get_expr(d.adbin, d.adrelid), '')
	FROM pg_catalog.pg_attribute a
	JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
	JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
	LEFT JOIN pg_catalog.pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
	WHERE n.nspname = pg_catalog.current_schema()
	  AND c.relname IN ('fee_structures', 'payments', 'payment_refund_cases', 'payment_refund_events')
	  AND a.attnum > 0
	  AND NOT a.attisdropped
`

// One row per index key position. The key expression is returned by
// pg_get_indexdef so simple columns and expression keys are verified as they
// are actually stored, rather than by searching the whole index definition for
// convenient substrings.
const migration040IndexesQuery = `
	SELECT tbl.relname,
	       idx.relname,
	       i.indisunique,
	       i.indisvalid,
	       i.indisready,
	       i.indislive,
	       am.amname,
	       k.ord::integer,
	       pg_catalog.pg_get_indexdef(i.indexrelid, k.ord::integer, false),
	       (i.indoption[(k.ord - 1)::integer] & 1) <> 0,
	       COALESCE(pg_catalog.pg_get_expr(i.indpred, i.indrelid), '')
	FROM pg_catalog.pg_index i
	JOIN pg_catalog.pg_class tbl ON tbl.oid = i.indrelid
	JOIN pg_catalog.pg_class idx ON idx.oid = i.indexrelid
	JOIN pg_catalog.pg_namespace n ON n.oid = tbl.relnamespace
	JOIN pg_catalog.pg_am am ON am.oid = idx.relam
	CROSS JOIN LATERAL pg_catalog.generate_series(1, i.indnkeyatts::integer) AS k(ord)
	WHERE n.nspname = pg_catalog.current_schema()
	  AND tbl.relname IN ('fee_structures', 'payments', 'payment_refund_cases', 'payment_refund_events')
	ORDER BY tbl.relname, idx.relname, k.ord
`

const migration040ConstraintsQuery = `
	SELECT rel.relname,
	       c.conname,
	       c.contype::text,
	       c.convalidated,
	       pg_catalog.pg_get_constraintdef(c.oid),
	       COALESCE(frel.relname, ''),
	       COALESCE(fn.nspname = pg_catalog.current_schema(), false),
	       COALESCE((
	           SELECT pg_catalog.string_agg(a.attname, ',' ORDER BY k.ord)
	           FROM pg_catalog.unnest(c.conkey) WITH ORDINALITY AS k(attnum, ord)
	           JOIN pg_catalog.pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.attnum
	       ), ''),
	       COALESCE((
	           SELECT pg_catalog.string_agg(a.attname, ',' ORDER BY k.ord)
	           FROM pg_catalog.unnest(c.confkey) WITH ORDINALITY AS k(attnum, ord)
	           JOIN pg_catalog.pg_attribute a ON a.attrelid = c.confrelid AND a.attnum = k.attnum
	       ), ''),
	       COALESCE(NULLIF(pg_catalog.btrim(c.confdeltype::text), ''), '')
	FROM pg_catalog.pg_constraint c
	JOIN pg_catalog.pg_class rel ON rel.oid = c.conrelid
	JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
	LEFT JOIN pg_catalog.pg_class frel ON frel.oid = c.confrelid
	LEFT JOIN pg_catalog.pg_namespace fn ON fn.oid = frel.relnamespace
	WHERE n.nspname = pg_catalog.current_schema()
	  AND rel.relname IN ('fee_structures', 'payments', 'payment_settlements', 'payment_refund_cases', 'payment_refund_events')
	  AND c.contype IN ('c', 'p', 'f')
`

const migration040TriggersQuery = `
	SELECT c.relname,
	       t.tgname,
	       p.proname,
	       COALESCE(fn.nspname = pg_catalog.current_schema(), false),
	       t.tgtype,
	       COALESCE(t.tgattr::text, ''),
	       COALESCE(pg_catalog.pg_get_expr(t.tgqual, t.tgrelid), ''),
	       t.tgenabled
	FROM pg_catalog.pg_trigger t
	JOIN pg_catalog.pg_class c ON c.oid = t.tgrelid
	JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
	JOIN pg_catalog.pg_proc p ON p.oid = t.tgfoid
	JOIN pg_catalog.pg_namespace fn ON fn.oid = p.pronamespace
	WHERE n.nspname = pg_catalog.current_schema()
	  AND c.relname IN ('payment_refund_cases', 'payment_refund_events')
	  AND NOT t.tgisinternal
`

// proconfig is an array of name=value settings. chr(31) (unit separator) is
// used so a search_path value containing commas is preserved as one element.
const migration040FunctionsQuery = `
	SELECT p.proname,
	       pg_catalog.pg_get_function_identity_arguments(p.oid),
	       p.prosecdef,
	       p.prokind::text,
	       pg_catalog.format_type(p.prorettype, NULL),
	       p.proretset,
	       COALESCE(pg_catalog.array_to_string(p.proconfig, pg_catalog.chr(31)), '')
	FROM pg_catalog.pg_proc p
	JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
	WHERE n.nspname = pg_catalog.current_schema()
`

const migration040RLSQuery = `
	SELECT c.relname, c.relrowsecurity, c.relforcerowsecurity
	FROM pg_catalog.pg_class c
	JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
	WHERE n.nspname = pg_catalog.current_schema()
	  AND c.relname IN ('payment_refund_cases', 'payment_refund_events')
`

type requiredMigrationColumn struct {
	table             string
	column            string
	dataType          string
	notNull           bool
	hasDefault        bool
	defaultExpression string // canonical expression; empty for serial sequence defaults
	sequenceName      string // non-empty for BIGSERIAL-backed IDs
}

type requiredMigrationIndex struct {
	table      string
	name       string
	unique     bool
	keys       []string
	descending []bool
	predicate  string
}

type requiredMigrationConstraint struct {
	table      string
	name       string
	definition string
}

type requiredMigrationKeyConstraint struct {
	table            string
	name             string
	kind             string // "p" or "f"
	columns          []string
	refTable         string
	refColumns       []string
	onDelete         string // PostgreSQL confdeltype: "r" = RESTRICT
	refSchemaCurrent bool
}

type requiredMigrationTrigger struct {
	table    string
	name     string
	function string
	tgtype   int
	tgattr   string // expected UPDATE OF column list ("" means no column list)
	when     string // expected WHEN expression ("" means no WHEN clause)
}

type requiredMigrationFunction struct {
	name                 string
	identityArguments    string // normalized: lowercase, whitespace removed
	securityDefiner      bool
	prokind              string
	returnType           string
	returnsSet           bool
	requirePgCatalogPath bool
}

var migration040RequiredColumns = []requiredMigrationColumn{
	// Migration 040 additions to fee_structures.
	{"fee_structures", "is_active", "boolean", true, true, "true", ""},

	// Migration 040 additions to payments, plus the init_state type change.
	// Columns introduced by 038/039 are verified by their own fail-closed startup
	// checks and are not duplicated here; this manifest covers every column added
	// or altered by 040 and every refund-table column used by its functions.
	{"payments", "init_state", "character varying(30)", false, false, "", ""},
	{"payments", "init_lease_token", "character varying(64)", false, false, "", ""},
	{"payments", "allocated_principal_kobo", "bigint", true, true, "0", ""},
	{"payments", "excess_amount_kobo", "bigint", true, true, "0", ""},
	{"payments", "principal_allocation_status", "character varying(40)", true, true, "'unallocated'", ""},
	{"payments", "manual_review_reason", "text", false, false, "", ""},

	// payment_refund_cases: every column the table and functions require.
	{"payment_refund_cases", "id", "bigint", true, true, "", "payment_refund_cases_id_seq"},
	{"payment_refund_cases", "payment_id", "bigint", true, false, "", ""},
	{"payment_refund_cases", "case_sequence", "integer", true, false, "", ""},
	{"payment_refund_cases", "payment_reference", "character varying(100)", true, false, "", ""},
	{"payment_refund_cases", "case_type", "character varying(30)", true, false, "", ""},
	{"payment_refund_cases", "status", "character varying(30)", true, false, "", ""},
	{"payment_refund_cases", "split_classification", "character varying(30)", true, false, "", ""},
	{"payment_refund_cases", "refund_amount_kobo", "bigint", true, false, "", ""},
	{"payment_refund_cases", "cumulative_refunded_kobo", "bigint", true, true, "0", ""},
	{"payment_refund_cases", "principal_refund_kobo", "bigint", false, false, "", ""},
	{"payment_refund_cases", "charges_refund_kobo", "bigint", false, false, "", ""},
	{"payment_refund_cases", "unclassified_refund_kobo", "bigint", false, false, "", ""},
	{"payment_refund_cases", "provider_refund_ref", "character varying(120)", false, false, "", ""},
	{"payment_refund_cases", "provider_dispute_ref", "character varying(120)", false, false, "", ""},
	{"payment_refund_cases", "dispute_verification_source", "character varying(40)", false, false, "", ""},
	{"payment_refund_cases", "dispute_verified_at", "timestamp with time zone", false, false, "", ""},
	{"payment_refund_cases", "dispute_payload_hash", "character(64)", false, false, "", ""},
	{"payment_refund_cases", "reason", "text", true, true, "''", ""},
	{"payment_refund_cases", "created_by", "character varying(128)", true, false, "", ""},
	{"payment_refund_cases", "updated_by", "character varying(128)", true, true, "''", ""},
	{"payment_refund_cases", "created_at", "timestamp with time zone", true, true, "now()", ""},
	{"payment_refund_cases", "updated_at", "timestamp with time zone", true, true, "now()", ""},

	// payment_refund_events: every column the table and functions require.
	{"payment_refund_events", "id", "bigint", true, true, "", "payment_refund_events_id_seq"},
	{"payment_refund_events", "refund_case_id", "bigint", true, false, "", ""},
	{"payment_refund_events", "event_type", "character varying(40)", true, false, "", ""},
	{"payment_refund_events", "previous_status", "character varying(30)", false, false, "", ""},
	{"payment_refund_events", "new_status", "character varying(30)", true, false, "", ""},
	{"payment_refund_events", "tranche_key", "character varying(80)", false, false, "", ""},
	{"payment_refund_events", "tranche_amount_kobo", "bigint", false, false, "", ""},
	{"payment_refund_events", "retry_attempt", "integer", false, false, "", ""},
	{"payment_refund_events", "provider_refund_ref", "character varying(120)", false, false, "", ""},
	{"payment_refund_events", "provider_refund_id", "bigint", false, false, "", ""},
	{"payment_refund_events", "provider_status", "character varying(30)", false, false, "", ""},
	{"payment_refund_events", "verified_amount_kobo", "bigint", false, false, "", ""},
	{"payment_refund_events", "verified_currency", "character varying(10)", false, false, "", ""},
	{"payment_refund_events", "provider_verified_at", "timestamp with time zone", false, false, "", ""},
	{"payment_refund_events", "verification_source", "character varying(40)", false, false, "", ""},
	{"payment_refund_events", "provider_payload_hash", "character(64)", false, false, "", ""},
	{"payment_refund_events", "operation_idempotency_key", "character varying(128)", false, false, "", ""},
	{"payment_refund_events", "event_idempotency_key", "character varying(128)", false, false, "", ""},
	{"payment_refund_events", "actor", "character varying(128)", true, false, "", ""},
	{"payment_refund_events", "actor_role", "character varying(30)", true, true, "'system'", ""},
	{"payment_refund_events", "note", "text", true, true, "''", ""},
	{"payment_refund_events", "metadata", "jsonb", true, true, "'{}'", ""},
	{"payment_refund_events", "created_at", "timestamp with time zone", true, true, "now()", ""},
}

var migration040RequiredIndexes = []requiredMigrationIndex{
	{
		"fee_structures", "idx_fee_structures_active_unique_normalized", true,
		[]string{"class_id", "session_id", "term_id", "lower(btrim(fee_type))"},
		[]bool{false, false, false, false},
		"is_active = true",
	},
	{
		"fee_structures", "idx_fee_structures_scope_lookup", false,
		[]string{"class_id", "session_id", "term_id", "lower(btrim(fee_type))", "is_active"},
		[]bool{false, false, false, false, false},
		"",
	},
	{
		"payments", "idx_payments_active_init_scope", true,
		[]string{"student_id", "academic_session_id", "term_id", "lower(btrim(fee_type))"},
		[]bool{false, false, false, false},
		"init_state IN ('initializing','ready','init_uncertain','manual_review_required') AND payment_status IN ('pending','abandoned') AND academic_session_id IS NOT NULL AND term_id IS NOT NULL",
	},
	{
		"payments", "idx_payments_scope_init_state", false,
		[]string{"student_id", "academic_session_id", "term_id", "lower(btrim(fee_type))", "id"},
		[]bool{false, false, false, false, true},
		"",
	},
	{
		"payment_refund_cases", "idx_payment_refund_cases_active_payment", true,
		[]string{"payment_id"},
		[]bool{false},
		"status NOT IN ('refund_confirmed','refund_partially_confirmed','resolved_no_refund')",
	},
	{
		"payment_refund_cases", "idx_payment_refund_cases_payment_seq", true,
		[]string{"payment_id", "case_sequence"},
		[]bool{false, false},
		"",
	},
	{
		"payment_refund_cases", "idx_payment_refund_cases_status", false,
		[]string{"status", "updated_at"},
		[]bool{false, true},
		"",
	},
	{
		"payment_refund_events", "idx_payment_refund_events_case", false,
		[]string{"refund_case_id", "id"},
		[]bool{false, false},
		"",
	},
	{
		"payment_refund_events", "idx_refund_events_op_submitted_unique", true,
		[]string{"refund_case_id", "operation_idempotency_key"},
		[]bool{false, false},
		"event_type = 'tranche_submitted' AND operation_idempotency_key IS NOT NULL",
	},
	{
		"payment_refund_events", "idx_refund_events_op_retry_attempt", true,
		[]string{"refund_case_id", "operation_idempotency_key", "retry_attempt"},
		[]bool{false, false, false},
		"event_type = 'tranche_retried' AND operation_idempotency_key IS NOT NULL",
	},
	{
		"payment_refund_events", "idx_refund_events_op_terminal_outcome", true,
		[]string{"refund_case_id", "operation_idempotency_key"},
		[]bool{false, false},
		"event_type IN ('tranche_confirmed','tranche_failed') AND operation_idempotency_key IS NOT NULL",
	},
	{
		"payment_refund_events", "idx_refund_events_event_idem", true,
		[]string{"refund_case_id", "event_idempotency_key"},
		[]bool{false, false},
		"event_idempotency_key IS NOT NULL AND btrim(event_idempotency_key) <> ''",
	},
	{
		"payment_refund_events", "idx_refund_events_confirmed_provider_ref", true,
		[]string{"provider_refund_ref"},
		[]bool{false},
		"event_type = 'tranche_confirmed' AND provider_refund_ref IS NOT NULL",
	},
	{
		"payment_refund_events", "idx_refund_events_confirmed_tranche_key", true,
		[]string{"refund_case_id", "tranche_key"},
		[]bool{false, false},
		"event_type = 'tranche_confirmed' AND tranche_key IS NOT NULL",
	},
}

var migration040RequiredConstraints = []requiredMigrationConstraint{
	{
		"fee_structures", "chk_fee_structures_fee_type_ascii",
		"fee_type IS NOT NULL AND btrim(fee_type) <> '' AND fee_type ~ '^[A-Za-z0-9](?:[A-Za-z0-9._-]| [A-Za-z0-9._-])*$' AND char_length(fee_type) <= 100",
	},
	{
		"payments", "chk_payments_init_state",
		"init_state IS NULL OR init_state IN ('initializing', 'ready', 'init_failed', 'init_uncertain', 'superseded', 'manual_review_required')",
	},
	{
		"payments", "chk_payments_alloc_non_negative",
		"allocated_principal_kobo >= 0 AND excess_amount_kobo >= 0",
	},
	{
		"payments", "chk_payments_alloc_status",
		"principal_allocation_status IN ('unallocated', 'verified_awaiting_approval', 'reconstructed_awaiting_approval', 'allocated_verified', 'reconstructed_verified', 'manual_reconciliation_required', 'rejected_no_allocation')",
	},
	{
		"payment_settlements", "chk_payment_settlements_status",
		"settlement_status IN ('pending', 'processing', 'settled', 'failed', 'refunded', 'partially_refunded', 'disputed')",
	},
	{
		"payment_refund_cases", "chk_payment_refund_cases_split_math",
		"(split_classification = 'verified_split' AND principal_refund_kobo IS NOT NULL AND principal_refund_kobo >= 0 AND charges_refund_kobo IS NOT NULL AND charges_refund_kobo >= 0 AND unclassified_refund_kobo IS NULL AND principal_refund_kobo::NUMERIC + charges_refund_kobo::NUMERIC = refund_amount_kobo::NUMERIC) OR (split_classification = 'unclassified_legacy' AND principal_refund_kobo IS NULL AND charges_refund_kobo IS NULL AND unclassified_refund_kobo IS NOT NULL AND unclassified_refund_kobo = refund_amount_kobo)",
	},
	{
		"payment_refund_cases", "chk_payment_refund_cases_dispute_evidence",
		"(case_type <> 'provider_dispute' AND status <> 'disputed' AND provider_dispute_ref IS NULL AND dispute_verification_source IS NULL AND dispute_verified_at IS NULL AND dispute_payload_hash IS NULL) OR (provider_dispute_ref IS NOT NULL AND btrim(provider_dispute_ref) <> '' AND dispute_verification_source IS NOT NULL AND dispute_verification_source IN ('paystack_dispute_webhook', 'paystack_dispute_fetch') AND dispute_verified_at IS NOT NULL AND dispute_payload_hash IS NOT NULL AND dispute_payload_hash ~ '^[0-9a-f]{64}$')",
	},
	{
		"payment_refund_events", "chk_refund_events_status_pairing",
		"(event_type = 'case_created' AND previous_status IS NULL) OR (event_type = 'case_status_changed' AND previous_status IS NOT NULL AND previous_status <> new_status) OR (event_type = 'rejected_transition' AND previous_status IS NOT NULL) OR (event_type IN ('duplicate_replayed', 'dispute_updated', 'tranche_submitted', 'tranche_retried', 'tranche_confirmed', 'tranche_failed') AND previous_status IS NOT NULL AND previous_status = new_status)",
	},
	{
		"payment_refund_events", "chk_refund_events_tranche_fields",
		"(event_type IN ('tranche_submitted', 'tranche_retried', 'tranche_confirmed', 'tranche_failed') AND tranche_key IS NOT NULL AND btrim(tranche_key) <> '' AND tranche_amount_kobo IS NOT NULL AND tranche_amount_kobo > 0 AND operation_idempotency_key IS NOT NULL AND btrim(operation_idempotency_key) <> '' AND event_idempotency_key IS NOT NULL AND btrim(event_idempotency_key) <> '' AND ((event_type = 'tranche_retried' AND retry_attempt IS NOT NULL) OR (event_type <> 'tranche_retried' AND retry_attempt IS NULL))) OR (event_type NOT IN ('tranche_submitted', 'tranche_retried', 'tranche_confirmed', 'tranche_failed') AND tranche_key IS NULL AND tranche_amount_kobo IS NULL AND retry_attempt IS NULL AND operation_idempotency_key IS NULL AND provider_refund_ref IS NULL AND provider_refund_id IS NULL AND provider_status IS NULL AND verified_amount_kobo IS NULL AND verified_currency IS NULL AND provider_verified_at IS NULL AND verification_source IS NULL AND provider_payload_hash IS NULL)",
	},
	{
		"payment_refund_events", "chk_refund_events_confirmed_evidence",
		"event_type <> 'tranche_confirmed' OR (provider_refund_ref IS NOT NULL AND btrim(provider_refund_ref) <> '' AND provider_refund_id IS NOT NULL AND provider_refund_id > 0 AND provider_status IS NOT NULL AND provider_status = 'processed' AND verified_amount_kobo IS NOT NULL AND verified_amount_kobo = tranche_amount_kobo AND verified_currency IS NOT NULL AND upper(btrim(verified_currency)) = 'NGN' AND provider_verified_at IS NOT NULL AND verification_source IS NOT NULL AND verification_source IN ('paystack_refund_fetch', 'paystack_refund_list') AND provider_payload_hash IS NOT NULL AND provider_payload_hash ~ '^[0-9a-f]{64}$')",
	},
	// Inline column CHECK constraints from the Migration 040 CREATE TABLE
	// statements. PostgreSQL names these <table>_<column>_check. They enforce
	// the refund lifecycle ranges and enumerations at the column level.
	{
		"payment_refund_cases", "payment_refund_cases_case_sequence_check",
		"case_sequence > 0",
	},
	{
		"payment_refund_cases", "payment_refund_cases_case_type_check",
		"case_type IN ('duplicate_payment', 'excess_overpayment', 'rejected_settled_payment', 'provider_dispute')",
	},
	{
		"payment_refund_cases", "payment_refund_cases_status_check",
		"status IN ('excess_identified', 'manual_review_required', 'refund_requested', 'refund_processing', 'disputed', 'refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund')",
	},
	{
		"payment_refund_cases", "payment_refund_cases_split_classification_check",
		"split_classification IN ('verified_split', 'unclassified_legacy')",
	},
	{
		"payment_refund_cases", "payment_refund_cases_refund_amount_kobo_check",
		"refund_amount_kobo > 0",
	},
	{
		"payment_refund_cases", "payment_refund_cases_cumulative_refunded_kobo_check",
		"cumulative_refunded_kobo >= 0 AND cumulative_refunded_kobo <= refund_amount_kobo",
	},
	{
		"payment_refund_cases", "payment_refund_cases_created_by_check",
		"btrim(created_by) <> ''",
	},
	{
		"payment_refund_events", "payment_refund_events_event_type_check",
		"event_type IN ('case_created', 'case_status_changed', 'duplicate_replayed', 'dispute_updated', 'rejected_transition', 'tranche_submitted', 'tranche_retried', 'tranche_confirmed', 'tranche_failed')",
	},
	{
		"payment_refund_events", "payment_refund_events_previous_status_check",
		"previous_status IS NULL OR previous_status IN ('excess_identified', 'manual_review_required', 'refund_requested', 'refund_processing', 'disputed', 'refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund')",
	},
	{
		"payment_refund_events", "payment_refund_events_new_status_check",
		"new_status IN ('excess_identified', 'manual_review_required', 'refund_requested', 'refund_processing', 'disputed', 'refund_confirmed', 'refund_partially_confirmed', 'resolved_no_refund')",
	},
	{
		"payment_refund_events", "payment_refund_events_tranche_amount_kobo_check",
		"tranche_amount_kobo IS NULL OR tranche_amount_kobo > 0",
	},
	{
		"payment_refund_events", "payment_refund_events_retry_attempt_check",
		"retry_attempt IS NULL OR retry_attempt > 0",
	},
	{
		"payment_refund_events", "payment_refund_events_provider_refund_id_check",
		"provider_refund_id IS NULL OR provider_refund_id > 0",
	},
	{
		"payment_refund_events", "payment_refund_events_verified_amount_kobo_check",
		"verified_amount_kobo IS NULL OR verified_amount_kobo > 0",
	},
	{
		"payment_refund_events", "payment_refund_events_actor_check",
		"btrim(actor) <> ''",
	},
}

var migration040RequiredKeyConstraints = []requiredMigrationKeyConstraint{
	{"payment_refund_cases", "payment_refund_cases_pkey", "p", []string{"id"}, "", nil, "", false},
	{"payment_refund_cases", "payment_refund_cases_payment_id_fkey", "f", []string{"payment_id"}, "payments", []string{"id"}, "r", true},
	{"payment_refund_events", "payment_refund_events_pkey", "p", []string{"id"}, "", nil, "", false},
	{"payment_refund_events", "payment_refund_events_refund_case_id_fkey", "f", []string{"refund_case_id"}, "payment_refund_cases", []string{"id"}, "r", true},
}

var migration040RequiredTriggers = []requiredMigrationTrigger{
	{"payment_refund_events", "trg_payment_refund_events_immutable", "payment_refund_events_immutable", 27, "", ""},
	{"payment_refund_cases", "trg_payment_refund_cases_protect", "trg_payment_refund_cases_protect", 23, "", ""},
	{"payment_refund_events", "trg_payment_refund_events_block_closed_tranches", "trg_payment_refund_events_block_closed_tranches", 7, "", ""},
	{"payment_refund_events", "trg_payment_refund_events_reconcile_case", "trg_payment_refund_events_reconcile_case", 5, "", "new.event_type = 'tranche_confirmed'"},
}

var migration040RequiredFunctions = []requiredMigrationFunction{
	{"try_extract_nonneg_bigint", "jsonb,text", false, "f", "bigint", false, true},
	{"fn_verified_refundable_gross_kobo", "bigint", false, "f", "bigint", false, true},
	{"fn_create_refund_case", "bigint,charactervarying,charactervarying,charactervarying,bigint,bigint,bigint,bigint,charactervarying,charactervarying,timestampwithtimezone,character,text,charactervarying,charactervarying,jsonb", true, "f", "record", true, true},
	{"fn_transition_refund_case", "bigint,charactervarying,charactervarying,charactervarying,charactervarying,timestampwithtimezone,character,charactervarying,charactervarying,text,jsonb", true, "f", "record", true, true},
	{"fn_record_refund_tranche_event", "bigint,charactervarying,charactervarying,bigint,integer,charactervarying,charactervarying,charactervarying,bigint,charactervarying,bigint,charactervarying,timestampwithtimezone,charactervarying,character,charactervarying,charactervarying,text,jsonb", true, "f", "record", true, true},
	{"payment_refund_events_immutable", "", false, "f", "trigger", false, true},
	{"trg_payment_refund_cases_protect", "", false, "f", "trigger", false, true},
	{"trg_payment_refund_events_block_closed_tranches", "", false, "f", "trigger", false, true},
	{"trg_payment_refund_events_reconcile_case", "", true, "f", "trigger", false, true},
}

// InitMigration040Check verifies on startup that Migration 040 is recorded in
// the exact ledger version and that the required payment/refund schema objects
// are present and semantically compatible. It is read-only and never runs
// migrations or DDL.
func InitMigration040Check(db *sql.DB) error {
	SetMigration040Active(false)
	if db == nil {
		return errors.New("migration 040 compatibility check failed: database handle is nil")
	}

	var applied bool
	if err := db.QueryRow(migration040LedgerQuery, migration040Version).Scan(&applied); err != nil {
		return fmt.Errorf("migration %s compatibility check failed reading schema_migrations: %w", migration040Version, err)
	}
	if !applied {
		return fmt.Errorf("migration %s is not recorded as applied; run ./school-backend -migrate before starting", migration040Version)
	}

	var missing []string
	if err := verifyMigration040Columns(db, &missing); err != nil {
		return err
	}
	if err := verifyMigration040Indexes(db, &missing); err != nil {
		return err
	}
	if err := verifyMigration040Constraints(db, &missing); err != nil {
		return err
	}
	if err := verifyMigration040Triggers(db, &missing); err != nil {
		return err
	}
	if err := verifyMigration040Functions(db, &missing); err != nil {
		return err
	}
	if err := verifyMigration040RLS(db, &missing); err != nil {
		return err
	}

	if len(missing) > 0 {
		return fmt.Errorf("migration %s compatibility check failed: missing or incompatible %s", migration040Version, strings.Join(missing, "; "))
	}
	SetMigration040Active(true)
	return nil
}

func verifyMigration040Columns(db *sql.DB, missing *[]string) error {
	rows, err := db.Query(migration040ColumnsQuery)
	if err != nil {
		return fmt.Errorf("migration %s compatibility check failed inspecting columns: %w", migration040Version, err)
	}
	defer rows.Close()

	type columnState struct {
		dataType   string
		notNull    bool
		hasDefault bool
		defaultDef string
	}
	present := make(map[string]columnState)
	for rows.Next() {
		var (
			table, column, dataType string
			notNull, hasDefault     bool
			defaultDef              string
		)
		if err := rows.Scan(&table, &column, &dataType, &notNull, &hasDefault, &defaultDef); err != nil {
			return fmt.Errorf("migration %s compatibility check failed scanning columns: %w", migration040Version, err)
		}
		present[table+"."+column] = columnState{
			dataType:   dataType,
			notNull:    notNull,
			hasDefault: hasDefault,
			defaultDef: defaultDef,
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("migration %s compatibility check failed iterating columns: %w", migration040Version, err)
	}

	for _, req := range migration040RequiredColumns {
		key := req.table + "." + req.column
		state, ok := present[key]
		if !ok {
			*missing = append(*missing, "column "+key)
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(state.dataType), req.dataType) {
			*missing = append(*missing, fmt.Sprintf("column %s type %q (want %q)", key, state.dataType, req.dataType))
		}
		if state.notNull != req.notNull {
			if req.notNull {
				*missing = append(*missing, "column "+key+" must be NOT NULL")
			} else {
				*missing = append(*missing, "column "+key+" must be nullable")
			}
		}
		if state.hasDefault != req.hasDefault {
			if req.hasDefault {
				*missing = append(*missing, "column "+key+" must have a default")
			} else {
				*missing = append(*missing, "column "+key+" must not have a default")
			}
			continue
		}
		if !req.hasDefault {
			continue
		}
		if req.sequenceName != "" {
			if !sequenceDefaultMatches(state.defaultDef, req.sequenceName) {
				*missing = append(*missing, fmt.Sprintf("column %s default %q is not the expected sequence %s", key, state.defaultDef, req.sequenceName))
			}
			continue
		}
		if canonicalSQLExpression(state.defaultDef) != canonicalSQLExpression(req.defaultExpression) {
			*missing = append(*missing, fmt.Sprintf("column %s default %q (want %q)", key, state.defaultDef, req.defaultExpression))
		}
	}
	return nil
}

func verifyMigration040Indexes(db *sql.DB, missing *[]string) error {
	rows, err := db.Query(migration040IndexesQuery)
	if err != nil {
		return fmt.Errorf("migration %s compatibility check failed inspecting indexes: %w", migration040Version, err)
	}
	defer rows.Close()

	type indexState struct {
		unique     bool
		valid      bool
		ready      bool
		live       bool
		method     string
		keys       []string
		descending []bool
		predicate  string
	}
	present := make(map[string]indexState)
	for rows.Next() {
		var table, name, method, keyExpression, predicate string
		var unique, valid, ready, live, descending bool
		var ord int
		if err := rows.Scan(&table, &name, &unique, &valid, &ready, &live, &method, &ord, &keyExpression, &descending, &predicate); err != nil {
			return fmt.Errorf("migration %s compatibility check failed scanning indexes: %w", migration040Version, err)
		}
		key := table + "." + name
		state := present[key]
		if ord <= 0 {
			return fmt.Errorf("migration %s compatibility check failed: index %s returned an invalid key position %d", migration040Version, key, ord)
		}
		for len(state.keys) < ord {
			state.keys = append(state.keys, "")
			state.descending = append(state.descending, false)
		}
		state.keys[ord-1] = keyExpression
		state.descending[ord-1] = descending
		state.unique = unique
		state.valid = valid
		state.ready = ready
		state.live = live
		state.method = method
		state.predicate = predicate
		present[key] = state
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("migration %s compatibility check failed iterating indexes: %w", migration040Version, err)
	}

	for _, req := range migration040RequiredIndexes {
		key := req.table + "." + req.name
		state, ok := present[key]
		if !ok {
			*missing = append(*missing, "index "+key)
			continue
		}
		if state.unique != req.unique {
			*missing = append(*missing, fmt.Sprintf("index %s uniqueness is %v (want %v)", key, state.unique, req.unique))
		}
		if !state.valid || !state.ready || !state.live {
			*missing = append(*missing, fmt.Sprintf("index %s is not valid/ready/live (valid=%v ready=%v live=%v)", key, state.valid, state.ready, state.live))
		}
		// Every Migration 040 index is a btree index. A same-named index using a
		// different access method can otherwise satisfy the key/predicate checks
		// while providing different ordering and uniqueness semantics.
		if state.method != migration040RequiredIndexMethod {
			*missing = append(*missing, fmt.Sprintf("index %s access method is %q (want %q)", key, state.method, migration040RequiredIndexMethod))
		}
		if len(state.keys) != len(req.keys) {
			*missing = append(*missing, fmt.Sprintf("index %s has %d key columns (want %d)", key, len(state.keys), len(req.keys)))
		} else {
			for i, want := range req.keys {
				if canonicalIndexKey(state.keys[i]) != canonicalIndexKey(want) {
					*missing = append(*missing, fmt.Sprintf("index %s key %d is %q (want %q)", key, i+1, state.keys[i], want))
				}
			}
			for i, want := range req.descending {
				if state.descending[i] != want {
					*missing = append(*missing, fmt.Sprintf("index %s key %d descending is %v (want %v)", key, i+1, state.descending[i], want))
				}
			}
		}
		if canonicalSQLExpression(state.predicate) != canonicalSQLExpression(req.predicate) {
			*missing = append(*missing, fmt.Sprintf("index %s predicate is %q (want %q)", key, state.predicate, req.predicate))
		}
	}
	return nil
}

func verifyMigration040Constraints(db *sql.DB, missing *[]string) error {
	rows, err := db.Query(migration040ConstraintsQuery)
	if err != nil {
		return fmt.Errorf("migration %s compatibility check failed inspecting constraints: %w", migration040Version, err)
	}
	defer rows.Close()

	type constraintState struct {
		kind             string
		validated        bool
		definition       string
		refTable         string
		refSchemaCurrent bool
		columns          string
		refColumns       string
		onDelete         string
	}
	present := make(map[string]constraintState)
	for rows.Next() {
		var (
			table, name, kind, definition           string
			validated, refSchemaCurrent             bool
			refTable, columns, refColumns, onDelete string
		)
		if err := rows.Scan(&table, &name, &kind, &validated, &definition, &refTable, &refSchemaCurrent, &columns, &refColumns, &onDelete); err != nil {
			return fmt.Errorf("migration %s compatibility check failed scanning constraints: %w", migration040Version, err)
		}
		present[table+"."+name] = constraintState{
			kind:             kind,
			validated:        validated,
			definition:       definition,
			refTable:         refTable,
			refSchemaCurrent: refSchemaCurrent,
			columns:          columns,
			refColumns:       refColumns,
			onDelete:         onDelete,
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("migration %s compatibility check failed iterating constraints: %w", migration040Version, err)
	}

	for _, req := range migration040RequiredConstraints {
		key := req.table + "." + req.name
		state, ok := present[key]
		if !ok {
			*missing = append(*missing, "constraint "+key)
			continue
		}
		if state.kind != "c" {
			*missing = append(*missing, fmt.Sprintf("constraint %s kind is %q (want c)", key, state.kind))
		}
		if !state.validated {
			*missing = append(*missing, "constraint "+key+" is NOT VALID")
		}
		if canonicalConstraintDefinition(state.definition) != canonicalConstraintDefinition(req.definition) {
			*missing = append(*missing, fmt.Sprintf("constraint %s definition is %q (want %q)", key, state.definition, req.definition))
		}
	}

	for _, req := range migration040RequiredKeyConstraints {
		key := req.table + "." + req.name
		state, ok := present[key]
		if !ok {
			*missing = append(*missing, "constraint "+key)
			continue
		}
		if state.kind != req.kind {
			*missing = append(*missing, fmt.Sprintf("constraint %s kind is %q (want %q)", key, state.kind, req.kind))
		}
		if !state.validated {
			*missing = append(*missing, "constraint "+key+" is NOT VALID")
		}
		if state.columns != strings.Join(req.columns, ",") {
			*missing = append(*missing, fmt.Sprintf("constraint %s columns are %q (want %q)", key, state.columns, strings.Join(req.columns, ",")))
		}
		if state.refTable != req.refTable {
			*missing = append(*missing, fmt.Sprintf("constraint %s references table %q (want %q)", key, state.refTable, req.refTable))
		}
		if state.refColumns != strings.Join(req.refColumns, ",") {
			*missing = append(*missing, fmt.Sprintf("constraint %s referenced columns are %q (want %q)", key, state.refColumns, strings.Join(req.refColumns, ",")))
		}
		if state.onDelete != req.onDelete {
			*missing = append(*missing, fmt.Sprintf("constraint %s ON DELETE is %q (want %q)", key, state.onDelete, req.onDelete))
		}
		if state.refSchemaCurrent != req.refSchemaCurrent {
			*missing = append(*missing, fmt.Sprintf("constraint %s referenced schema current is %v (want %v)", key, state.refSchemaCurrent, req.refSchemaCurrent))
		}
	}
	return nil
}

func verifyMigration040Triggers(db *sql.DB, missing *[]string) error {
	rows, err := db.Query(migration040TriggersQuery)
	if err != nil {
		return fmt.Errorf("migration %s compatibility check failed inspecting triggers: %w", migration040Version, err)
	}
	defer rows.Close()

	type triggerState struct {
		function         string
		functionSchemaOK bool
		tgtype           int
		tgattr           string
		whenClause       string
		enabled          string
	}
	present := make(map[string]triggerState)
	for rows.Next() {
		var table, name, function, tgattr, whenClause, enabled string
		var functionSchemaOK bool
		var tgtype int
		if err := rows.Scan(&table, &name, &function, &functionSchemaOK, &tgtype, &tgattr, &whenClause, &enabled); err != nil {
			return fmt.Errorf("migration %s compatibility check failed scanning triggers: %w", migration040Version, err)
		}
		present[table+"."+name] = triggerState{
			function:         function,
			functionSchemaOK: functionSchemaOK,
			tgtype:           tgtype,
			tgattr:           tgattr,
			whenClause:       whenClause,
			enabled:          enabled,
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("migration %s compatibility check failed iterating triggers: %w", migration040Version, err)
	}

	for _, req := range migration040RequiredTriggers {
		key := req.table + "." + req.name
		state, ok := present[key]
		if !ok {
			*missing = append(*missing, "trigger "+key)
			continue
		}
		if state.function != req.function {
			*missing = append(*missing, fmt.Sprintf("trigger %s uses function %q (want %q)", key, state.function, req.function))
		}
		if !state.functionSchemaOK {
			*missing = append(*missing, "trigger "+key+" function is not in the current schema")
		}
		if state.tgtype != req.tgtype {
			*missing = append(*missing, fmt.Sprintf("trigger %s timing/event bits are %d (want %d)", key, state.tgtype, req.tgtype))
		}
		// An UPDATE OF column list narrows the event bits without changing
		// tgtype, so it must be checked separately.
		if state.tgattr != req.tgattr {
			*missing = append(*missing, fmt.Sprintf("trigger %s UPDATE OF columns are %q (want %q)", key, state.tgattr, req.tgattr))
		}
		if canonicalSQLExpression(state.whenClause) != canonicalSQLExpression(req.when) {
			*missing = append(*missing, fmt.Sprintf("trigger %s WHEN clause is %q (want %q)", key, state.whenClause, req.when))
		}
		if state.enabled != "O" && state.enabled != "A" {
			*missing = append(*missing, "trigger "+key+" is disabled")
		}
	}
	return nil
}

func verifyMigration040Functions(db *sql.DB, missing *[]string) error {
	rows, err := db.Query(migration040FunctionsQuery)
	if err != nil {
		return fmt.Errorf("migration %s compatibility check failed inspecting functions: %w", migration040Version, err)
	}
	defer rows.Close()

	type functionState struct {
		securityDefiner bool
		prokind         string
		returnType      string
		returnsSet      bool
		config          string
	}
	present := make(map[string]functionState)
	for rows.Next() {
		var name, identityArguments, prokind, returnType, config string
		var securityDefiner, returnsSet bool
		if err := rows.Scan(&name, &identityArguments, &securityDefiner, &prokind, &returnType, &returnsSet, &config); err != nil {
			return fmt.Errorf("migration %s compatibility check failed scanning functions: %w", migration040Version, err)
		}
		present[name+"("+normalizeFunctionArguments(identityArguments)+")"] = functionState{
			securityDefiner: securityDefiner,
			prokind:         prokind,
			returnType:      returnType,
			returnsSet:      returnsSet,
			config:          config,
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("migration %s compatibility check failed iterating functions: %w", migration040Version, err)
	}

	for _, req := range migration040RequiredFunctions {
		key := req.name + "(" + req.identityArguments + ")"
		state, ok := present[key]
		if !ok {
			*missing = append(*missing, "function "+key)
			continue
		}
		if state.securityDefiner != req.securityDefiner {
			*missing = append(*missing, fmt.Sprintf("function %s SECURITY DEFINER is %v (want %v)", key, state.securityDefiner, req.securityDefiner))
		}
		if state.prokind != req.prokind {
			*missing = append(*missing, fmt.Sprintf("function %s prokind is %q (want %q)", key, state.prokind, req.prokind))
		}
		if !strings.EqualFold(strings.TrimSpace(state.returnType), req.returnType) {
			*missing = append(*missing, fmt.Sprintf("function %s return type is %q (want %q)", key, state.returnType, req.returnType))
		}
		if state.returnsSet != req.returnsSet {
			*missing = append(*missing, fmt.Sprintf("function %s returns set is %v (want %v)", key, state.returnsSet, req.returnsSet))
		}
		if req.requirePgCatalogPath {
			value, count := functionSearchPath(state.config)
			if count != 1 || value != "pg_catalog" {
				*missing = append(*missing, fmt.Sprintf("function %s search_path must be exactly pg_catalog (got %d search_path entries, value %q)", key, count, value))
			}
		}
	}
	return nil
}

func verifyMigration040RLS(db *sql.DB, missing *[]string) error {
	rows, err := db.Query(migration040RLSQuery)
	if err != nil {
		return fmt.Errorf("migration %s compatibility check failed inspecting RLS: %w", migration040Version, err)
	}
	defer rows.Close()

	type rlsState struct {
		enabled bool
		forced  bool
	}
	present := make(map[string]rlsState)
	for rows.Next() {
		var table string
		var enabled, forced bool
		if err := rows.Scan(&table, &enabled, &forced); err != nil {
			return fmt.Errorf("migration %s compatibility check failed scanning RLS: %w", migration040Version, err)
		}
		present[table] = rlsState{enabled: enabled, forced: forced}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("migration %s compatibility check failed iterating RLS: %w", migration040Version, err)
	}

	for _, table := range []string{"payment_refund_cases", "payment_refund_events"} {
		state, ok := present[table]
		if !ok {
			*missing = append(*missing, "table "+table+" (RLS state missing)")
			continue
		}
		if !state.enabled {
			*missing = append(*missing, "table "+table+" must have RLS enabled")
		}
		if state.forced {
			*missing = append(*missing, "table "+table+" must not have FORCE ROW LEVEL SECURITY")
		}
	}
	return nil
}

func normalizeFunctionArguments(args string) string {
	normalized := strings.ReplaceAll(strings.ToLower(args), " ", "")
	return functionArgTypmodPattern.ReplaceAllString(normalized, "")
}

var sqlTypeCastPattern = regexp.MustCompile(`::[a-z_][a-z0-9_]*(?:\s+[a-z_][a-z0-9_]*)?(?:\([0-9, ]+\))?(?:\[\])?`)
var functionArgTypmodPattern = regexp.MustCompile(`\([0-9, ]+\)`)
var sqlTokenPattern = regexp.MustCompile(`'(?:[^']|'')*'|[a-z_][a-z0-9_]*|[0-9]+|>=|<=|<>|!=|!~|~|\+|-|\*|/|=|>|<`)

// canonicalSQLExpression compares the meaningful token sequence of an
// expression. Formatting, schema qualification and benign type casts are
// ignored, and SQL keywords/identifiers are compared case-insensitively, but
// single-quoted string literals retain their exact content. Preserving literal
// case prevents a value such as 'Tranche_Submitted' from satisfying an expected
// 'tranche_submitted'. Identifiers, literals, operators and function calls are
// preserved in order, so this rejects extra logic such as "OR true" and cannot
// be satisfied by tokens that merely appear in an index or constraint name.
func canonicalSQLExpression(expression string) string {
	s := transformSQLOutsideLiterals(expression, func(part string) string {
		part = strings.ToLower(part)
		part = strings.ReplaceAll(part, "pg_catalog.", "")
		part = strings.ReplaceAll(part, "char_length", "length")
		part = sqlTypeCastPattern.ReplaceAllString(part, "")
		part = strings.ReplaceAll(part, "!=", "<>")
		return part
	})
	tokens := sqlTokenPattern.FindAllString(s, -1)
	normalized := make([]string, 0, len(tokens))
	for i := 0; i < len(tokens); i++ {
		switch {
		case tokens[i] == "=" && i+2 < len(tokens) && tokens[i+1] == "any" && tokens[i+2] == "array":
			normalized = append(normalized, "in")
			i += 2
		case tokens[i] == "<>" && i+2 < len(tokens) && tokens[i+1] == "all" && tokens[i+2] == "array":
			normalized = append(normalized, "not", "in")
			i += 2
		case tokens[i] == "not" && i+2 < len(tokens) && tokens[i+2] == "in" && isSQLIdentifier(tokens[i+1]):
			normalized = append(normalized, tokens[i+1], "not", "in")
			i += 2
		default:
			normalized = append(normalized, tokens[i])
		}
	}
	for i := 0; i+2 < len(normalized); i++ {
		if normalized[i] == "not" && isSQLIdentifier(normalized[i+1]) && normalized[i+2] == "in" {
			normalized[i], normalized[i+1] = normalized[i+1], normalized[i]
			i += 2
		}
	}
	return strings.Join(normalized, "\x1f")
}

// transformSQLOutsideLiterals applies fn to each non-literal segment of
// expression. Single-quoted string literals (including doubled quotes) are
// copied verbatim so callers can normalize SQL syntax without altering the
// exact value of a literal.
func transformSQLOutsideLiterals(expression string, fn func(string) string) string {
	var b strings.Builder
	b.Grow(len(expression))
	start := 0
	for i := 0; i < len(expression); {
		if expression[i] != '\'' {
			i++
			continue
		}
		b.WriteString(fn(expression[start:i]))
		j := i + 1
		for j < len(expression) {
			if expression[j] != '\'' {
				j++
				continue
			}
			if j+1 < len(expression) && expression[j+1] == '\'' {
				j += 2
				continue
			}
			j++
			break
		}
		b.WriteString(expression[i:j])
		i = j
		start = j
	}
	b.WriteString(fn(expression[start:]))
	return b.String()
}

func canonicalIndexKey(expression string) string {
	canonical := canonicalSQLExpression(expression)
	canonical = strings.TrimSuffix(canonical, "\x1fnulls\x1flast")
	canonical = strings.TrimSuffix(canonical, "\x1fnulls\x1ffirst")
	canonical = strings.TrimSuffix(canonical, "\x1fdesc")
	canonical = strings.TrimSuffix(canonical, "\x1fasc")
	return canonical
}

func isSQLIdentifier(token string) bool {
	if token == "" {
		return false
	}
	for i, r := range token {
		if r == '_' || (r >= 'a' && r <= 'z') || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

func canonicalConstraintDefinition(definition string) string {
	s := strings.TrimSpace(definition)
	if len(s) >= len("check") && strings.EqualFold(s[:len("check")], "check") {
		s = strings.TrimSpace(s[len("check"):])
	}
	return canonicalSQLExpression(s)
}

func sequenceDefaultMatches(definition, sequence string) bool {
	pattern := regexp.MustCompile(`(?i)^(?:pg_catalog\.)?nextval\('(?:[^']*\.)?` + regexp.QuoteMeta(sequence) + `'::regclass\)$`)
	return pattern.MatchString(strings.TrimSpace(definition))
}

func functionSearchPath(config string) (string, int) {
	if strings.TrimSpace(config) == "" {
		return "", 0
	}
	count := 0
	value := ""
	for _, entry := range strings.Split(config, "\x1f") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		name, setting, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(name), "search_path") {
			count++
			value = strings.TrimSpace(setting)
		}
	}
	return value, count
}
