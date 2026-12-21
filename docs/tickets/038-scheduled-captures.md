# 038: Scheduled captures

- **Phase:** 4, Notes, images and lookups
- **Status:** todo
- **Depends on:** 017, 018, 027
- **Spec:** §8.9, §5.1 (`scheduled_captures`), §6.1 (`scheduled_capture.cancel`)

## Goal

Donna can schedule a follow-up capture for itself that, when it fires, is triaged with the current state of the records it refers to.

## Scope

- `scheduled_captures` table and pull registration.
- Core action `capture.schedule` (`at` as an ISO date or datetime, or `after` as an ISO 8601 duration, `instruction`, `refs` as action IDs), default `auto`; validation of `scheduling.max_delay` and `max_chain_depth`; execution inserts the row and a River job scheduled for `run_at` in one transaction; undo cancels if not fired.
- Op `scheduled_capture.cancel`.
- Firing: create a capture with source `scheduled`, `parent_capture_id`, the parent's trust, and trigger `scheduled`; context adds the instruction, a summary of the parent's thread (025) and each ref's current state from its action type's `Refresh` (errors shown as such).
- Eval cases with refs whose fixture state changes between scheduling and firing (for example a task completed versus still open).

## Out of scope

Email reply tracking (043). Web (039). iOS (056) starts after the web client is complete and 045 is done.

## Acceptance criteria

- [ ] Tests with a fake clock: scheduling, firing at `run_at`, cancel before firing, undo cancelling, chain depth and delay limits enforced.
- [ ] A scheduled capture from an untrusted parent cannot auto-execute.
- [ ] The fired run's context includes refreshed ref state.

## Notes
