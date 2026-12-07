package handlers

import (
	"database/sql"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"school-backend/services"
)

type testColumnValues struct {
	table      string
	column     string
	dataType   string
	notNull    bool
	hasDefault bool
	defaultDef string
}

type testIndexValues struct {
	table      string
	name       string
	unique     bool
	valid      bool
	ready      bool
	live       bool
	keys       []string
	descending []bool
	predicate  string
	method     string
}

type testConstraintValues struct {
	table            string
	name             string
	kind             string
	validated        bool
	definition       string
	refTable         string
	refSchemaCurrent bool
	columns          string
	refColumns       string
	onDelete         string
}

type testTriggerValues struct {
	table            string
	name             string
	function         string
	functionSchemaOK bool
	tgtype           int
	tgattr           string
	whenClause       string
	enabled          string
}

type testFunctionValues struct {
	name            string
	identityArgs    string
	securityDefiner bool
	prokind         string
	returnType      string
	returnsSet      bool
	config          string
}

func resetMigration040ForTest(t *testing.T) {
	t.Helper()
	SetMigration040Active(false)
	t.Cleanup(func() { SetMigration040Active(false) })
}

// The compatible fixture below is deliberately independent of the production
// migration040Required* manifests. It mirrors what Migration 040 produces,
// including common PostgreSQL deparse forms (casts, IN deparsed as = ANY
// ARRAY, CHECK prefixes), so a manifest mistake or an over-loose checker stops
// the success test from passing.
func compatibleColumnValues() []testColumnValues {
	return []testColumnValues{
		{"fee_structures", "is_active", "boolean", true, true, "true"},
		{"payments", "init_state", "character varying(30)", false, false, ""},
		{"payments", "init_lease_token", "character varying(64)", false, false, ""},
		{"payments", "allocated_principal_kobo", "bigint", true, true, "0"},
		{"payments", "excess_amount_kobo", "bigint", true, true, "0"},
		{"payments", "principal_allocation_status", "character varying(40)", true, true, "'unallocated'::character varying"},
		{"payments", "manual_review_reason", "text", false, false, ""},
		{"payment_refund_cases", "id", "bigint", true, true, "nextval('payment_refund_cases_id_seq'::regclass)"},
		{"payment_refund_cases", "payment_id", "bigint", true, false, ""},
		{"payment_refund_cases", "case_sequence", "integer", true, false, ""},
		{"payment_refund_cases", "payment_reference", "character varying(100)", true, false, ""},
		{"payment_refund_cases", "case_type", "character varying(30)", true, false, ""},
		{"payment_refund_cases", "status", "character varying(30)", true, false, ""},
		{"payment_refund_cases", "split_classification", "character varying(30)", true, false, ""},
		{"payment_refund_cases", "refund_amount_kobo", "bigint", true, false, ""},
		{"payment_refund_cases", "cumulative_refunded_kobo", "bigint", true, true, "0"},
		{"payment_refund_cases", "principal_refund_kobo", "bigint", false, false, ""},
		{"payment_refund_cases", "charges_refund_kobo", "bigint", false, false, ""},
		{"payment_refund_cases", "unclassified_refund_kobo", "bigint", false, false, ""},
		{"payment_refund_cases", "provider_refund_ref", "character varying(120)", false, false, ""},
		{"payment_refund_cases", "provider_dispute_ref", "character varying(120)", false, false, ""},
		{"payment_refund_cases", "dispute_verification_source", "character varying(40)", false, false, ""},
		{"payment_refund_cases", "dispute_verified_at", "timestamp with time zone", false, false, ""},
		{"payment_refund_cases", "dispute_payload_hash", "character(64)", false, false, ""},
		{"payment_refund_cases", "reason", "text", true, true, "''::text"},
		{"payment_refund_cases", "created_by", "character varying(128)", true, false, ""},
		{"payment_refund_cases", "updated_by", "character varying(128)", true, true, "''::character varying"},
		{"payment_refund_cases", "created_at", "timestamp with time zone", true, true, "now()"},
		{"payment_refund_cases", "updated_at", "timestamp with time zone", true, true, "now()"},
		{"payment_refund_events", "id", "bigint", true, true, "nextval('payment_refund_events_id_seq'::regclass)"},
		{"payment_refund_events", "refund_case_id", "bigint", true, false, ""},
		{"payment_refund_events", "event_type", "character varying(40)", true, false, ""},
		{"payment_refund_events", "previous_status", "character varying(30)", false, false, ""},
		{"payment_refund_events", "new_status", "character varying(30)", true, false, ""},
		{"payment_refund_events", "tranche_key", "character varying(80)", false, false, ""},
		{"payment_refund_events", "tranche_amount_kobo", "bigint", false, false, ""},
		{"payment_refund_events", "retry_attempt", "integer", false, false, ""},
		{"payment_refund_events", "provider_refund_ref", "character varying(120)", false, false, ""},
		{"payment_refund_events", "provider_refund_id", "bigint", false, false, ""},
		{"payment_refund_events", "provider_status", "character varying(30)", false, false, ""},
		{"payment_refund_events", "verified_amount_kobo", "bigint", false, false, ""},
		{"payment_refund_events", "verified_currency", "character varying(10)", false, false, ""},
		{"payment_refund_events", "provider_verified_at", "timestamp with time zone", false, false, ""},
		{"payment_refund_events", "verification_source", "character varying(40)", false, false, ""},
		{"payment_refund_events", "provider_payload_hash", "character(64)", false, false, ""},
		{"payment_refund_events", "operation_idempotency_key", "character varying(128)", false, false, ""},
		{"payment_refund_events", "event_idempotency_key", "character varying(128)", false, false, ""},
		{"payment_refund_events", "actor", "character varying(128)", true, false, ""},
		{"payment_refund_events", "actor_role", "character varying(30)", true, true, "'system'::character varying"},
		{"payment_refund_events", "note", "text", true, true, "''::text"},
		{"payment_refund_events", "metadata", "jsonb", true, true, "'{}'::jsonb"},
		{"payment_refund_events", "created_at", "timestamp with time zone", true, true, "now()"},
	}
}

