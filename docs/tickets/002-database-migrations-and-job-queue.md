# 002: Database, migrations and job queue

- **Phase:** 1, Foundations
- **Status:** todo
- **Depends on:** 001
- **Spec:** §2.1, §5, §5.1, §5.2

## Goal

Postgres schema management with Atlas, the sync sequence infrastructure, the phase 1 core tables, River set up behind `backend/jobs/`, and a test helper that gives every test a real database.

## Scope

- `atlas.hcl` with `local` and `ci` environments; dev database `docker://pgvector/pgvector/pg17/dev` (or current) so `CREATE EXTENSION vector` works; `atlas-local` wrapper script that loads `backend/.env` and runs `atlas` with the given arguments.
- `database/schema.sql`: `CREATE EXTENSION vector`; global sequence `sync_seq`; a trigger function that sets `seq = nextval('sync_seq')` on insert and update; tables `captures` (all columns in §5.1, including `trust`, `parent_capture_id`, `resolved_at`), `attachments`, `applied_ops`, `devices` (id, name, API key hash, APNs token, created_at, last_seen_at). Status columns are `text` with check constraints listing the values in §5.2.
- The schema source in `atlas.hcl` must be able to include integration schema files (`backend/integrations/*/schema.sql`) later. Verify Atlas supports a list of SQL file sources without Atlas Pro (`composite_schema` is Pro); if it doesn't, choose another approach and update spec §5.1 and AGENTS.md.
- First migration generated and committed to `database/migrations/`.
- The service does not apply Atlas migrations itself (the deploy entrypoint does, 007). At startup it checks the Atlas revision table is current and refuses to start otherwise.
- `backend/jobs/`: River client construction, `rivermigrate` run at startup into schema `river`, queues `triage` (MaxWorkers 1) and `default`, a helper to insert a job inside a pgx transaction, worker registration API for other packages, and River UI mounted behind auth later (leave a TODO for 003).
- `backend/internal/testdb`: starts one pgvector container per test package with testcontainers-go, applies the Atlas migrations, and gives each test an isolated database (template database clone).

## Out of scope

Tables owned by later tickets (they add their own). Captures logic (003).

## Acceptance criteria

- [ ] `./atlas-local migrate apply` on an empty database succeeds; `migrate lint` is clean.
- [ ] Test: inserting and updating a `captures` row sets increasing `seq` values.
- [ ] Test: a job inserted in a transaction that rolls back is not in `river_job`; one that commits is, and a registered test worker runs it.
- [ ] Startup fails with a clear message when migrations are pending.

## Notes
