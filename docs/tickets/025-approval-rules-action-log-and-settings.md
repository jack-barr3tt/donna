# 025: Approval rules, action log and settings

- **Phase:** 3, Clarifications, memory and approval rules
- **Status:** todo
- **Depends on:** 018, 024
- **Spec:** §8.6, §5.1 (`approval_rules`), §7, §11, §12.1

## Goal

Per-action-type `auto`, `manual` and `blocking` modes, trust demotion, and re-triage when a blocking action is rejected. From the browser, see everything Donna did, undo it, and manage the approval rules.

## Scope

- `approval_rules` table; effective mode lookup: table row, then `approval_defaults` in config, then the integration default.
- Plan resolution per §8.6: `min_confidence` demotion, untrusted capture or untrusted context or untrusted pure-action result demotion of every `auto` to `manual`, blocking holds the whole plan, `auto` actions run immediately when nothing blocks, store `approval_mode` on each action.
- Approving the last blocking action releases held `auto` actions.
- Rejecting a blocking action: other unexecuted actions become `proposed`/`manual`, its dependents `cancelled`, a run with trigger `rejection` is enqueued at once (counts as a round, uses 024's thread with the reason and current statuses), and the capture goes to `queued`.
- Validator rule: no action duplicating a pending or done action (same type and params) from an earlier round of the capture.
- `GET /approval-rules` (every registered type, its effective mode, source, and approval statistics: approved, rejected, undone counts) and `PUT /approval-rules`.
- Action log: executed, failed and undone actions newest first, rendered from `display` with rationale and capture link; undo; undo failures show the server's message.
- Approvals: blocking actions marked and listed first; actions labelled with their round.
- Settings, Approval rules: list from `GET /approval-rules` with mode, optional confidence threshold and statistics; saving calls `PUT`.

## Out of scope

Memory screen (026). Inference base URL and model (013). iOS settings UI (048) starts after the web client is complete and 040 is done.

## Acceptance criteria

- [ ] Table-driven tests for resolution: every combination of modes, confidence threshold, untrusted capture and untrusted pure-action result.
- [ ] A plan with one blocking and two auto actions runs nothing until approval, then runs the auto ones.
- [ ] Rejecting the blocking action leaves the others proposed, cancels its dependents, and starts a rejection run whose prompt includes the reason.
- [ ] The duplicate rule rejects a re-proposed pending action.
- [ ] `PUT` on an unknown action type returns 400.
- [ ] Undo of a done action reaches the server and the log shows `undone`.
- [ ] Changing a rule in Settings is reflected in the next triage run (manual end-to-end check, recorded in Notes).
- [ ] A fixture list of rule types renders without code changes.

## Notes

- Add the action log page under `web/src/pages/` and the route in `web/src/router.tsx`. Do not use an API path such as `/captures/{id}` as a browser route.
