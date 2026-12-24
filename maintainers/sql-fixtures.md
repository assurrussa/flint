# SQL & External Service Test Fixtures

Use `make check-fast` while editing and `make check` for SQLite and browser tests.
`make verify-release` provisions disposable PostgreSQL, MySQL and Redis.
Use `make check-all-docker` for just the full SQL matrix.

When running `make test-integration-db`, `make check-all`, or `make coverage-all`
against external databases, supply **dedicated empty disposable databases** for
each fixture below. Tests run migrations, write rows, and may clean up tables.

## Core Integration & Starter Fixtures (`make test-integration-db`)

- `FLINT_TEST_POSTGRES_URL`, `FLINT_TEST_MYSQL_URL` — Starter application tests
- `FLINT_TEST_INBOX_POSTGRES_URL`, `FLINT_TEST_INBOX_MYSQL_URL` — Notification inbox delivery and reads
- `FLINT_TEST_MCP_QUEUE_POSTGRES_URL`, `FLINT_TEST_MCP_QUEUE_MYSQL_URL` — Queued MCP session invalidation checks
- `FLINT_TEST_ANALYTICS_POSTGRES_URL`, `FLINT_TEST_ANALYTICS_MYSQL_URL` — Analytics publication tests
- `FLINT_TEST_IMPORT_POSTGRES_URL`, `FLINT_TEST_IMPORT_MYSQL_URL` — Resource imports on a separate business database
- `FLINT_TEST_IMPORT_PANEL_POSTGRES_URL`, `FLINT_TEST_IMPORT_PANEL_MYSQL_URL` — Panel DB for queued imports
- `FLINT_TEST_BACKGROUND_IMPORT_POSTGRES_URL`, `FLINT_TEST_BACKGROUND_IMPORT_MYSQL_URL` — Target DB for queued imports

Optional import fixtures (also required by `make coverage-all`):

- `FLINT_TEST_IMPORT_SHARED_POSTGRES_URL`, `FLINT_TEST_IMPORT_SHARED_MYSQL_URL` — Rollback when a resource uses the panel writer
- `FLINT_TEST_IMPORT_MIXED_POSTGRES_URL`, `FLINT_TEST_IMPORT_MIXED_MYSQL_URL` — Queued write from a SQLite panel to PostgreSQL/MySQL

## Strict Doctor Fixtures

- `FLINT_TEST_DOCTOR_POSTGRES_URL`, `FLINT_TEST_DOCTOR_MYSQL_URL` — Used by `go test -count=1 -run TestDoctorStrictIndependentLogin ./e2etest` (migrates and removes a required column; supply fresh empty databases every run)

## Browser SQL Matrix Fixtures (`scripts/test-sql-matrix.sh`)

Each matrix runs 6 cells: `(SQLite, PostgreSQL, MySQL) × (React, Vue)`:

- **Sections** (`make test-browser-sections-matrix`):
  `FLINT_TEST_SECTIONS_{REACT,VUE}_{POSTGRES,MYSQL}_URL`
- **Action Forms** (`make test-browser-action-forms-matrix`):
  `FLINT_TEST_ACTION_FORMS_{REACT,VUE}_{POSTGRES,MYSQL}_URL`
- **Batch Edit** (`make test-browser-batch-edit-matrix`):
  `FLINT_TEST_BATCH_EDIT_{REACT,VUE}_{POSTGRES,MYSQL}_URL`

## RBAC Fanout & Redis Fixtures (`make coverage-all`)

- `FLINT_TEST_RBAC_FANOUT_PRIMARY_URL`, `FLINT_TEST_RBAC_FANOUT_STALE_URL` — Two distinct PostgreSQL databases
- `FLINT_TEST_REDIS_SOCKET` — Disposable Redis Unix socket path
