# 015: Web text capture and inbox

- **Phase:** 1, Foundations
- **Status:** todo
- **Depends on:** 005, 006, 014
- **Spec:** §5.2, §6, §7, §12.2

## Goal

Typed and photo capture from the browser, and an inbox showing every capture and its status.

## Scope

- Capture form: text, optional images, `captured_tz` from the browser. Creates the capture through `POST /captures` (or the sync op once that is the documented path) and uploads attachments with `PUT /attachments/{id}`.
- Inbox: list captures from `GET /sync/pull` (or a dedicated list if pull is the wrong fit; prefer pull so the web app stays on the same records as iOS). Group by status. Show image thumbnails. Open a detail placeholder with body, status and status reason (expanded in 028).
- Dismiss and requeue with a note, using the same ops as iOS.
- Refresh the inbox after writes and on an interval or window focus. No offline outbox.

## Out of scope

    20|Voice capture. Approvals (028). Clarifications (031).

## Acceptance criteria

- [ ] A typed capture appears in the inbox with the server status.
- [ ] A photo capture uploads the image and the capture leaves `awaiting_attachments` when the upload finishes.
- [ ] Dismiss and requeue round-trip to the server.

## Notes

- Ticket 005 exposes `GET /sync/pull` with typed `capture` records. Prefer that for the inbox so the web app stays on the same records as iOS.
