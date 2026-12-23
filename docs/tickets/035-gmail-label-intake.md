# 035: Gmail label intake

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 026, 034
- **Spec:** §13.2

## Goal

Mail the user labels in Gmail (for example `Donna`) becomes a capture, without forwarding.

## Scope

- Gmail API with history ID polling (full resync when the history ID has expired), using the Google OAuth flow from 026 with the minimum added scope.
- A second source in `backend/sources/email/` (`gmail`), untrusted, sharing 034's MIME parsing.
- Config: label name, polling interval, whether to remove the label or add a "processed" label after intake.
- Thread ID and message ID in metadata for 036.

## Out of scope

Email tools (036).

## Acceptance criteria

- [ ] Polling tests with a stubbed Gmail API: each labelled message becomes a capture exactly once across restarts; history ID expiry triggers a safe full resync.
- [ ] Labelling a real email produces a capture (manual test or recorded as pending).

## Notes
