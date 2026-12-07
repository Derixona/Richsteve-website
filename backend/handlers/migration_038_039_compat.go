package handlers

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

const (
	migration038Version = "038_payment_charging_engine.sql"
	migration039Version = "039_payment_initialization_lifecycle.sql"

	migrationVersionLedgerQuery = `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`

	migrationColumnsQuery = `
		SELECT c.relname, a.attname, a.attnotnull
		FROM pg_catalog.pg_attribute a
		JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = pg_catalog.current_schema()
		  AND c.relname IN ('payments', 'payment_settlements')
		  AND a.attnum > 0
		  AND NOT a.attisdropped
	`

	migrationConstraintsQuery = `
		SELECT rel.relname, c.conname
		FROM pg_catalog.pg_constraint c
		JOIN pg_catalog.pg_class rel ON rel.oid = c.conrelid
		JOIN pg_catalog.pg_namespace n ON n.oid = rel.relnamespace
		WHERE n.nspname = pg_catalog.current_schema()
		  AND rel.relname IN ('payments', 'payment_settlements')
	`

	migration038FunctionsQuery = `
		SELECT p.proname
		FROM pg_catalog.pg_proc p
		JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = pg_catalog.current_schema()
		  AND p.proname IN ('trg_payments_sync_kobo', 'set_payment_settlements_updated_at')
		  AND p.pronargs = 0
	`

	migrationTriggersQuery = `
		SELECT c.relname, t.tgname
		FROM pg_catalog.pg_trigger t
		JOIN pg_catalog.pg_class c ON c.oid = t.tgrelid
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = pg_catalog.current_schema()
		  AND c.relname IN ('payments', 'payment_settlements')
		  AND NOT t.tgisinternal
	`

	migrationIndexesQuery = `
		SELECT i.indexname
		FROM pg_catalog.pg_indexes i
		WHERE i.schemaname = pg_catalog.current_schema()
		  AND i.tablename IN ('payments', 'payment_settlements')
	`

	migrationSettlementRLSQuery = `
		SELECT c.relrowsecurity
		FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = pg_catalog.current_schema()
		  AND c.relname = 'payment_settlements'
	`
)

type migrationColumn struct {
	notNull bool
}

var migration038PaymentColumns = []string{
	"principal_kobo",
	"total_charges_kobo",
	"gross_amount_kobo",
	"currency",
	"config_version",
	"calculation_snapshot",
	"settlement_mode",
}

var migration038PaymentNotNullColumns = []string{
	"principal_kobo",
	"gross_amount_kobo",
	"currency",
}

var migration038SettlementColumns = []string{
	"id",
	"payment_id",
	"payment_reference",
	"provider",
	"split_enabled",
	"main_account_share_kobo",
	"subaccount_share_kobo",
	"subaccount_code",
	"fee_bearer",
	"estimated_gateway_fee_kobo",
	"actual_gateway_fee_kobo",
	"actual_main_settled_kobo",
	"actual_sub_settled_kobo",
	"settlement_status",
	"provider_settlement_ref",
	"settled_at",
	"created_at",
	"updated_at",
}

var migration038Constraints = []string{"payments.chk_payments_gross_equality"}
var migration038Functions = []string{"trg_payments_sync_kobo", "set_payment_settlements_updated_at"}
var migration038Triggers = []string{
	"payments.trg_payments_kobo_sync",
	"payment_settlements.trg_payment_settlements_updated_at",
}
var migration038Indexes = []string{
	"idx_payment_settlements_payment_id",
	"idx_payment_settlements_status",
	"idx_payment_settlements_ref",
}

var migration039PaymentColumns = []string{
	"init_state",
	"init_lease_expires_at",
	"idempotency_key",
	"authorization_url",
	"access_code",
}

var migration039Constraints = []string{"payments.chk_payments_init_state"}
var migration039Indexes = []string{
	"idx_payments_active_init_scope",
	"idx_payments_student_idempotency_key",
	"idx_payments_scope_init_state",
}