func compatibleIndexValues() []testIndexValues {
	return []testIndexValues{
		{
			"fee_structures", "idx_fee_structures_active_unique_normalized", true, true, true, true,
			[]string{"class_id", "session_id", "term_id", "lower(btrim((fee_type)::text))"},
			[]bool{false, false, false, false},
			"(is_active = true)",
			"btree",
		},
		{
			"fee_structures", "idx_fee_structures_scope_lookup", false, true, true, true,
			[]string{"class_id", "session_id", "term_id", "lower(btrim((fee_type)::text))", "is_active"},
			[]bool{false, false, false, false, false},
			"",
			"btree",
		},
		{
			"payments", "idx_payments_active_init_scope", true, true, true, true,
			[]string{"student_id", "academic_session_id", "term_id", "lower(btrim((fee_type)::text))"},
			[]bool{false, false, false, false},
			"(((init_state)::text = ANY (ARRAY['initializing'::character varying, 'ready'::character varying, 'init_uncertain'::character varying, 'manual_review_required'::character varying])) AND ((payment_status)::text = ANY (ARRAY['pending'::character varying, 'abandoned'::character varying])) AND (academic_session_id IS NOT NULL) AND (term_id IS NOT NULL))",
			"btree",
		},
		{
			"payments", "idx_payments_scope_init_state", false, true, true, true,
			[]string{"student_id", "academic_session_id", "term_id", "lower(btrim((fee_type)::text))", "id"},
			[]bool{false, false, false, false, true},
			"",
			"btree",
		},
		{
			"payment_refund_cases", "idx_payment_refund_cases_active_payment", true, true, true, true,
			[]string{"payment_id"},
			[]bool{false},
			"((status)::text <> ALL (ARRAY['refund_confirmed'::character varying, 'refund_partially_confirmed'::character varying, 'resolved_no_refund'::character varying]))",
			"btree",
		},
		{
			"payment_refund_cases", "idx_payment_refund_cases_payment_seq", true, true, true, true,
			[]string{"payment_id", "case_sequence"},
			[]bool{false, false},
			"",
			"btree",
		},
		{
			"payment_refund_cases", "idx_payment_refund_cases_status", false, true, true, true,
			[]string{"status", "updated_at"},
			[]bool{false, true},
			"",
			"btree",
		},
		{
			"payment_refund_events", "idx_payment_refund_events_case", false, true, true, true,
			[]string{"refund_case_id", "id"},
			[]bool{false, false},
			"",
			"btree",
		},
		{
			"payment_refund_events", "idx_refund_events_op_submitted_unique", true, true, true, true,
			[]string{"refund_case_id", "operation_idempotency_key"},
			[]bool{false, false},
			"(((event_type)::text = 'tranche_submitted'::character varying) AND (operation_idempotency_key IS NOT NULL))",
			"btree",
		},
		{
			"payment_refund_events", "idx_refund_events_op_retry_attempt", true, true, true, true,
			[]string{"refund_case_id", "operation_idempotency_key", "retry_attempt"},
			[]bool{false, false, false},
			"(((event_type)::text = 'tranche_retried'::character varying) AND (operation_idempotency_key IS NOT NULL))",
			"btree",
		},
		{
			"payment_refund_events", "idx_refund_events_op_terminal_outcome", true, true, true, true,
			[]string{"refund_case_id", "operation_idempotency_key"},
			[]bool{false, false},
			"(((event_type)::text = ANY (ARRAY['tranche_confirmed'::character varying, 'tranche_failed'::character varying])) AND (operation_idempotency_key IS NOT NULL))",
			"btree",
		},
		{
			"payment_refund_events", "idx_refund_events_event_idem", true, true, true, true,
			[]string{"refund_case_id", "event_idempotency_key"},
			[]bool{false, false},
			"((event_idempotency_key IS NOT NULL) AND (btrim((event_idempotency_key)::text) <> ''::text))",
			"btree",
		},
		{
			"payment_refund_events", "idx_refund_events_confirmed_provider_ref", true, true, true, true,
			[]string{"provider_refund_ref"},
			[]bool{false},
			"(((event_type)::text = 'tranche_confirmed'::character varying) AND (provider_refund_ref IS NOT NULL))",
			"btree",
		},
		{
			"payment_refund_events", "idx_refund_events_confirmed_tranche_key", true, true, true, true,
			[]string{"refund_case_id", "tranche_key"},
			[]bool{false, false},
			"(((event_type)::text = 'tranche_confirmed'::character varying) AND (tranche_key IS NOT NULL))",
			"btree",
		},
	}
}

