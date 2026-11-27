#!/usr/bin/env bash
set -euo pipefail

# Strict isolation reset + deterministic fixture seed for acceptance_test_db ONLY.
# Never modifies fixtures.sql or backend/.env, and refuses non-isolated targets.

DB_URL="${ACCEPTANCE_DB_URL:-postgres://postgres@/acceptance_test_db?host=/tmp&port=5433&sslmode=disable}"
FIXTURES_FILE="${FIXTURES_FILE:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/frontend/tests/e2e/fixtures.sql}"
# Bcrypt (cost 4) hash of default E2E test password "Passw0rd!Test" (matches fixtures.sql line 8).
FIXTURE_BCRYPT_HASH='$2a$04$0RBR/knYZ2XjhgTEceYtIeuvgVzFG9S3LqxVZCA2hIizC.EDUW0xS'

case "$DB_URL" in
  *neon*|*supabase*|*render*|*.com*|*.net*|*.org*|*.io*)
    echo "REFUSED: Target database URL appears non-local or external: $DB_URL" >&2
    exit 1
    ;;
esac

if [[ "$DB_URL" != *"acceptance_test_db"* ]]; then
  echo "REFUSED: ACCEPTANCE_DB_URL must target acceptance_test_db exclusively." >&2
  exit 1
fi

if [[ ! -f "$FIXTURES_FILE" ]]; then
  echo "ERROR: fixtures.sql not found at $FIXTURES_FILE" >&2
  exit 1
fi

# Verify live server identity via SQL before touching any table.
psql "$DB_URL" -v ON_ERROR_STOP=1 <<'SQL'
DO $$
DECLARE
    db_name text := current_database();
    srv_port text := current_setting('port');
    srv_addr inet := inet_server_addr();
BEGIN
    IF db_name <> 'acceptance_test_db' THEN
        RAISE EXCEPTION 'Refusing reset: current_database() is %, expected acceptance_test_db', db_name;
    END IF;
    IF srv_port <> '5433' THEN
        RAISE EXCEPTION 'Refusing reset: port is %, expected 5433', srv_port;
    END IF;
    IF srv_addr IS NOT NULL AND NOT (srv_addr << '127.0.0.0/8'::inet) THEN
        RAISE EXCEPTION 'Refusing reset: non-local server address %', srv_addr;
    END IF;
END $$;

TRUNCATE TABLE
    payment_approval_events,
    payment_settlements,
    payments,
    fee_structures,
    result_audit_logs,
    result_deletions,
    result_publications,
    result_remarks,
    results,
    promotion_history,
    student_attendance,
    teacher_attendance,
    admission_notifications,
    account_activation_tokens,
    parent_activation_tokens,
    password_reset_tokens,
    parent_email_outbox,
    sms_outbox,
    parent_children,
    parents,
    class_teacher_assignments,
    teacher_assignments,
    students,
    teachers,
    notices,
    feedback,
    gallery_items,
    sessions,
    school_royalty,
    admin_credentials,
    terms,
    academic_sessions
RESTART IDENTITY CASCADE;

DELETE FROM classes
WHERE name NOT IN (
    'Primary 1','Primary 2','Primary 3','Primary 4','Primary 5','Primary 6',
    'JSS 1','JSS 2','JSS 3','SS 1','SS 2','SS 3'
);
SQL

sed "s|__PASSWORD_HASH__|$FIXTURE_BCRYPT_HASH|g" "$FIXTURES_FILE" \
  | psql "$DB_URL" -v ON_ERROR_STOP=1

psql "$DB_URL" -v ON_ERROR_STOP=1 -c "
SELECT 'students' AS tbl, count(*) FROM students
UNION ALL SELECT 'teachers', count(*) FROM teachers
UNION ALL SELECT 'parents', count(*) FROM parents
UNION ALL SELECT 'payments', count(*) FROM payments
UNION ALL SELECT 'classes', count(*) FROM classes
UNION ALL SELECT 'feedback', count(*) FROM feedback
UNION ALL SELECT 'notices', count(*) FROM notices
ORDER BY tbl;"
