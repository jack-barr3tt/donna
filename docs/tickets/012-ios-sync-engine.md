# 012: iOS sync engine

- **Phase:** 1, Foundations
- **Status:** todo
- **Depends on:** 005, 006, 011
- **Spec:** §6, §12.2

## Goal

The device side of sync: an outbox flushed whenever possible, background attachment uploads, and pulls that keep the local mirror current, all working while the app is suspended.

## Scope

- `SyncEngine` in `DonnaKit`: `enqueue(op)` writes to the outbox in the same database transaction as the local change; `flush()` pushes in batches in order, removes `applied` and `duplicate` ops, removes `rejected` ops and records them in a `sync_errors` table shown in Settings; `pull()` loops until `has_more` is false and applies records and tombstones generically by record type.
- Triggers: launch, foreground, `NWPathMonitor` becoming satisfied, after each successful push, silent push (handler wired up in 039), `BGAppRefreshTask`. Single-flight so triggers don't overlap.
- Attachments: background `URLSession` upload tasks from files in the App Group; mapping from task to attachment survives app termination; on success mark uploaded locally and delete the local file; retries on failure.
- Exponential backoff for network errors; auth errors surface in Settings and stop retrying until the key changes.
- Sync status in Settings: last pull, outbox count, pending uploads, errors.

## Out of scope

Capture UI (013). Push notification registration (039).

## Acceptance criteria

- [ ] Unit tests with a stubbed transport: ordering, idempotent retry after a timeout (the same op_id is resent), rejected ops removed and recorded, pull pagination and tombstones applied.
- [ ] An attachment upload started then interrupted by killing the app completes after relaunch (manual test, steps recorded in Notes).
- [ ] With the network off, enqueued ops stay in the outbox; turning it on flushes them without user action.

## Notes

- Ticket 005: `POST /sync/push` results are `applied`, `duplicate` (with the original stored result) or `rejected` with `unknown_reference`, `invalid_state` or `validation`. `GET /sync/pull` records are a `oneOf` with a `type` discriminator; phase 1 emits `capture` and `attachment`, including `seq` and `deleted_at`. Attachment bytes use `PUT`/`GET /attachments/{id}`.
