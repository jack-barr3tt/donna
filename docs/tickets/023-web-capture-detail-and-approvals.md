# 023: Web capture detail and approvals

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 009, 017
- **Spec:** §12.1, §8.4.1 (display)

## Goal

See what Donna planned for each capture and approve or reject its actions in the browser.

## Scope

- Capture detail: body, images, status, the run's summary and interpretation, and actions rendered from `display` (title, subtitle, icon, link) with rationale and status.
- Approvals screen: proposed actions grouped by capture and round; approve, reject with an optional reason, and approve all.
- Inbox counts for "needs approval".
- No per-integration code.

## Out of scope

    20|Blocking-mode styling and approval-rule settings (027). Clarifications (025).

## Acceptance criteria

- [ ] Fixture actions of unknown types render from `display` alone.
- [ ] Approve, reject and approve-all reach the server and the UI shows the new statuses.
- [ ] A server rejection (`invalid_state`) shows why.

## Notes

- Replace the Approvals placeholder from ticket 008. Add the page under `web/src/pages/` and the route in `web/src/router.tsx`. Do not use an API path such as `/captures/{id}` as a browser route. If `web/src/components/Placeholder.tsx` is unused after this ticket, delete it.
- The inbox is a chronological thread, not grouped by status. Add the "needs approval" count without restoring status groups unless the spec changes again. `GET /captures` and `GET /captures/{id}` already return attachment metadata.
