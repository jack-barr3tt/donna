# 021: Plan approval and execution

- **Phase:** 2, Agent loop and first tools
- **Status:** todo
- **Depends on:** 020
- **Spec:** §8.3, §8.6, §5.2, §6.1, §12.1

## Goal

The user decides each call in a plan. Approved calls run together, and the agent gets the results in a new round.

## Scope

- Ops `call.approve` and `call.reject` (optional `reason`). Deciding a call twice, or after execution starts, returns `invalid_state`.
- When the last call is decided, start execution in the same transaction. If all were rejected, enqueue the next round directly.
- One River job per approved call, running concurrently, following the five steps in §8.3. No automatic retry. A job that finds its call already `executing` marks it `unknown`.
- When the last call settles, finish the plan and enqueue a run with trigger `plan_finished`, exactly once.
- Render results, failures, unknown outcomes and rejection reasons in the thread, with prompt guidance for each.
- Validator rule on repeating `done` and `unknown` calls (§8.13).
- Dismiss cancels undecided calls and is refused while `executing`.
- Approvals page: plans awaiting a decision, with each call's summary, tool and arguments always visible; approve, reject with a reason, and approve all. Reuse the call card in capture detail. Inbox count for "needs approval".

## Out of scope

`auto` rules, activity log and undo (028).

## Acceptance criteria

- [ ] A plan of three calls runs nothing until all are decided, then runs the approved ones concurrently.
- [ ] Every settled plan starts exactly one new round, including when calls finish at the same moment, when some fail, and when all are rejected.
- [ ] A worker killed mid-call leaves that call `unknown`, not run twice, and the next round is told.
- [ ] Two-step work completes across two rounds: the second plan uses an ID returned by the first.
- [ ] Approve, reject and approve all work in the browser; a server rejection shows why.
- [ ] A tool the web app has never seen renders correctly.

## Notes

- Replace the Approvals placeholder from 008. Browser routes must not reuse an API path.
