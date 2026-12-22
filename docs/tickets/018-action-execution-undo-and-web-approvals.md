# 018: Action execution, undo and web approvals

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 016, 017
- **Spec:** §8.1 (execute), §8.4.1, §8.6 (rule 4), §6.1 (action ops), §12.1

## Goal

Approve or reject Donna's proposed actions in the browser. Approved actions execute through their integration in dependency order, record what they did, and can be undone.

## Scope

- Sync ops `action.approve`, `action.reject` (with optional `reason`, stored), `action.undo`, registered in the sync op registry; reject or approve on an action that has moved on returns `invalid_state`.
- On approval, enqueue an execution job per action whose dependencies are all `done`; when an action finishes, enqueue dependents that became ready. Each job: resolve `@` references to the referenced actions' `external_ref`, call `Execute`, store `external_ref`, `undo`, `executed_at`, refresh `display`, set `done` or `failed` with the error.
- Dependents of a rejected or failed action become `cancelled`.
- Capture status updates per §5.2 when all actions are settled (`actioned` or `dismissed`).
- Undo job: call the type's `Undo` with `external_ref` and `undo`, set `undone`; failures (for example "edited since") keep `done` and store the message for the app.
- Execution is idempotent under retries: an action already `done` is skipped; integrations receive the action ID as an idempotency key.
- An integration that is disabled when its action is approved or undone fails it with "integration disabled".
- Approvals screen: proposed actions grouped by capture and round; approve, reject with an optional reason, and approve all.
- Reuse the action rendering from capture detail (017).
- Inbox counts for "needs approval".
- No per-integration UI code.

## Out of scope

Approval rules, action log and settings (025). Clarifications (024).

## Acceptance criteria

- [ ] Tests with the toy integration: approving a plan of three actions where the third references the first executes them in order with the reference resolved.
- [ ] Rejecting an action cancels its dependents; the capture ends `actioned` or `dismissed` correctly.
- [ ] Undo calls the integration with the stored data; a failing undo leaves the action `done` with a message.
- [ ] A crashed execution job retried by River does not execute twice.
- [ ] Fixture actions of unknown types render from `display` alone.
- [ ] Approve, reject and approve-all in the browser reach the server and the UI shows the new statuses.
- [ ] A server rejection (`invalid_state`) shows why.

## Notes

- Replace the Approvals placeholder from ticket 008. Add the page under `web/src/pages/` and the route in `web/src/router.tsx`. Do not use an API path such as `/captures/{id}` as a browser route. If `web/src/components/Placeholder.tsx` is unused after this ticket, delete it.
- The inbox is a chronological thread, not grouped by status. Add the "needs approval" count without restoring status groups unless the spec changes again.
- Capture detail (017) can land first so a triaged capture is readable before this ticket. Reuse `web/src/components/ActionCard.tsx` for action rendering.
