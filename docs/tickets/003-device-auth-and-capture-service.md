# 003: Device auth and capture service

- **Phase:** 1, Foundations
- **Status:** todo
- **Depends on:** 002
- **Spec:** §5.1, §5.2, §7

## Goal

Per-device API key authentication and a `captures` service that owns capture creation and status transitions, exposed through the simple capture endpoints.

## Scope

- API keys: `donna apikey create --name <device>` subcommand prints a random key once and stores its SHA-256 hash on a new `devices` row; `donna apikey revoke`. Bearer auth middleware on every route except `/health`; it records `last_seen_at`. Mount River UI under `/river` behind the same auth.
- `backend/captures/`: `Create` (insert capture, then either enqueue a `triage` job in the same transaction or set `awaiting_transcript` or `awaiting_attachments` per §5.2), `Dismiss`, `Requeue(note)`, `Retry`, and a single `transition` function that enforces the state machine in §5.2, sets and clears `resolved_at`, and rejects illegal transitions. Creation is idempotent on `id`.
- A placeholder `triage` worker that logs and marks the capture `no_action` with reason "triage not implemented", replaced by 017.
- OpenAPI: `POST /captures` (body, source, captured_at, captured_tz, metadata; server generates the ID if absent), `GET /captures/{id}`, `POST /captures/{id}/retry`, `POST /devices` (register APNs token for the calling device). Regenerate and implement.
- `capture.requeue` notes need the synthetic clarification described in §5.2; until 025 exists, store the note in `metadata.notes[]` and add a note to ticket 025 to migrate it.

## Out of scope

Sync ops (004), attachments upload (005).

## Acceptance criteria

- [ ] Requests without a valid key get 401; a revoked key stops working.
- [ ] Table-driven tests cover every legal and illegal transition in §5.2, including `resolved_at` set on final states and cleared on requeue.
- [ ] `POST /captures` twice with the same ID creates one capture and one job.
- [ ] A voice capture with an empty body goes to `awaiting_transcript`; a capture listing image attachments not yet uploaded goes to `awaiting_attachments`; others enqueue triage.

## Notes

- River refuses `Start` until at least one worker is registered. After adding the placeholder triage worker, start the client from `main.go` and stop it on shutdown.
