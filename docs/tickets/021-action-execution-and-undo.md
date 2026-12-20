# 021: Action execution and undo

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 020
- **Spec:** §8.1 (execute), §8.4.1, §8.6 (rule 4), §6.1 (action ops)

## Goal

Approved actions execute through their integration in dependency order, record what they did, and can be undone.

## Scope

- Sync ops `action.approve`, `action.reject` (with optional `reason`, stored), `action.undo`, registered in the sync op registry; reject or approve on an action that has moved on returns `invalid_state`.
- On approval, enqueue an execution job per action whose dependencies are all `done`; when an action finishes, enqueue dependents that became ready. Each job: resolve `@` references to the referenced actions' `external_ref`, call `Execute`, store `external_ref`, `undo`, `executed_at`, refresh `display`, set `done` or `failed` with the error.
- Dependents of a rejected or failed action become `cancelled`.
- Capture status updates per §5.2 when all actions are settled (`actioned` or `dismissed`).
- Undo job: call the type's `Undo` with `external_ref` and `undo`, set `undone`; failures (for example "edited since") keep `done` and store the message for the app.
- Execution is idempotent under retries: an action already `done` is skipped; integrations receive the action ID as an idempotency key.
- An integration that is disabled when its action is approved or undone fails it with "integration disabled".

## Out of scope

Automatic execution and blocking rules (032).

## Acceptance criteria

- [ ] Tests with the toy integration: approving a plan of three actions where the third references the first executes them in order with the reference resolved.
- [ ] Rejecting an action cancels its dependents; the capture ends `actioned` or `dismissed` correctly.
- [ ] Undo calls the integration with the stored data; a failing undo leaves the action `done` with a message.
- [ ] A crashed execution job retried by River does not execute twice.

## Notes