func verifyMigration038Schema(db *sql.DB) error {
	if err := requireExactMigration(db, migration038Version); err != nil {
		return err
	}

	columns, err := queryMigrationColumns(db)
	if err != nil {
		return err
	}
	var missing []string
	for _, name := range migration038PaymentColumns {
		key := "payments." + name
		if _, ok := columns[key]; !ok {
			missing = append(missing, key)
		}
	}
	for _, name := range migration038PaymentNotNullColumns {
		key := "payments." + name
		if state, ok := columns[key]; ok && !state.notNull {
			missing = append(missing, key+" (NOT NULL)")
		}
	}
	for _, name := range migration038SettlementColumns {
		if _, ok := columns["payment_settlements."+name]; !ok {
			missing = append(missing, "payment_settlements."+name)
		}
	}
	if len(missing) > 0 {
		return missingMigrationObjects(migration038Version, missing)
	}

	constraints, err := queryMigrationObjects(db, migrationConstraintsQuery)
	if err != nil {
		return err
	}
	if err := requireNames(migration038Version, "constraint", constraints, migration038Constraints); err != nil {
		return err
	}

	functions, err := queryMigrationNames(db, migration038FunctionsQuery)
	if err != nil {
		return err
	}
	if err := requireNames(migration038Version, "function", functions, migration038Functions); err != nil {
		return err
	}

	triggers, err := queryMigrationObjects(db, migrationTriggersQuery)
	if err != nil {
		return err
	}
	if err := requireNames(migration038Version, "trigger", triggers, migration038Triggers); err != nil {
		return err
	}

	indexes, err := queryMigrationNames(db, migrationIndexesQuery)
	if err != nil {
		return err
	}
	if err := requireNames(migration038Version, "index", indexes, migration038Indexes); err != nil {
		return err
	}

	var rlsEnabled bool
	if err := db.QueryRow(migrationSettlementRLSQuery).Scan(&rlsEnabled); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("migration %s compatibility check failed: payment_settlements table was not found", migration038Version)
		}
		return fmt.Errorf("migration %s compatibility check failed inspecting payment_settlements RLS: %w", migration038Version, err)
	}
	if !rlsEnabled {
		return fmt.Errorf("migration %s compatibility check failed: row-level security is not enabled on payment_settlements", migration038Version)
	}
	return nil
}

func verifyMigration039Schema(db *sql.DB) error {
	if err := requireExactMigration(db, migration039Version); err != nil {
		return err
	}

	columns, err := queryMigrationColumns(db)
	if err != nil {
		return err
	}
	var missing []string
	for _, name := range migration039PaymentColumns {
		if _, ok := columns["payments."+name]; !ok {
			missing = append(missing, "payments."+name)
		}
	}
	if len(missing) > 0 {
		return missingMigrationObjects(migration039Version, missing)
	}

	constraints, err := queryMigrationObjects(db, migrationConstraintsQuery)
	if err != nil {
		return err
	}
	if err := requireNames(migration039Version, "constraint", constraints, migration039Constraints); err != nil {
		return err
	}

	indexes, err := queryMigrationNames(db, migrationIndexesQuery)
	if err != nil {
		return err
	}
	if err := requireNames(migration039Version, "index", indexes, migration039Indexes); err != nil {
		return err
	}
	return nil
}

func requireExactMigration(db *sql.DB, version string) error {
	var applied bool
	if err := db.QueryRow(migrationVersionLedgerQuery, version).Scan(&applied); err != nil {
		return fmt.Errorf("migration %s compatibility check failed reading schema_migrations: %w", version, err)
	}
	if !applied {
		return fmt.Errorf("migration %s is not recorded as applied", version)
	}
	return nil
}

func queryMigrationColumns(db *sql.DB) (map[string]migrationColumn, error) {
	rows, err := db.Query(migrationColumnsQuery)
	if err != nil {
		return nil, fmt.Errorf("migration compatibility check failed inspecting columns: %w", err)
	}
	defer rows.Close()

	columns := make(map[string]migrationColumn)
	for rows.Next() {
		var (
			table   string
			name    string
			notNull bool
		)
		if err := rows.Scan(&table, &name, &notNull); err != nil {
			return nil, fmt.Errorf("migration compatibility check failed scanning columns: %w", err)
		}
		columns[table+"."+name] = migrationColumn{notNull: notNull}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("migration compatibility check failed iterating columns: %w", err)
	}
	return columns, nil
}

func queryMigrationNames(db *sql.DB, query string) (map[string]bool, error) {
	rows, err := db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("migration compatibility check failed inspecting catalog objects: %w", err)
	}
	defer rows.Close()

	names := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("migration compatibility check failed scanning catalog objects: %w", err)
		}
		names[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("migration compatibility check failed iterating catalog objects: %w", err)
	}
	return names, nil
}

func queryMigrationObjects(db *sql.DB, query string) (map[string]bool, error) {
	rows, err := db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("migration compatibility check failed inspecting catalog objects: %w", err)
	}
	defer rows.Close()

	objects := make(map[string]bool)
	for rows.Next() {
		var table, name string
		if err := rows.Scan(&table, &name); err != nil {
			return nil, fmt.Errorf("migration compatibility check failed scanning catalog objects: %w", err)
		}
		objects[table+"."+name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("migration compatibility check failed iterating catalog objects: %w", err)
	}
	return objects, nil
}

func requireNames(version, kind string, present map[string]bool, required []string) error {
	var missing []string
	for _, name := range required {
		if !present[name] {
			missing = append(missing, kind+" "+name)
		}
	}
	if len(missing) > 0 {
		return missingMigrationObjects(version, missing)
	}
	return nil
}

func missingMigrationObjects(version string, missing []string) error {
	return fmt.Errorf("migration %s compatibility check failed: missing %s", version, strings.Join(missing, ", "))
}
