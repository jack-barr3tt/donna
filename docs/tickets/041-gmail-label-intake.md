# 041: Gmail label intake

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 020, 040
- **Spec:** §13.2

## Goal

Mail the user labels in Gmail (for example `Donna`) becomes a capture, without forwarding.

## Scope

- Gmail API with history ID polling (full resync when the history ID has expired), OAuth via the existing Google flow from 020 with the minimum added scope (read-only plus label modify if Donna removes the label after intake).
- A second capture source in the email integration (`gmail`), untrusted, sharing 040's MIME parsing.
- Config: label name, polling interval, whether to remove the label or add a "processed" label after intake.
- Thread ID and message ID stored in metadata for 042.

## Out of scope

Sending (042).

## Acceptance criteria

- [ ] History polling tests with a stubbed Gmail API: new labelled messages become captures exactly once across restarts; history ID expiry triggers a safe full resync.
- [ ] Labelling a real email produces a capture (manual test or recorded as pending).

## Notes