func compatibleConstraintValues() []testConstraintValues {
	return []testConstraintValues{
		{
			"fee_structures", "chk_fee_structures_fee_type_ascii", "c", true,
			"CHECK (((fee_type IS NOT NULL) AND (btrim((fee_type)::text) <> ''::text) AND ((fee_type)::text ~ '^[A-Za-z0-9](?:[A-Za-z0-9._-]| [A-Za-z0-9._-])*$'::text) AND (char_length((fee_type)::text) <= 100)))",
			"", false, "fee_type", "", "",
		},
		{
			"payments", "chk_payments_init_state", "c", true,
			"CHECK (((init_state IS NULL) OR ((init_state)::text = ANY (ARRAY['initializing'::character varying, 'ready'::character varying, 'init_failed'::character varying, 'init_uncertain'::character varying, 'superseded'::character varying, 'manual_review_required'::character varying]))))",
			"", false, "init_state", "", "",
		},
		{
			"payments", "chk_payments_alloc_non_negative", "c", true,
			"CHECK (((allocated_principal_kobo >= 0) AND (excess_amount_kobo >= 0)))",
			"", false, "allocated_principal_kobo,excess_amount_kobo", "", "",
		},
		{
			"payments", "chk_payments_alloc_status", "c", true,
			"CHECK ((principal_allocation_status)::text = ANY (ARRAY['unallocated'::character varying, 'verified_awaiting_approval'::character varying, 'reconstructed_awaiting_approval'::character varying, 'allocated_verified'::character varying, 'reconstructed_verified'::character varying, 'manual_reconciliation_required'::character varying, 'rejected_no_allocation'::character varying]))",
			"", false, "principal_allocation_status", "", "",
		},
		{
			"payment_settlements", "chk_payment_settlements_status", "c", true,
			"CHECK ((settlement_status)::text = ANY (ARRAY['pending'::character varying, 'processing'::character varying, 'settled'::character varying, 'failed'::character varying, 'refunded'::character varying, 'partially_refunded'::character varying, 'disputed'::character varying]))",
			"", false, "settlement_status", "", "",
		},
		{
			"payment_refund_cases", "chk_payment_refund_cases_split_math", "c", true,
			"CHECK ((((split_classification)::text = 'verified_split'::character varying) AND (principal_refund_kobo IS NOT NULL) AND (principal_refund_kobo >= 0) AND (charges_refund_kobo IS NOT NULL) AND (charges_refund_kobo >= 0) AND (unclassified_refund_kobo IS NULL) AND ((principal_refund_kobo)::numeric + (charges_refund_kobo)::numeric = (refund_amount_kobo)::numeric)) OR (((split_classification)::text = 'unclassified_legacy'::character varying) AND (principal_refund_kobo IS NULL) AND (charges_refund_kobo IS NULL) AND (unclassified_refund_kobo IS NOT NULL) AND (unclassified_refund_kobo = refund_amount_kobo)))",
			"", false, "split_classification,principal_refund_kobo,charges_refund_kobo,unclassified_refund_kobo,refund_amount_kobo", "", "",
		},
		{
			"payment_refund_cases", "chk_payment_refund_cases_dispute_evidence", "c", true,
			"CHECK ((((case_type)::text <> 'provider_dispute'::character varying) AND ((status)::text <> 'disputed'::character varying) AND (provider_dispute_ref IS NULL) AND (dispute_verification_source IS NULL) AND (dispute_verified_at IS NULL) AND (dispute_payload_hash IS NULL)) OR ((provider_dispute_ref IS NOT NULL) AND (btrim((provider_dispute_ref)::text) <> ''::text) AND (dispute_verification_source IS NOT NULL) AND ((dispute_verification_source)::text = ANY (ARRAY['paystack_dispute_webhook'::character varying, 'paystack_dispute_fetch'::character varying])) AND (dispute_verified_at IS NOT NULL) AND (dispute_payload_hash IS NOT NULL) AND ((dispute_payload_hash)::text ~ '^[0-9a-f]{64}$'::text)))",
			"", false, "case_type,status,provider_dispute_ref,dispute_verification_source,dispute_verified_at,dispute_payload_hash", "", "",
		},
		{
			"payment_refund_events", "chk_refund_events_status_pairing", "c", true,
			"CHECK ((((event_type)::text = 'case_created'::character varying) AND (previous_status IS NULL)) OR (((event_type)::text = 'case_status_changed'::character varying) AND (previous_status IS NOT NULL) AND ((previous_status)::text <> (new_status)::text)) OR (((event_type)::text = 'rejected_transition'::character varying) AND (previous_status IS NOT NULL)) OR (((event_type)::text = ANY (ARRAY['duplicate_replayed'::character varying, 'dispute_updated'::character varying, 'tranche_submitted'::character varying, 'tranche_retried'::character varying, 'tranche_confirmed'::character varying, 'tranche_failed'::character varying])) AND (previous_status IS NOT NULL) AND ((previous_status)::text = (new_status)::text)))",
			"", false, "event_type,previous_status,new_status", "", "",
		},
		{
			"payment_refund_events", "chk_refund_events_tranche_fields", "c", true,
			"CHECK (((((event_type)::text = ANY (ARRAY['tranche_submitted'::character varying, 'tranche_retried'::character varying, 'tranche_confirmed'::character varying, 'tranche_failed'::character varying])) AND (tranche_key IS NOT NULL) AND (btrim((tranche_key)::text) <> ''::text) AND (tranche_amount_kobo IS NOT NULL) AND (tranche_amount_kobo > 0) AND (operation_idempotency_key IS NOT NULL) AND (btrim((operation_idempotency_key)::text) <> ''::text) AND (event_idempotency_key IS NOT NULL) AND (btrim((event_idempotency_key)::text) <> ''::text) AND ((((event_type)::text = 'tranche_retried'::character varying) AND (retry_attempt IS NOT NULL)) OR (((event_type)::text <> 'tranche_retried'::character varying) AND (retry_attempt IS NULL)))) OR (((event_type)::text <> ALL (ARRAY['tranche_submitted'::character varying, 'tranche_retried'::character varying, 'tranche_confirmed'::character varying, 'tranche_failed'::character varying])) AND (tranche_key IS NULL) AND (tranche_amount_kobo IS NULL) AND (retry_attempt IS NULL) AND (operation_idempotency_key IS NULL) AND (provider_refund_ref IS NULL) AND (provider_refund_id IS NULL) AND (provider_status IS NULL) AND (verified_amount_kobo IS NULL) AND (verified_currency IS NULL) AND (provider_verified_at IS NULL) AND (verification_source IS NULL) AND (provider_payload_hash IS NULL))))",
			"", false, "event_type,tranche_key,tranche_amount_kobo,retry_attempt,operation_idempotency_key,event_idempotency_key,provider_refund_ref,provider_refund_id,provider_status,verified_amount_kobo,verified_currency,provider_verified_at,verification_source,provider_payload_hash", "", "",
		},
		{
			"payment_refund_events", "chk_refund_events_confirmed_evidence", "c", true,
			"CHECK ((((event_type)::text <> 'tranche_confirmed'::character varying) OR ((provider_refund_ref IS NOT NULL) AND (btrim((provider_refund_ref)::text) <> ''::text) AND (provider_refund_id IS NOT NULL) AND (provider_refund_id > 0) AND (provider_status IS NOT NULL) AND ((provider_status)::text = 'processed'::character varying) AND (verified_amount_kobo IS NOT NULL) AND (verified_amount_kobo = tranche_amount_kobo) AND (verified_currency IS NOT NULL) AND (upper(btrim((verified_currency)::text)) = 'NGN'::text) AND (provider_verified_at IS NOT NULL) AND (verification_source IS NOT NULL) AND ((verification_source)::text = ANY (ARRAY['paystack_refund_fetch'::character varying, 'paystack_refund_list'::character varying])) AND (provider_payload_hash IS NOT NULL) AND ((provider_payload_hash)::text ~ '^[0-9a-f]{64}$'::text))))",
			"", false, "event_type,provider_refund_ref,provider_refund_id,provider_status,verified_amount_kobo,tranche_amount_kobo,verified_currency,provider_verified_at,verification_source,provider_payload_hash", "", "",
		},
		{
			"payment_refund_cases", "payment_refund_cases_case_sequence_check", "c", true,
			"CHECK ((case_sequence > 0))",
			"", false, "case_sequence", "", "",
		},
		{
			"payment_refund_cases", "payment_refund_cases_case_type_check", "c", true,
			"CHECK ((case_type)::text = ANY (ARRAY['duplicate_payment'::character varying, 'excess_overpayment'::character varying, 'rejected_settled_payment'::character varying, 'provider_dispute'::character varying]))",
			"", false, "case_type", "", "",
		},
		{
			"payment_refund_cases", "payment_refund_cases_status_check", "c", true,
			"CHECK ((status)::text = ANY (ARRAY['excess_identified'::character varying, 'manual_review_required'::character varying, 'refund_requested'::character varying, 'refund_processing'::character varying, 'disputed'::character varying, 'refund_confirmed'::character varying, 'refund_partially_confirmed'::character varying, 'resolved_no_refund'::character varying]))",
			"", false, "status", "", "",
		},
		{
			"payment_refund_cases", "payment_refund_cases_split_classification_check", "c", true,
			"CHECK ((split_classification)::text = ANY (ARRAY['verified_split'::character varying, 'unclassified_legacy'::character varying]))",
			"", false, "split_classification", "", "",
		},
		{
			"payment_refund_cases", "payment_refund_cases_refund_amount_kobo_check", "c", true,
			"CHECK ((refund_amount_kobo > 0))",
			"", false, "refund_amount_kobo", "", "",
		},
		{
			"payment_refund_cases", "payment_refund_cases_cumulative_refunded_kobo_check", "c", true,
			"CHECK (((cumulative_refunded_kobo >= 0) AND (cumulative_refunded_kobo <= refund_amount_kobo)))",
			"", false, "cumulative_refunded_kobo,refund_amount_kobo", "", "",
		},
		{
			"payment_refund_cases", "payment_refund_cases_created_by_check", "c", true,
			"CHECK ((btrim((created_by)::text) <> ''::text))",
			"", false, "created_by", "", "",
		},
		{
			"payment_refund_events", "payment_refund_events_event_type_check", "c", true,
			"CHECK ((event_type)::text = ANY (ARRAY['case_created'::character varying, 'case_status_changed'::character varying, 'duplicate_replayed'::character varying, 'dispute_updated'::character varying, 'rejected_transition'::character varying, 'tranche_submitted'::character varying, 'tranche_retried'::character varying, 'tranche_confirmed'::character varying, 'tranche_failed'::character varying]))",
			"", false, "event_type", "", "",
		},
		{
			"payment_refund_events", "payment_refund_events_previous_status_check", "c", true,
			"CHECK (((previous_status IS NULL) OR ((previous_status)::text = ANY (ARRAY['excess_identified'::character varying, 'manual_review_required'::character varying, 'refund_requested'::character varying, 'refund_processing'::character varying, 'disputed'::character varying, 'refund_confirmed'::character varying, 'refund_partially_confirmed'::character varying, 'resolved_no_refund'::character varying]))))",
			"", false, "previous_status", "", "",
		},
		{
			"payment_refund_events", "payment_refund_events_new_status_check", "c", true,
			"CHECK ((new_status)::text = ANY (ARRAY['excess_identified'::character varying, 'manual_review_required'::character varying, 'refund_requested'::character varying, 'refund_processing'::character varying, 'disputed'::character varying, 'refund_confirmed'::character varying, 'refund_partially_confirmed'::character varying, 'resolved_no_refund'::character varying]))",
			"", false, "new_status", "", "",
		},
		{
			"payment_refund_events", "payment_refund_events_tranche_amount_kobo_check", "c", true,
			"CHECK (((tranche_amount_kobo IS NULL) OR (tranche_amount_kobo > 0)))",
			"", false, "tranche_amount_kobo", "", "",
		},
		{
			"payment_refund_events", "payment_refund_events_retry_attempt_check", "c", true,
			"CHECK (((retry_attempt IS NULL) OR (retry_attempt > 0)))",
			"", false, "retry_attempt", "", "",
		},
		{
			"payment_refund_events", "payment_refund_events_provider_refund_id_check", "c", true,
			"CHECK (((provider_refund_id IS NULL) OR (provider_refund_id > 0)))",
			"", false, "provider_refund_id", "", "",
		},
		{
			"payment_refund_events", "payment_refund_events_verified_amount_kobo_check", "c", true,
			"CHECK (((verified_amount_kobo IS NULL) OR (verified_amount_kobo > 0)))",
			"", false, "verified_amount_kobo", "", "",
		},
		{
			"payment_refund_events", "payment_refund_events_actor_check", "c", true,
			"CHECK ((btrim((actor)::text) <> ''::text))",
			"", false, "actor", "", "",
		},
		{
			"payment_refund_cases", "payment_refund_cases_pkey", "p", true,
			"PRIMARY KEY (id)", "", false, "id", "", "",
		},
		{
			"payment_refund_cases", "payment_refund_cases_payment_id_fkey", "f", true,
			"FOREIGN KEY (payment_id) REFERENCES payments(id) ON DELETE RESTRICT",
			"payments", true, "payment_id", "id", "r",
		},
		{
			"payment_refund_events", "payment_refund_events_pkey", "p", true,
			"PRIMARY KEY (id)", "", false, "id", "", "",
		},
		{
			"payment_refund_events", "payment_refund_events_refund_case_id_fkey", "f", true,
			"FOREIGN KEY (refund_case_id) REFERENCES payment_refund_cases(id) ON DELETE RESTRICT",
			"payment_refund_cases", true, "refund_case_id", "id", "r",
		},
	}
}

