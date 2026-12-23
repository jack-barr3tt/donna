# 033: Follow-ups

- **Phase:** 4, Notes, web, images and follow-ups
- **Status:** todo
- **Depends on:** 023, 029
- **Spec:** §8.9, §8.5.7, §5.1 (`followups`), §12.1

## Goal

Donna can schedule itself to check back later, and the user can see and cancel what is scheduled.

## Scope

- `followups` table with pull registration, and `backend/followups/` in Core.
- `backend/servers/followups/`: impure tool `followup_schedule` (`at` or `after`, `instruction`), default `auto`, calling Core's follow-up service through an interface. Parent capture and call come from the call context.
- Limits `followups.max_delay` and `followups.max_chain_depth`, returned as tool errors.
- Firing: create a capture with source `followup` and the parent's effective trust, in one transaction with marking it fired. The thread includes the parent's thread.
- Op `followup.cancel`.
- Follow-ups page: pending by time with the instruction and a link to the original capture; fired ones link to the capture they created; cancel. Capture detail lists its follow-ups.
- Follow `docs/tools.md`. If the guide is wrong, incomplete or unclear for this server, update it in the same change.

## Out of scope

Creating follow-ups by hand.

## Acceptance criteria

- [ ] Tests with a fake clock: schedule, fire once, cancel before firing, both limits.
- [ ] `after: P1D` keeps the clock time across a clock change.
- [ ] A follow-up from a tainted capture is tainted.
- [ ] The fired capture's prompt includes the parent's calls and their results.
- [ ] Cancelling one that already fired shows the server's reason.
- [ ] The work follows `docs/tools.md`, and the guide is updated if it was wrong or unclear.

## Notes
