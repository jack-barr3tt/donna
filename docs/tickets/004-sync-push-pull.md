# 004: Sync push and pull

- **Phase:** 1, Foundations
- **Status:** todo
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

Attachments (005). Ops for later features.

## Acceptance criteria

- [ ] Pushing the same batch twice applies once; the second response marks every op `duplicate` with the original result.
- [ ] A rejected op does not stop later ops in the batch.
- [ ] Pull pagination returns every row exactly once across pages, including tombstones.
- [ ] A concurrency test (two transactions committing out of `seq` order) shows no row is missed by a client pulling in between.
- [ ] OpenAPI documents every op payload and record type.

## Notes