func compatibleTriggerValues() []testTriggerValues {
	return []testTriggerValues{
		{"payment_refund_events", "trg_payment_refund_events_immutable", "payment_refund_events_immutable", true, 27, "", "", "O"},
		{"payment_refund_cases", "trg_payment_refund_cases_protect", "trg_payment_refund_cases_protect", true, 23, "", "", "O"},
		{"payment_refund_events", "trg_payment_refund_events_block_closed_tranches", "trg_payment_refund_events_block_closed_tranches", true, 7, "", "", "O"},
		{"payment_refund_events", "trg_payment_refund_events_reconcile_case", "trg_payment_refund_events_reconcile_case", true, 5, "", "((new.event_type)::text = 'tranche_confirmed'::character varying)", "O"},
	}
}

func compatibleFunctionValues() []testFunctionValues {
	return []testFunctionValues{
		{"try_extract_nonneg_bigint", "jsonb,text", false, "f", "bigint", false, "search_path=pg_catalog"},
		{"fn_verified_refundable_gross_kobo", "bigint", false, "f", "bigint", false, "search_path=pg_catalog"},
		{"fn_create_refund_case", "bigint,charactervarying,charactervarying,charactervarying,bigint,bigint,bigint,bigint,charactervarying,charactervarying,timestampwithtimezone,character,text,charactervarying,charactervarying,jsonb", true, "f", "record", true, "search_path=pg_catalog"},
		{"fn_transition_refund_case", "bigint,charactervarying,charactervarying,charactervarying,charactervarying,timestampwithtimezone,character,charactervarying,charactervarying,text,jsonb", true, "f", "record", true, "search_path=pg_catalog"},
		{"fn_record_refund_tranche_event", "bigint,charactervarying,charactervarying,bigint,integer,charactervarying,charactervarying,charactervarying,bigint,charactervarying,bigint,charactervarying,timestampwithtimezone,charactervarying,character,charactervarying,charactervarying,text,jsonb", true, "f", "record", true, "search_path=pg_catalog"},
		{"payment_refund_events_immutable", "", false, "f", "trigger", false, "search_path=pg_catalog"},
		{"trg_payment_refund_cases_protect", "", false, "f", "trigger", false, "search_path=pg_catalog"},
		{"trg_payment_refund_events_block_closed_tranches", "", false, "f", "trigger", false, "search_path=pg_catalog"},
		{"trg_payment_refund_events_reconcile_case", "", true, "f", "trigger", false, "search_path=pg_catalog"},
	}
}

