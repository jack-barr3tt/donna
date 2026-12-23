# 017: Web capture detail

- **Phase:** 2, Triage v1
- **Status:** done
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

- [x] Opening a capture that has been triaged shows the run summary, interpretation and each proposed action from `display`.
- [x] Fixture actions of unknown types render from `display` alone.
- [x] A capture with no actions still shows body, status and the run outcome.

## Notes

- This ticket records what was built at the time. The current design is in spec §3.2 and §8; ticket 018 moves this page to rounds, plans and tool calls. Ticket numbers above 017 mentioned here refer to an earlier plan.
- Capture detail stays at `/inbox/$captureId` and loads `GET /captures/{id}`, including `rounds`. Each round shows its summary, outcome, and any plan calls.
- Capture detail now shows rounds, plans and tool calls from `GET /captures/{id}`. Approvals stay on the placeholder until 021. `web/src/components/Placeholder.tsx` is still used by Approvals and Memory.
