# 002: Database, migrations and job queue

- **Phase:** 1, Foundations
- **Status:** done
- **Depends on:** 001
- **Spec:** §2.1, §5, §5.1, §5.2

## Goal

Postgres schema management with goose, the sync sequence infrastructure, the phase 1 core tables, River set up behind `backend/jobs/`, and a test helper that gives every test a real database.

## Scope

- `migrate-local` wrapper script that loads `backend/.env` and runs goose against `database/migrations`. The goose CLI is pinned as a Go tool in `backend/`.
- `database/schema.sql`: `CREATE EXTENSION vector`; global sequence `sync_seq`; a trigger function that sets `seq = nextval('sync_seq')` on insert and update; tables `captures` (all columns in §5.1, including `trust`, `parent_capture_id`, `resolved_at`), `attachments`, `applied_ops`, `devices` (id, name, API key hash, APNs token, created_at, last_seen_at). Status columns are `text` with check constraints listing the values in §5.2.
- Integration tables stay in `backend/integrations/<name>/schema.sql`; the ticket that adds them also adds a goose migration. Core tables never reference them.
- First migration committed to `database/migrations/`.
- The service does not apply goose migrations itself (the deploy entrypoint does, 008). At startup it checks the goose version table is current and refuses to start otherwise.
- `backend/jobs/`: River client construction, `rivermigrate` run at startup into schema `river`, queues `triage` (MaxWorkers 1) and `default`, a helper to insert a job inside a pgx transaction, worker registration API for other packages, and River UI mounted behind auth later (leave a TODO for 003).
- `backend/internal/testdb`: starts one pgvector container per test package with testcontainers-go, applies the goose migrations, and gives each test an isolated database (template database clone).

## Out of scope

Tables owned by later tickets (they add their own). Captures logic (003).

## Acceptance criteria

- [x] `./migrate-local up` on an empty database succeeds; `./migrate-local status` reports every migration applied.
- [x] Test: inserting and updating a `captures` row sets increasing `seq` values.
- [x] Test: a job inserted in a transaction that rolls back is not in `river_job`; one that commits is, and a registered test worker runs it.
- [x] Startup fails with a clear message when migrations are pending.

## Notes

- Atlas was dropped: without a Pro login it skips extensions, sequences, functions and triggers, and `migrate lint` requires Pro. Goose is MIT-licensed and applies hand-written SQL, including those objects.
- `./migrate-local` with no arguments runs `status`. Apply with `./migrate-local up`. `DONNA_MIGRATIONS_DIR` overrides the migrations path; otherwise the service walks up from the working directory to `database/migrations`.
- Startup requires `DATABASE_URL`, checks goose is current, then runs `rivermigrate` into schema `river`. It does not apply goose migrations.
- River refuses `Start` until a worker is registered. Ticket 003 registers the placeholder triage worker and starts the client from `main.go`.
- Tests that need Postgres call `testdb.Open(t)` (migrated clone) or `testdb.OpenEmpty(t)`. Each test package starts its own pgvector container.
- PL/pgSQL in goose files must be wrapped in `-- +goose StatementBegin` / `-- +goose StatementEnd`.