func columnRowsForTest(values []testColumnValues, skipKey string, mutate func(key string, v *testColumnValues)) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"relname", "attname", "data_type", "attnotnull", "atthasdef", "default_def"})
	for _, original := range values {
		key := original.table + "." + original.column
		if key == skipKey {
			continue
		}
		v := original
		if mutate != nil {
			mutate(key, &v)
		}
		rows.AddRow(v.table, v.column, v.dataType, v.notNull, v.hasDefault, v.defaultDef)
	}
	return rows
}

func indexRowsForTest(values []testIndexValues, skipKey string, mutate func(key string, v *testIndexValues)) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"table_name", "index_name", "is_unique", "is_valid", "is_ready", "is_live", "access_method", "ord", "key_def", "is_desc", "index_predicate"})
	for _, original := range values {
		key := original.table + "." + original.name
		if key == skipKey {
			continue
		}
		v := original
		if mutate != nil {
			mutate(key, &v)
		}
		method := v.method
		if method == "" {
			method = migration040RequiredIndexMethod
		}
		for i := range v.keys {
			desc := false
			if i < len(v.descending) {
				desc = v.descending[i]
			}
			rows.AddRow(v.table, v.name, v.unique, v.valid, v.ready, v.live, method, i+1, v.keys[i], desc, v.predicate)
		}
	}
	return rows
}

func constraintRowsForTest(values []testConstraintValues, skipKey string, mutate func(key string, v *testConstraintValues)) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"table_name", "constraint_name", "contype", "convalidated", "constraint_def", "ref_table", "ref_schema_current", "con_columns", "ref_columns", "on_delete"})
	for _, original := range values {
		key := original.table + "." + original.name
		if key == skipKey {
			continue
		}
		v := original
		if mutate != nil {
			mutate(key, &v)
		}
		rows.AddRow(v.table, v.name, v.kind, v.validated, v.definition, v.refTable, v.refSchemaCurrent, v.columns, v.refColumns, v.onDelete)
	}
	return rows
}

func triggerRowsForTest(values []testTriggerValues, skipKey string, mutate func(key string, v *testTriggerValues)) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"table_name", "trigger_name", "function_name", "function_schema_current", "tgtype", "tgattr", "when_clause", "enabled"})
	for _, original := range values {
		key := original.table + "." + original.name
		if key == skipKey {
			continue
		}
		v := original
		if mutate != nil {
			mutate(key, &v)
		}
		rows.AddRow(v.table, v.name, v.function, v.functionSchemaOK, v.tgtype, v.tgattr, v.whenClause, v.enabled)
	}
	return rows
}

func functionRowsForTest(values []testFunctionValues, mutate func(key string, v *testFunctionValues)) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"name", "identity_args", "prosecdef", "prokind", "return_type", "proretset", "proconfig"})
	for _, original := range values {
		key := original.name + "(" + original.identityArgs + ")"
		v := original
		if mutate != nil {
			mutate(key, &v)
		}
		rows.AddRow(v.name, v.identityArgs, v.securityDefiner, v.prokind, v.returnType, v.returnsSet, v.config)
	}
	return rows
}

func rlsRowsForTest(casesEnabled, casesForced, eventsEnabled, eventsForced bool) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"table_name", "relrowsecurity", "relforcerowsecurity"}).
		AddRow("payment_refund_cases", casesEnabled, casesForced).
		AddRow("payment_refund_events", eventsEnabled, eventsForced)
}

func expectMigration040Ledger(mock sqlmock.Sqlmock, applied bool) {
	mock.ExpectQuery(regexp.QuoteMeta(migration040LedgerQuery)).
		WithArgs(migration040Version).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(applied))
}

func expectMigration040Dataset(mock sqlmock.Sqlmock, columns, indexes, constraints, triggers, functions, rls *sqlmock.Rows) {
	mock.ExpectQuery(regexp.QuoteMeta(migration040ColumnsQuery)).WillReturnRows(columns)
	mock.ExpectQuery(regexp.QuoteMeta(migration040IndexesQuery)).WillReturnRows(indexes)
	mock.ExpectQuery(regexp.QuoteMeta(migration040ConstraintsQuery)).WillReturnRows(constraints)
	mock.ExpectQuery(regexp.QuoteMeta(migration040TriggersQuery)).WillReturnRows(triggers)
	mock.ExpectQuery(regexp.QuoteMeta(migration040FunctionsQuery)).WillReturnRows(functions)
	mock.ExpectQuery(regexp.QuoteMeta(migration040RLSQuery)).WillReturnRows(rls)
}

func expectMigration040Compatible(mock sqlmock.Sqlmock, columns, indexes, constraints, triggers, functions, rls *sqlmock.Rows) {
	expectMigration040Ledger(mock, true)
	expectMigration040Dataset(mock, columns, indexes, constraints, triggers, functions, rls)
}

func expectMigration040Success(mock sqlmock.Sqlmock) {
	expectMigration040Compatible(mock,
		columnRowsForTest(compatibleColumnValues(), "", nil),
		indexRowsForTest(compatibleIndexValues(), "", nil),
		constraintRowsForTest(compatibleConstraintValues(), "", nil),
		triggerRowsForTest(compatibleTriggerValues(), "", nil),
		functionRowsForTest(compatibleFunctionValues(), nil),
		rlsRowsForTest(true, false, true, false),
	)
}

func newMigration040Mock(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db, mock
}

