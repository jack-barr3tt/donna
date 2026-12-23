# 009: Web text capture and inbox

- **Phase:** 1, Foundations
- **Status:** done
- **Depends on:** 005, 006, 008
- **Spec:** §5.2, §6, §7, §12.1

## Goal

Typed and photo capture from the browser, and an inbox showing every capture and its status.

## Scope

- Capture form: text, optional images, `captured_tz` from the browser. Creates the capture through `POST /captures` (or the sync op once that is the documented path) and uploads attachments with `PUT /attachments/{id}`.
- Inbox: list captures from `GET /sync/pull` (or a dedicated list if pull is the wrong fit; prefer pull so later clients stay on the same records). Group by status. Show image thumbnails. Open a detail placeholder with body, status and status reason (expanded in 017).
- Dismiss and requeue with a note, using `capture.dismiss` and `capture.requeue`.
- Refresh the inbox after writes and on an interval or window focus. No offline outbox.

## Out of scope

    20|Voice capture. Approvals (018). Clarifications (022).

## Acceptance criteria

- [x] A typed capture appears in the inbox with the server status.
- [x] A photo capture uploads the image and the capture leaves `awaiting_attachments` when the upload finishes.
- [x] Dismiss and requeue round-trip to the server.

## Notes

- Ticket 005 exposes `GET /sync/pull` with typed `capture` records. Ticket 006 adds `attachment` records (metadata, including `uploaded_at` and `purged_at`) and `PUT`/`GET /attachments/{id}`. Bytes live in RustFS; the web app still talks only to Donna. Prefer pull for the inbox so later clients stay on the same records.
- iOS capture and inbox (042 onwards) start only after the web client is complete, evals and tracing are done, and the inference server (041) is deployed.
- Ticket 008 serves the web app from the Go process. Non-API `GET`/`HEAD` paths are public client routes. The generated client is `web/src/api/generated.ts` (`npm run generate` in `web/`). Use the Orval query and mutation hooks.
- Replace the Inbox placeholder from ticket 008. Add the page under `web/src/pages/` and the route in `web/src/router.tsx`. If `web/src/components/Placeholder.tsx` is unused after this ticket, delete it.
- Capture uses `POST /captures` with a client-generated ID, then `PUT /attachments/{id}`. The generated `putAttachment` client omits `X-Capture-Id` and hard-codes `Content-Type: application/octet-stream`, so the form passes the real type and capture ID in the request options. The stored `content_type` must match that header.
- The inbox lists captures with `GET /captures?since=` (last 24 hours by default), oldest first, and loads the previous day from the top of the list when `GET /captures?until=` shows an older capture. `GET /captures/{id}` includes attachment metadata. Detail is `/inbox/$captureId`, not `/captures/{id}`. The composer sits at the bottom: paperclip, text, and a microphone that becomes Send when there is text or a file. Voice recording stays on iOS.
- Image thumbnails fetch `GET /attachments/{id}` with the device key and show a blob URL. Approvals and Memory still use `Placeholder.tsx`. The inbox page is `web/src/pages/inbox/`.
- Photo upload against live RustFS failed until `S3Store.Put` copied the HTTP stream to a temporary file. See ticket 006 notes and spec §6.2.
