# 036: Gmail label intake

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 025, 035
- **Spec:** §13.2

## Goal

Mail the user labels in Gmail (for example `Donna`) becomes a capture, without forwarding.

## Scope

- Gmail API with history ID polling (full resync when the history ID has expired), using a Google OAuth client with the minimum Gmail scope. Reuse the Google client ID and secret stored for Calendar when they are the same Cloud project; otherwise collect a Gmail client in Settings.
- A second source in `backend/sources/email/` (`gmail`), untrusted, sharing 035's MIME parsing.
- Config: label name, polling interval, whether to remove the label or add a "processed" label after intake.
- Thread ID and message ID in metadata for 037.

## Out of scope

Email tools (037).

## Acceptance criteria

- [ ] Polling tests with a stubbed Gmail API: each labelled message becomes a capture exactly once across restarts; history ID expiry triggers a safe full resync.
- [ ] Labelling a real email produces a capture (manual test or recorded as pending).

## Notes
