# 009: Web text capture and inbox

- **Phase:** 1, Foundations
- **Status:** todo
- **Depends on:** 005, 006, 008
- **Spec:** §5.2, §6, §7, §12.1

## Goal

Typed and photo capture from the browser, and an inbox showing every capture and its status.

## Scope

- Capture form: text, optional images, `captured_tz` from the browser. Creates the capture through `POST /captures` (or the sync op once that is the documented path) and uploads attachments with `PUT /attachments/{id}`.
- Inbox: list captures from `GET /sync/pull` (or a dedicated list if pull is the wrong fit; prefer pull so later clients stay on the same records). Group by status. Show image thumbnails. Open a detail placeholder with body, status and status reason (expanded in 027).
- Dismiss and requeue with a note, using `capture.dismiss` and `capture.requeue`.
- Refresh the inbox after writes and on an interval or window focus. No offline outbox.

## Out of scope

    20|Voice capture. Approvals (027). Clarifications (030).

## Acceptance criteria

- [ ] A typed capture appears in the inbox with the server status.
- [ ] A photo capture uploads the image and the capture leaves `awaiting_attachments` when the upload finishes.
- [ ] Dismiss and requeue round-trip to the server.

## Notes

- Ticket 005 exposes `GET /sync/pull` with typed `capture` records. Ticket 006 adds `attachment` records (metadata, including `uploaded_at` and `purged_at`) and `PUT`/`GET /attachments/{id}`. Bytes live in RustFS; the web app still talks only to Donna. Prefer pull for the inbox so later clients stay on the same records.
- iOS capture and inbox (011 onwards) start after this ticket is done.
- Ticket 008 serves the web app from the Go process. Non-API `GET`/`HEAD` paths are public client routes. The generated client is `web/src/api/generated.ts` (`npm run generate` in `web/`). Use the Orval query and mutation hooks.
- Replace the Inbox placeholder from ticket 008. Add or change screens in `web/src/router.tsx`. If `web/src/components/Placeholder.tsx` is unused after this ticket, delete it.
