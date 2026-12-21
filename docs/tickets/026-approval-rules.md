# 026: Approval rules

- **Phase:** 3, Clarifications, memory and approval rules
- **Status:** todo
- **Depends on:** 017, 024
- **Spec:** §8.6, §5.1 (`approval_rules`), §7, §11

## Goal

Per-action-type `auto`, `manual` and `blocking` modes, trust demotion, and re-triage when a blocking action is rejected.

## Scope

- `approval_rules` table; effective mode lookup: table row, then `approval_defaults` in config, then the integration default.
- Plan resolution per §8.6: `min_confidence` demotion, untrusted capture or untrusted context or lookup demotion of every `auto` to `manual`, blocking holds the whole plan, `auto` actions run immediately when nothing blocks, store `approval_mode` on each action.
- Approving the last blocking action releases held `auto` actions.
- Rejecting a blocking action: other unexecuted actions become `proposed`/`manual`, its dependents `cancelled`, a run with trigger `rejection` is enqueued at once (counts as a round, uses 024's thread with the reason and current statuses), and the capture goes to `queued`.
- Validator rule: no action duplicating a pending or done action (same type and params) from an earlier round of the capture.
- `GET /approval-rules` (every registered type, its effective mode, source, and approval statistics: approved, rejected, undone counts) and `PUT /approval-rules`.
- Eval runner support for `reject` in `rounds`; an eval case for re-triage after rejection.

## Out of scope

Web settings UI (027). iOS settings UI (047) starts after the web client is complete and 039 is done.

## Acceptance criteria

- [ ] Table-driven tests for resolution: every combination of modes, confidence threshold, untrusted capture and untrusted lookup.
- [ ] A plan with one blocking and two auto actions runs nothing until approval, then runs the auto ones.
- [ ] Rejecting the blocking action leaves the others proposed, cancels its dependents, and starts a rejection run whose prompt includes the reason.
- [ ] The duplicate rule rejects a re-proposed pending action.
- [ ] `PUT` on an unknown action type returns 400.

## Notes
