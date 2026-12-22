# 017: Web capture detail

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 009, 016
- **Spec:** §12.1, §8.4.1 (display)

## Goal

See what Donna planned for each capture in the browser: the run's summary, interpretation and proposed actions.

## Scope

- Capture detail: body, images, status, the run's summary and interpretation, and actions rendered from `display` (title, subtitle, icon, link) with rationale and status.
- Load the plan from `GET /captures/{id}`, which already returns rounds and actions.
- Keep the existing browser route `/inbox/$captureId`. Do not use an API path such as `/captures/{id}` as a browser route.
- No per-integration code.

## Out of scope

Approving and rejecting actions (018). Blocking-mode styling and approval-rule settings (025). Clarifications (024). Pure-pass results in the detail view (019).

## Acceptance criteria

- [ ] Opening a capture that has been triaged shows the run summary, interpretation and each proposed action from `display`.
- [ ] Fixture actions of unknown types render from `display` alone.
- [ ] A capture with no actions still shows body, status and the run outcome.

## Notes

- `GET /captures/{id}` already returns rounds and actions from ticket 016. The inbox detail page currently shows body, status and status reason only.
- Approvals stay on the placeholder until ticket 018. If `web/src/components/Placeholder.tsx` is unused after this ticket, leave it; ticket 018 replaces the Approvals page.
