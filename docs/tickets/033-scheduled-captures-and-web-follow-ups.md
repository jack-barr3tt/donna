# 033: Scheduled captures and web follow-ups

- **Phase:** 4, Notes, images and search
- **Status:** todo
- **Depends on:** 009, 017, 018, 019, 020, 025
- **Spec:** §8.9, §5.1 (`scheduled_captures`), §6.1 (`scheduled_capture.cancel`), §12.1

## Goal

Donna can schedule a follow-up capture for itself. When it fires, the model can look up the records it refers to with pure actions. From the browser, see and cancel those follow-ups.

## Scope

- `scheduled_captures` table and pull registration.
- Add impure tool `capture.schedule` to the core MCP server from 020 (`at` as an ISO date or datetime, or `after` as an ISO 8601 duration, `instruction`, `refs` as action IDs), default `auto`; validation of `scheduling.max_delay` and `max_chain_depth`; execution inserts the row and a River job scheduled for `run_at` in one transaction; undo cancels if not fired. The Follow-ups screen stays on the HTTP API.
- Op `scheduled_capture.cancel`.
- Firing: create a capture with source `scheduled`, `parent_capture_id`, the parent's trust, and trigger `scheduled`; the prompt adds the instruction, a summary of the parent's thread (024) and the refs with their stored `display`. The model uses pure actions to read current state.
- Follow-ups screen: pending follow-ups by time with instruction and a link to the originating capture; fired ones link to the capture they created; cancel.
- Capture detail shows follow-ups scheduled from it.

## Out of scope

Email reply tracking (036). Creating follow-ups manually. iOS (051) starts after the web client is complete and 040 is done.

## Acceptance criteria

- [ ] Tests with a fake clock: scheduling, firing at `run_at`, cancel before firing, undo cancelling, chain depth and delay limits enforced.
- [ ] A scheduled capture from an untrusted parent cannot auto-execute.
- [ ] The fired run's prompt includes the instruction, parent thread and refs; current record state is left for pure actions.
- [ ] Cancelling a follow-up in the browser reaches the server; a follow-up that already fired shows as fired with the server's reason.
- [ ] Fired follow-ups navigate to their capture.

## Notes

- Add the Follow-ups page under `web/src/pages/` and the route in `web/src/router.tsx`. Do not use an API path such as `/captures/{id}` as a browser route.
