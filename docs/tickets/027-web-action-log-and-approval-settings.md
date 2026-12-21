# 027: Web action log, undo and approval settings

- **Phase:** 3, Clarifications, memory and approval rules
- **Status:** todo
- **Depends on:** 023, 026
- **Spec:** §12.1

## Goal

See everything Donna did and undo it; manage approval rules from the browser.

## Scope

- Action log: executed, failed and undone actions newest first, rendered from `display` with rationale and capture link; undo; undo failures show the server's message.
- Approvals: blocking actions marked and listed first; actions labelled with their round.
- Settings, Approval rules: list from `GET /approval-rules` with mode, optional confidence threshold and statistics; saving calls `PUT`.

## Out of scope

    20|Memory screen (030). Inference base URL and model (013).

## Acceptance criteria

- [ ] Undo of a done action reaches the server and the log shows `undone`.
- [ ] Changing a rule in Settings is reflected in the next triage run (manual end-to-end check, recorded in Notes).
- [ ] A fixture list of rule types renders without code changes.

## Notes
