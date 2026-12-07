# Safe database testing

This document describes the guard every database-backed test must pass before
it opens a connection. It is enforced by `backend/internal/testdb`.

## Absolute rules

- A test never reads `backend/.env`, any other `.env` file, or `DATABASE_URL`.
- A test never uses `DATABASE_URL` or `MIGRATION_DATABASE_URL` as its target.
- A test target is named explicitly with a dedicated `*_TEST_DATABASE_URL`
  variable. If that variable is unset, the test **skips**.
- If the named variable is set, every applicable safety check must pass. Missing
  safety metadata is a **failure**, not a skip.
- No helper prints a DSN, password, token, or connection string. Errors name
  hosts and environment variables only.

## Explicit, non-secret configuration

| Variable | Meaning | Required |
|---|---|---|
| `RCCU_PRODUCTION_DB_HOSTS` | Comma-separated production hostnames. Include both pooled and direct hostnames. | Any remote test target |
| `RCCU_PRODUCTION_SYSTEM_IDENTIFIER` | Production PostgreSQL cluster `system_identifier` (bigint text). Non-secret. | Any remote test target |
| `RCCU_TEST_CLUSTER_ADMIN_DATABASE_URL` | Optional test-only privileged connection to the **disposable test cluster**, used only to read `system_identifier`. | Optional |
| `RCCU_TEST_DB_SENTINEL_TOKEN` | Expected token in the pre-provisioned sentinel row. | Remote and destructive tests |
| `RCCU_ALLOW_REMOTE_TEST_DB` | Must be `1` to permit a non-loopback test target. | Remote |
| `RCCU_ALLOW_DESTRUCTIVE_DB_TESTS` | Must be `1` for DDL/schema tests. | Destructive |
| `RCCU_REQUIRE_CLUSTER_IDENTITY` | When `1`, require server-observed cluster identity even for a local target. | Optional |

No real values belong in the repository, examples, chat, or reports.

## Target checks, in order

1. The test DSN variable name is not `DATABASE_URL` or
   `MIGRATION_DATABASE_URL`.
2. The variable is set; otherwise the test skips.
3. The DSN destination is parsed strictly:
   - URL and PostgreSQL key-value forms are supported;
   - connection-service DSNs (`service=`, `servicefile=`), multi-host DSNs, and
     unrecognised formats are refused;
   - an unparseable or unreadable destination is **not** treated as local;
   - a port must be one numeric value in `1..65535`; empty, zero,
     out-of-range, non-numeric, repeated, or conflicting ports are refused;
   - host matching is exact: leading or trailing whitespace makes a host
     non-local (for example, `host=' localhost '` and `PGHOST=' localhost '`
     are not local), including the `PGHOST` fallback.
4. The destination is not the application's own database server and not any
   host in `RCCU_PRODUCTION_DB_HOSTS`.
5. A non-local destination requires `RCCU_ALLOW_REMOTE_TEST_DB=1`.
6. A remote destination additionally requires the production host list, the
   production system identifier, and the sentinel token.
7. A destructive test requires `RCCU_ALLOW_DESTRUCTIVE_DB_TESTS=1`, a database
   name containing `test`, and a valid sentinel row — **including on loopback**,
   because a loopback hostname alone does not prove a database is disposable.
8. When identity verification is required, the test connection's
   `system_identifier` is read from the server. If the test role cannot read
   `pg_control_system()`, a test-only privileged connection may be supplied;
   that connection must be verified to reach the same cluster. If identity
   cannot be verified for a remote target, the test fails closed.

## Sentinel

The sentinel table is provisioned **out of band** in the disposable test
database, for example by the operator who creates that database:

```sql
CREATE TABLE rccu_test_sentinel (
    token      TEXT PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

A random token is inserted and the same value is exported as
`RCCU_TEST_DB_SENTINEL_TOKEN`. The guarded helper only reads the row and
compares the token; it never creates the table, never inserts, and never runs
this SQL itself. Do not run this against a production database.

## Remote testing

Remote testing is deliberately difficult. A remote target is accepted only when
all of the following are true:

- `RCCU_ALLOW_REMOTE_TEST_DB=1`;
- its host is not the application's server and not in the production host list;
- the production system identifier is configured and differs;
- the sentinel row exists with the expected token;
- cluster identity can be read and (if supplied) the privileged connection
  reaches the same cluster.

Otherwise the test fails. It does not silently downgrade to a local check.

## Restricted runtime role (future task)

The C1 guard does not provision database roles. Tests that require a restricted
role (for example, proving refund-table `INSERT`/`UPDATE`/`DELETE` are denied)
take an additional explicitly named DSN and skip until a separate DBA task has
provisioned that role. Those tests must never grant privileges themselves.
