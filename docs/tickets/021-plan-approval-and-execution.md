# 021: Plan approval and execution

- **Phase:** 2, Agent loop and first tools
- **Status:** done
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

`auto` rules, activity log and undo (029).

## Acceptance criteria

- [x] A plan of three calls runs nothing until all are decided, then runs the approved ones concurrently.
- [x] Every settled plan starts exactly one new round, including when calls finish at the same moment, when some fail, and when all are rejected.
- [x] A worker killed mid-call leaves that call `unknown`, not run twice, and the next round is told.
- [x] Two-step work completes across two rounds: the second plan uses an ID returned by the first.
- [x] Approve, reject and approve all work in the browser; a server rejection shows why.
- [x] A tool the web app has never seen renders correctly.

## Notes

- Replace the Approvals placeholder from 008. Browser routes must not reuse an API path.
- `GET /plans` lists plans awaiting a decision, with each call and the capture body. The Approvals page and the inbox count use it. Spec §12.1 records the route.
- Execute jobs use River unique args. `MaxAttempts` stays above 1 so a crash after a call is marked `executing` can recover it as `unknown`.
- Concurrent `CallTool` on one MCP session is serialised with a mutex. A ping that reports the method is unsupported does not mark the server down.
- Manual check on 23 Dec 2026: Approvals showed `calendar.create_event` and `library.hold_book` with summaries, tools and arguments. Reject with a reason, approve, and approve all worked. A second decision on an already approved call showed "This call can no longer be decided." Capture detail reused the same call card. The inbox and Approvals nav showed the awaiting count.
- Approve on a call is disabled while that call's rejection reason field is non-empty.
