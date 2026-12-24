# 043: iOS text capture and inbox

- **Phase:** iOS app
- **Status:** todo
- **Depends on:** 042
- **Spec:** §5.2, §12.2

## Goal

Typed capture that saves instantly offline, and an inbox showing every capture and its status.

## Scope

- Capture screen: opens to a focused text field; "Save" writes the capture (UUID generated on device, `captured_at`, `captured_tz` from the device, `trust: trusted`) and the `capture.create` op in one transaction, then confirms. No network wait. Placeholders for the record and camera buttons (044, 045).
- Inbox: captures from the local database grouped by status (needs answer, needs approval, paused, waiting, recently actioned, failed), live-updating via GRDB observation; swipe to dismiss (`capture.dismiss`); a "Waiting for inference" hint when `/api/health` (cached from the last sync) reports inference down.
- Capture detail placeholder showing body, status and status reason (expanded in 046).
- Requeue with note from the detail screen, and "Continue" on a paused capture (both `capture.requeue`).

## Out of scope

Voice, photos, intents, share extension.

## Acceptance criteria

- [ ] UI test: in airplane mode on a simulator, a typed capture appears in the inbox immediately with status `received` and sits in the outbox.
- [ ] After the network returns, the capture reaches the server and its status updates in the inbox without user action.
- [ ] Dismiss and requeue round-trip to the server.

## Notes

- The web inbox (009) is a chronological thread with a 24-hour window and a bottom composer. Match that list order on iOS where it fits the phone; keep offline capture and the local database.