func TestInitMigration040Check_FailClosed(t *testing.T) {
	resetMigration040ForTest(t)

	t.Run("nil database", func(t *testing.T) {
		SetMigration040Active(true)
		if err := InitMigration040Check(nil); err == nil {
			t.Fatal("nil database was accepted")
		}
		if isMigration040Applied(nil) || services.IsMigration040Active() {
			t.Fatal("flags remained true after nil database")
		}
	})

	t.Run("ledger query error", func(t *testing.T) {
		SetMigration040Active(true)
		db, mock := newMigration040Mock(t)
		mock.ExpectQuery(regexp.QuoteMeta(migration040LedgerQuery)).
			WithArgs(migration040Version).
			WillReturnError(errTest040CatalogUnavailable)

		if err := InitMigration040Check(db); err == nil {
			t.Fatal("ledger query error was accepted")
		}
		if isMigration040Applied(nil) || services.IsMigration040Active() {
			t.Fatal("flags remained true after ledger query error")
		}
	})

	t.Run("exact version absent", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Ledger(mock, false)

		if err := InitMigration040Check(db); err == nil {
			t.Fatal("absent exact version was accepted")
		}
		if isMigration040Applied(nil) || services.IsMigration040Active() {
			t.Fatal("flags became true without exact version")
		}
	})

	t.Run("prefix-only version is not an exact match", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Ledger(mock, false)

		if err := InitMigration040Check(db); err == nil {
			t.Fatal("absence of exact version was accepted")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unexpected SQL: %v", err)
		}
	})

	t.Run("catalog query error", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Ledger(mock, true)
		mock.ExpectQuery(regexp.QuoteMeta(migration040ColumnsQuery)).
			WillReturnError(errTest040CatalogUnavailable)

		if err := InitMigration040Check(db); err == nil {
			t.Fatal("catalog query error was accepted")
		}
		if isMigration040Applied(nil) || services.IsMigration040Active() {
			t.Fatal("flags became true after catalog error")
		}
	})

	t.Run("missing required column", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "payment_refund_events.actor", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "payment_refund_events.actor") {
			t.Fatalf("missing column error = %v", err)
		}
	})

	t.Run("wrong column type", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", func(key string, v *testColumnValues) {
				if key == "fee_structures.is_active" {
					v.dataType = "integer"
				}
			}),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "fee_structures.is_active type") {
			t.Fatalf("type error = %v", err)
		}
	})

	t.Run("missing NOT NULL property", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", func(key string, v *testColumnValues) {
				if key == "payment_refund_events.actor" {
					v.notNull = false
				}
			}),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "payment_refund_events.actor must be NOT NULL") {
			t.Fatalf("NOT NULL error = %v", err)
		}
	})

	t.Run("unexpected NOT NULL on nullable column", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", func(key string, v *testColumnValues) {
				if key == "payment_refund_events.previous_status" {
					v.notNull = true
				}
			}),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "payment_refund_events.previous_status must be nullable") {
			t.Fatalf("nullable error = %v", err)
		}
	})

	t.Run("missing required default", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", func(key string, v *testColumnValues) {
				if key == "payment_refund_events.actor_role" {
					v.hasDefault = false
					v.defaultDef = ""
				}
			}),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "actor_role must have a default") {
			t.Fatalf("default error = %v", err)
		}
	})

	t.Run("default superset is rejected", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", func(key string, v *testColumnValues) {
				if key == "payments.allocated_principal_kobo" {
					v.defaultDef = "10"
				}
			}),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "payments.allocated_principal_kobo default") {
			t.Fatalf("default superset error = %v", err)
		}
	})

	t.Run("wrong-case string default", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", func(key string, v *testColumnValues) {
				if key == "payments.principal_allocation_status" {
					v.defaultDef = "'UNALLOCATED'::character varying"
				}
			}),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "payments.principal_allocation_status default") {
			t.Fatalf("literal case default error = %v", err)
		}
	})

	t.Run("ID default must use the expected sequence", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", func(key string, v *testColumnValues) {
				if key == "payment_refund_events.id" {
					v.defaultDef = "nextval('unrelated_id_seq'::regclass)"
				}
			}),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "payment_refund_events.id default") {
			t.Fatalf("sequence default error = %v", err)
		}
	})

	t.Run("missing required index", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "payment_refund_events.idx_refund_events_op_submitted_unique", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "idx_refund_events_op_submitted_unique") {
			t.Fatalf("missing index error = %v", err)
		}
	})

	t.Run("non-unique required index", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", func(key string, v *testIndexValues) {
				if key == "payment_refund_cases.idx_payment_refund_cases_active_payment" {
					v.unique = false
				}
			}),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "uniqueness is false") {
			t.Fatalf("unique index error = %v", err)
		}
	})

	t.Run("invalid index", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", func(key string, v *testIndexValues) {
				if key == "payment_refund_events.idx_refund_events_confirmed_tranche_key" {
					v.valid = false
				}
			}),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "not valid/ready/live") {
			t.Fatalf("invalid index error = %v", err)
		}
	})

	t.Run("unready index", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", func(key string, v *testIndexValues) {
				if key == "payment_refund_events.idx_refund_events_confirmed_tranche_key" {
					v.ready = false
				}
			}),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "not valid/ready/live") {
			t.Fatalf("unready index error = %v", err)
		}
	})

	t.Run("non-live index", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", func(key string, v *testIndexValues) {
				if key == "payment_refund_events.idx_refund_events_confirmed_tranche_key" {
					v.live = false
				}
			}),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "not valid/ready/live") {
			t.Fatalf("non-live index error = %v", err)
		}
	})

	t.Run("wrong index access method", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", func(key string, v *testIndexValues) {
				if key == "payment_refund_cases.idx_payment_refund_cases_status" {
					v.method = "hash"
				}
			}),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "access method") {
			t.Fatalf("access method error = %v", err)
		}
	})

	t.Run("wrong index table", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", func(key string, v *testIndexValues) {
				if key == "fee_structures.idx_fee_structures_active_unique_normalized" {
					v.table = "payments"
				}
			}),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "idx_fee_structures_active_unique_normalized") {
			t.Fatalf("wrong index table error = %v", err)
		}
	})

	t.Run("wrong index columns", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", func(key string, v *testIndexValues) {
				if key == "payment_refund_events.idx_refund_events_op_submitted_unique" {
					v.keys = []string{"refund_case_id", "event_idempotency_key"}
				}
			}),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "index payment_refund_events.idx_refund_events_op_submitted_unique key 2") {
			t.Fatalf("index key error = %v", err)
		}
	})

	t.Run("weakened index predicate", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", func(key string, v *testIndexValues) {
				if key == "payment_refund_cases.idx_payment_refund_cases_active_payment" {
					v.predicate = "((status)::text <> ALL (ARRAY['refund_confirmed'::character varying, 'refund_partially_confirmed'::character varying, 'resolved_no_refund'::character varying])) OR true"
				}
			}),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "predicate") {
			t.Fatalf("predicate error = %v", err)
		}
	})

	t.Run("wrong-case index predicate literal", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", func(key string, v *testIndexValues) {
				if key == "payment_refund_events.idx_refund_events_confirmed_provider_ref" {
					v.predicate = "(((event_type)::text = 'Tranche_Confirmed'::character varying) AND (provider_refund_ref IS NOT NULL))"
				}
			}),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "predicate") {
			t.Fatalf("literal case predicate error = %v", err)
		}
	})

	t.Run("wrong index descending flag", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", func(key string, v *testIndexValues) {
				if key == "payment_refund_cases.idx_payment_refund_cases_status" {
					v.descending = []bool{false, false}
				}
			}),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "descending") {
			t.Fatalf("descending error = %v", err)
		}
	})

	t.Run("missing constraint", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "payment_refund_events.chk_refund_events_tranche_fields", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "chk_refund_events_tranche_fields") {
			t.Fatalf("missing constraint error = %v", err)
		}
	})

	t.Run("wrong constraint table", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", func(key string, v *testConstraintValues) {
				if key == "payment_refund_cases.chk_payment_refund_cases_split_math" {
					v.table = "payments"
				}
			}),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "chk_payment_refund_cases_split_math") {
			t.Fatalf("wrong constraint table error = %v", err)
		}
	})

	t.Run("wrong constraint definition", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", func(key string, v *testConstraintValues) {
				if key == "payment_refund_events.chk_refund_events_confirmed_evidence" {
					v.definition = "CHECK (true)"
				}
			}),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "chk_refund_events_confirmed_evidence definition") {
			t.Fatalf("constraint definition error = %v", err)
		}
	})

	t.Run("weakened constraint definition", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", func(key string, v *testConstraintValues) {
				if key == "payment_refund_cases.chk_payment_refund_cases_split_math" {
					v.definition = "CHECK (true OR ((split_classification)::text = 'verified_split'::character varying))"
				}
			}),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "chk_payment_refund_cases_split_math definition") {
			t.Fatalf("weakened constraint error = %v", err)
		}
	})

	t.Run("wrong-case constraint literal", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", func(key string, v *testConstraintValues) {
				if key == "payment_refund_events.chk_refund_events_confirmed_evidence" {
					// Change only the literal's case; token order and operators are identical.
					v.definition = strings.Replace(v.definition, "'processed'", "'PROCESSED'", 1)
				}
			}),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "chk_refund_events_confirmed_evidence definition") {
			t.Fatalf("literal case constraint error = %v", err)
		}
	})

	t.Run("negated regex operator is rejected", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", func(key string, v *testConstraintValues) {
				if key == "payment_refund_events.chk_refund_events_confirmed_evidence" {
					// Swapping ~ for !~ reverses the regex check while leaving every
					// identifier and literal in place, so a substring/token-name
					// comparison would incorrectly accept it.
					v.definition = strings.Replace(v.definition, " ~ ", " !~ ", 1)
				}
			}),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "chk_refund_events_confirmed_evidence definition") {
			t.Fatalf("negated regex constraint error = %v", err)
		}
	})

	t.Run("NOT VALID constraint", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", func(key string, v *testConstraintValues) {
				if key == "payment_refund_events.chk_refund_events_status_pairing" {
					v.validated = false
				}
			}),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "chk_refund_events_status_pairing is NOT VALID") {
			t.Fatalf("NOT VALID error = %v", err)
		}
	})

	t.Run("missing primary key", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "payment_refund_cases.payment_refund_cases_pkey", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "payment_refund_cases.payment_refund_cases_pkey") {
			t.Fatalf("missing primary key error = %v", err)
		}
	})

	t.Run("missing foreign key", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "payment_refund_events.payment_refund_events_refund_case_id_fkey", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "payment_refund_events.payment_refund_events_refund_case_id_fkey") {
			t.Fatalf("missing foreign key error = %v", err)
		}
	})

	t.Run("wrong foreign key ON DELETE", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", func(key string, v *testConstraintValues) {
				if key == "payment_refund_cases.payment_refund_cases_payment_id_fkey" {
					v.onDelete = "c"
				}
			}),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "ON DELETE is") {
			t.Fatalf("ON DELETE error = %v", err)
		}
	})

	t.Run("wrong foreign key referenced table", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", func(key string, v *testConstraintValues) {
				if key == "payment_refund_cases.payment_refund_cases_payment_id_fkey" {
					v.refTable = "fee_structures"
				}
			}),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "references table") {
			t.Fatalf("referenced table error = %v", err)
		}
	})

	t.Run("wrong foreign key referenced columns", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", func(key string, v *testConstraintValues) {
				if key == "payment_refund_events.payment_refund_events_refund_case_id_fkey" {
					v.refColumns = "payment_id"
				}
			}),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "referenced columns are") {
			t.Fatalf("referenced columns error = %v", err)
		}
	})

	t.Run("missing trigger", func(t *testing.T) {
		SetMigration040Active(true)
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "payment_refund_events.trg_payment_refund_events_reconcile_case", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "trg_payment_refund_events_reconcile_case") {
			t.Fatalf("missing trigger error = %v", err)
		}
		if isMigration040Applied(nil) || services.IsMigration040Active() {
			t.Fatal("flags remained true after missing trigger")
		}
	})

	t.Run("trigger on wrong table", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", func(key string, v *testTriggerValues) {
				if key == "payment_refund_cases.trg_payment_refund_cases_protect" {
					v.table = "payments"
				}
			}),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "trg_payment_refund_cases_protect") {
			t.Fatalf("wrong trigger table error = %v", err)
		}
	})

	t.Run("trigger associated with wrong function", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", func(key string, v *testTriggerValues) {
				if key == "payment_refund_events.trg_payment_refund_events_immutable" {
					v.function = "wrong_function"
				}
			}),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "wrong_function") {
			t.Fatalf("wrong trigger function error = %v", err)
		}
	})

	t.Run("trigger function in another schema", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", func(key string, v *testTriggerValues) {
				if key == "payment_refund_events.trg_payment_refund_events_block_closed_tranches" {
					v.functionSchemaOK = false
				}
			}),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "function is not in the current schema") {
			t.Fatalf("trigger function schema error = %v", err)
		}
	})

	t.Run("wrong trigger timing", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", func(key string, v *testTriggerValues) {
				if key == "payment_refund_cases.trg_payment_refund_cases_protect" {
					v.tgtype = 5 // AFTER INSERT instead of BEFORE INSERT OR UPDATE
				}
			}),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "timing/event bits") {
			t.Fatalf("trigger timing error = %v", err)
		}
	})

	t.Run("trigger with UPDATE OF column list", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", func(key string, v *testTriggerValues) {
				if key == "payment_refund_cases.trg_payment_refund_cases_protect" {
					v.tgattr = "1"
				}
			}),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "UPDATE OF columns") {
			t.Fatalf("trigger UPDATE OF error = %v", err)
		}
	})

	t.Run("reconcile trigger missing WHEN clause", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", func(key string, v *testTriggerValues) {
				if key == "payment_refund_events.trg_payment_refund_events_reconcile_case" {
					v.whenClause = ""
				}
			}),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "WHEN clause") {
			t.Fatalf("trigger WHEN error = %v", err)
		}
	})

	t.Run("disabled trigger", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", func(key string, v *testTriggerValues) {
				if key == "payment_refund_events.trg_payment_refund_events_block_closed_tranches" {
					v.enabled = "D"
				}
			}),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "is disabled") {
			t.Fatalf("disabled trigger error = %v", err)
		}
	})

	t.Run("RLS disabled", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(false, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "payment_refund_cases must have RLS enabled") {
			t.Fatalf("RLS error = %v", err)
		}
	})

	t.Run("RLS disabled on refund events table", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, false, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "payment_refund_events must have RLS enabled") {
			t.Fatalf("RLS events error = %v", err)
		}
	})

	t.Run("RLS FORCE enabled", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, true, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "must not have FORCE ROW LEVEL SECURITY") {
			t.Fatalf("RLS FORCE error = %v", err)
		}
	})

	t.Run("RLS FORCE enabled on refund events", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, true),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "payment_refund_events must not have FORCE ROW LEVEL SECURITY") {
			t.Fatalf("RLS events FORCE error = %v", err)
		}
	})

	t.Run("wrong function signature", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), func(key string, v *testFunctionValues) {
				if strings.HasPrefix(key, "fn_create_refund_case(") {
					v.identityArgs = "bigint"
				}
			}),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "fn_create_refund_case") {
			t.Fatalf("function signature error = %v", err)
		}
	})

	t.Run("wrong SECURITY DEFINER status", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), func(key string, v *testFunctionValues) {
				if strings.HasPrefix(key, "fn_transition_refund_case(") {
					v.securityDefiner = false
				}
			}),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "SECURITY DEFINER is false") {
			t.Fatalf("security definer error = %v", err)
		}
	})

	t.Run("wrong function prokind", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), func(key string, v *testFunctionValues) {
				if strings.HasPrefix(key, "fn_verified_refundable_gross_kobo(") {
					v.prokind = "p"
				}
			}),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "prokind is") {
			t.Fatalf("prokind error = %v", err)
		}
	})

	t.Run("wrong function return type", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), func(key string, v *testFunctionValues) {
				if strings.HasPrefix(key, "fn_create_refund_case(") {
					v.returnType = "void"
				}
			}),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "return type") {
			t.Fatalf("return type error = %v", err)
		}
	})

	t.Run("wrong function set-returning flag", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), func(key string, v *testFunctionValues) {
				if strings.HasPrefix(key, "fn_record_refund_tranche_event(") {
					v.returnsSet = false
				}
			}),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "returns set is false") {
			t.Fatalf("set-returning error = %v", err)
		}
	})

	t.Run("missing search_path", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), func(key string, v *testFunctionValues) {
				if strings.HasPrefix(key, "fn_record_refund_tranche_event(") {
					v.config = ""
				}
			}),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "search_path must be exactly pg_catalog") {
			t.Fatalf("search_path error = %v", err)
		}
	})

	t.Run("partial search_path is rejected", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), func(key string, v *testFunctionValues) {
				if strings.HasPrefix(key, "fn_create_refund_case(") {
					v.config = "search_path=pg_catalog,public"
				}
			}),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "search_path must be exactly pg_catalog") {
			t.Fatalf("partial search_path error = %v", err)
		}
	})

	t.Run("duplicate search_path is rejected", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), func(key string, v *testFunctionValues) {
				if strings.HasPrefix(key, "fn_transition_refund_case(") {
					v.config = "search_path=pg_catalog\x1fsearch_path=public"
				}
			}),
			rlsRowsForTest(true, false, true, false),
		)

		err := InitMigration040Check(db)
		if err == nil || !strings.Contains(err.Error(), "search_path must be exactly pg_catalog") {
			t.Fatalf("duplicate search_path error = %v", err)
		}
	})

	t.Run("failure after prior success resets flags", func(t *testing.T) {
		SetMigration040Active(true)
		db, mock := newMigration040Mock(t)
		expectMigration040Compatible(mock,
			columnRowsForTest(compatibleColumnValues(), "payment_refund_events.actor", nil),
			indexRowsForTest(compatibleIndexValues(), "", nil),
			constraintRowsForTest(compatibleConstraintValues(), "", nil),
			triggerRowsForTest(compatibleTriggerValues(), "", nil),
			functionRowsForTest(compatibleFunctionValues(), nil),
			rlsRowsForTest(true, false, true, false),
		)

		if err := InitMigration040Check(db); err == nil {
			t.Fatal("incomplete schema was accepted")
		}
		if isMigration040Applied(nil) || services.IsMigration040Active() {
			t.Fatal("flags remained true after a failed check that followed an earlier success")
		}
	})

	t.Run("success sets flags", func(t *testing.T) {
		db, mock := newMigration040Mock(t)
		expectMigration040Success(mock)

		if err := InitMigration040Check(db); err != nil {
			t.Fatalf("InitMigration040Check: %v", err)
		}
		if !isMigration040Applied(nil) || !services.IsMigration040Active() {
			t.Fatal("flags were not set after success")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unexpected SQL: %v", err)
		}
	})
}

var errTest040CatalogUnavailable = &test040Error{"catalog unavailable"}

type test040Error struct{ msg string }

func (e *test040Error) Error() string { return e.msg }
