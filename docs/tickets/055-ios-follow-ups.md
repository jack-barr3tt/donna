# 055: iOS follow-ups

- **Phase:** iOS app
- **Status:** todo
- **Depends on:** 047, 037, 038
- **Spec:** §12.2 (Follow-ups)

## Goal

See and cancel the follow-ups Donna has scheduled.

## Scope

- Local table for scheduled captures.
- Follow-ups screen: pending follow-ups by time with instruction and a link to the originating capture; fired ones link to the capture they created; swipe to cancel (`scheduled_capture.cancel`).
- Capture detail shows follow-ups scheduled from it.

## Out of scope

Creating follow-ups manually.

## Acceptance criteria

- [ ] Cancelling offline syncs later; a follow-up that fired before the cancel arrived shows as fired with the server's reason.
- [ ] Fired follow-ups navigate to their capture.

## Notes
