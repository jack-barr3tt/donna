# 005: Sync push and pull

- **Phase:** 1, Foundations
- **Status:** done
- **Depends on:** 003
- **Spec:** §6, §6.1, §6.3, §6.4

## Goal

The offline-first sync protocol: idempotent op push and cursor-based pull, with an op registry that later tickets extend.

## Scope

- `backend/sync/`: an op registry mapping op type to a handler `func(ctx, tx, op) (Result, error)`. Phase 1 registers `capture.create`, `capture.transcript`, `capture.dismiss`, `capture.requeue` (delegating to the captures service). Later tickets register their own ops (clarifications, actions, memories, scheduled captures) without editing this package's core.
- `POST /sync/push`: apply ops in order, each in its own transaction with its `applied_ops` row; a repeated `op_id` returns the stored result; results are `applied`, `duplicate` or `rejected` with a machine-readable reason (`unknown_reference`, `invalid_state`, `validation`). Batch size limit (config).
- `GET /sync/pull?since=&limit=`: a pull registry, where each syncable table registers a query returning rows with `seq > since`. Merge by `seq`, include tombstones, return `next` and `has_more`. Phase 1 registers `captures`. Rows are serialised as typed records in the OpenAPI spec (one schema per record type, in a `oneOf` with a `type` discriminator).
- Server-to-device `seq` ordering must be safe under concurrent writes: a row committed later with a lower `seq` must not be skipped. Use the standard fix (pull only up to the lowest `seq` of in-flight transactions, e.g. via `pg_snapshot_xmin` tracking or a `seq` assigned at commit through a deferred trigger) and document the choice in Notes.

## Out of scope

Attachments (006). Ops for later features.

## Acceptance criteria

- [x] Pushing the same batch twice applies once; the second response marks every op `duplicate` with the original result.
- [x] A rejected op does not stop later ops in the batch.
- [x] Pull pagination returns every row exactly once across pages, including tombstones.
- [x] A concurrency test (two transactions committing out of `seq` order) shows no row is missed by a client pulling in between.
- [x] OpenAPI documents every op payload and record type.

## Notes

- Pull uses `pg_snapshot_xmin` tracking rather than assigning `seq` at commit. `seq` is still set by the existing insert/update trigger. A pull runs in one `REPEATABLE READ` snapshot and returns only rows whose `xmin::text::bigint` is less than `pg_snapshot_xmin(pg_current_snapshot())::text::bigint` (`xid` has no `<` operator; the cast is safe until xid wraparound, which this single-tenant database will not hit in practice). A row written by a transaction that is not older than the oldest in-flight transaction is withheld, so a client pulling between two out-of-order commits cannot skip the lower `seq`. Spec §6.3 records this.
- Phase 1 ops and the `captures` pull source are registered from `main.go` via `sync.RegisterCaptures`. Later tickets add their own `RegisterOp` / `RegisterPull` calls without changing push or pull.
- `capture.create` takes `attachments` (`id`, `kind`, `content_type`), matching `POST /captures`. Ticket 006 still owns upload.
- Config: `sync.push_batch_limit` (default 100) and `sync.pull_limit` (default 500).
- `captures.CreateTx`, `DismissTx`, `RequeueTx` and `SetTranscriptTx` apply on the push transaction so the capture write and `applied_ops` row commit together.
