# 034: iOS action log, undo and approval settings

- **Phase:** 3, Clarifications, memory and approval rules
- **Status:** todo
- **Depends on:** 028, 032, 033
- **Spec:** §12.2 (Action log, Approvals, Settings)

## Goal

See everything Donna did and undo it; manage approval rules from the phone.

## Scope

- Action log: executed, failed and undone actions newest first, rendered from `display` with rationale and capture link; "Undo" enqueues `action.undo`; undo failures show the server's message.
- Approvals: blocking actions marked and listed first, with an explanation that nothing else in the plan runs until it is decided; actions labelled with their round.
- Settings, Approval rules: list from `GET /approval-rules` (types are dynamic; no hard-coded list) with mode picker, optional confidence threshold and approval statistics; saving calls `PUT` (needs a connection; show a clear offline state).

## Out of scope

Memory screen (038).

## Acceptance criteria

- [ ] Undo of a done action reaches the server and the log shows `undone`.
- [ ] Changing a rule in Settings is reflected in the next triage run (manual end-to-end check, recorded in Notes).
- [ ] A UI test with a fixture list of rule types shows them without code changes.

## Notes
