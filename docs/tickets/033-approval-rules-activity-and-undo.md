# 033: Approval rules, activity and undo

- **Phase:** 5, JavaScript, images, file arguments, approval rules and follow-ups
- **Status:** done
- **Depends on:** 022, 028, 029, 032
- **Spec:** §8.6, §5.1 (`tool_rules`), §7, §11, §12.1

## Goal

Trusted routine tools run without asking, everything Donna did is visible, and any of it can be reversed on request.

## Scope

- `tool_rules`, with the effective mode from the table, then the stored default for an external tool, then the default in code. Any impure tool can be set to `auto`.
- Plan resolution per §8.6, including tainted captures, undo rounds and repeated `unknown` calls.
- `PUT /tools/{server}/{tool}/rule`; approval counts in `GET /tools`; rules in web Settings.
- Activity page: settled calls, newest first, with summary, tool, arguments, result and capture link.
- Op `call.undo`: allowed on a `done` call of a resolved capture; starts a round with trigger `undo`. Prompt guidance: check current state first, reverse only that call, and say so in `done` if it cannot be reversed.

## Out of scope

iOS screens (048).

## Acceptance criteria

- [x] Table-driven tests: all auto, mixed, all manual, tainted by capture, tainted by result, tainted parent, undo.
- [x] A mixed plan runs nothing until the manual calls are decided, and an auto call in it can be rejected.
- [x] `memory_create` runs unprompted on a trusted capture, and its memory is unconfirmed.
- [x] Undoing a created task produces a plan to delete it that needs approval.
- [x] Every impure tool can be set to `auto`; setting a rule on a pure or unknown tool returns 400.

## Notes

- Effective mode is `tool_rules`, then the catalogue default (code for own servers, stored for external tools), then `manual`. `PUT /api/tools/{server}/{tool}/rule` writes the table. `GET /api/tools` fills approved and rejected counts from `tool_calls`.
- `plans.StorePlanTx` applies resolution when the agent stores a plan. A tainted capture or an undo round leaves every call `proposed`. Otherwise `auto` tools start `approved` with `decided_by = rule`. Nothing runs until every call is decided. A rule-approved call can still be rejected. A later call that repeats an `unknown` tool and arguments stays `proposed`.
- Plan execution sends `donna/approved` false when `decided_by` is `rule`, so a memory written by `memory_create` or `memory_update` stays unconfirmed.
- `GET /api/activity` lists settled impure calls, newest first. The web Activity screen is `/activity`. Undo is shown on a `done` call whose capture is resolved. `call.undo` reopens the capture and enqueues an agent round with trigger `undo` and `undo_call_id`.
- Manual check on 25 Dec 2026: Settings saved `memory_delete` as `auto (rule)` and back to `manual`. Approving a proposed `memory_create` listed it on Activity as Done with Undo. Undo produced a `memory_delete` plan that needed approval; after approval the delete appeared on Activity as Done.
