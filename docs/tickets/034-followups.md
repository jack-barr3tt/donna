# 034: Follow-ups

- **Phase:** 5, JavaScript, images, file arguments, approval rules and follow-ups
- **Status:** done
- **Depends on:** 033
- **Spec:** §8.9, §8.5.7, §5.1 (`followups`), §12.1

## Goal

Donna can schedule itself to check back later, and the user can see and cancel what is scheduled.

## Scope

- `followups` table with pull registration, and `shared/followups/` in Core.
- A follow-ups MCP server over streamable HTTP: impure tool `followup_schedule` (`at` or `after`, `instruction`), default `auto`, calling Core's follow-up service through an interface. Parent capture and call come from the call context. Catalogue name, note and classification live in `shared/servers/followups/`; add the server to `servers.RegisterOwn`.
- Limits `followups.max_delay` and `followups.max_chain_depth`, returned as tool errors.
- Firing: create a capture with source `followup` and the parent's effective trust, in one transaction with marking it fired. The thread includes the parent's thread.
- Op `followup.cancel`.
- Follow-ups page: pending by time with the instruction and a link to the original capture; fired ones link to the capture they created; cancel. Capture detail lists its follow-ups.

## Out of scope

Creating follow-ups by hand.

## Acceptance criteria

- [x] Tests with a fake clock: schedule, fire once, cancel before firing, both limits.
- [x] `after: P1D` keeps the clock time across a clock change.
- [x] A follow-up from a tainted capture is tainted.
- [x] The fired capture's prompt includes the parent's calls and their results.
- [x] Cancelling one that already fired shows the server's reason.

## Notes

- The api process serves the follow-ups MCP server at `followups.listen` (`127.0.0.1:8093` locally). The agent reaches it at `followups.url`. `followup_schedule` reads `donna/capture_id` and `donna/call_id` from the call context. `call_id` is unique among live rows and has no foreign key.
- Schedule stores the River `job_id` so cancel can cancel the fire job. Firing creates the capture and marks the row fired in one transaction. A follow-up capture inherits the parent's effective trust, including taint from the parent chain.
- `GET /api/followups` lists scheduled rows by `run_at`, then fired and cancelled ones. Capture detail includes that capture's follow-ups. The web Follow-ups screen is `/followups`. `followup.cancel` on a fired row is rejected as `invalid_state`; the web shows "This follow-up has already fired."
- `GET /api/sync/pull` converts follow-up records, and also clarification, memory and memory-link records, into the OpenAPI pull union.
- Tests live in `shared/followups/followups_test.go` (`followups_test`) and `agent/loop/runner_test.go`.
- Manual check on 25 Dec 2026: `/followups` listed a scheduled follow-up with its time, instruction, original-capture link and Cancel. Capture detail listed the same follow-up and cancel marked it cancelled. A fired follow-up linked to the capture it created. Cancelling a fired follow-up showed "This follow-up has already fired." A live capture caused the agent to call `followup_schedule`, which appeared on `/followups`.
- Eval runner is ticket 037, so evals were not run.
