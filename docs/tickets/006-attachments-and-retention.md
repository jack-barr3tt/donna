# 006: Attachments and retention

- **Phase:** 1, Foundations
- **Status:** todo
- **Depends on:** 005
- **Spec:** §5.1, §5.2, §6.2

## Goal

Idempotent attachment upload and download, release of captures waiting on images, and the retention job.

## Scope

- `PUT /attachments/{id}` with raw bytes, `Content-Type`, `X-Capture-Id`: stream to disk under a configured storage directory (`storage.path` config; add it to the config struct and example), compute SHA-256, set `uploaded_at`, `bytes`, and `width`/`height` for images. Same ID and same hash returns 200; same ID with a different hash returns 409. Size limit from config.
- `GET /attachments/{id}` streams the file (404 once purged).
- `capture.create` payload lists `attachments` with `id`, `kind` and `content_type`; attachment rows are created then, before bytes arrive.
- When the last image of a capture in `awaiting_attachments` is uploaded, enqueue triage in the same transaction (via the captures service).
- Daily periodic River job: delete files of attachments whose capture's `resolved_at` is older than `retention.audio_after_resolved` (audio) or `retention.images_after_resolved` (images, `0` = keep), set `purged_at`. Idempotent; safe if the file is already missing.
- Pull registers `attachments` metadata so the app knows upload and purge status.

## Out of scope

Image resizing for the model (045).

## Acceptance criteria

- [ ] Re-uploading identical bytes is a no-op returning 200; different bytes return 409.
- [ ] Uploading the final image moves the capture from `awaiting_attachments` to `queued` and enqueues triage exactly once, even with concurrent uploads.
- [ ] Retention test with a fake clock: audio purged 7 days after resolution, images kept with the default config, nothing purged for an unresolved or requeued capture.
- [ ] Large uploads stream without loading the whole file into memory (test with a body larger than a small configured buffer).

## Notes

- Ticket 003's `captures.Create` already inserts attachment rows listed at creation (`kind`, `content_type`, optional `id`) and sets `awaiting_attachments` when any image is present. Ticket 005's `capture.create` accepts the same `attachments` list. Reuse that path; this ticket adds the upload that releases the wait, and registers `attachments` for pull.
