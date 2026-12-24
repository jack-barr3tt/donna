# 033: Approval rules, activity and undo

- **Phase:** 5, JavaScript, images, file arguments, approval rules and follow-ups
- **Status:** todo
- **Depends on:** 022, 028, 029, 032, 058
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

- [ ] Table-driven tests: all auto, mixed, all manual, tainted by capture, tainted by result, tainted parent, undo.
- [ ] A mixed plan runs nothing until the manual calls are decided, and an auto call in it can be rejected.
- [ ] `memory_create` runs unprompted on a trusted capture, and its memory is unconfirmed.
- [ ] Undoing a created task produces a plan to delete it that needs approval.
- [ ] Every impure tool can be set to `auto`; setting a rule on a pure or unknown tool returns 400.

## Notes

- Plan execution currently sends `donna/approved` as true for every call, because every call is user-approved. Pass false when a rule approved the call, so a memory written by `memory_create` or `memory_update` stays unconfirmed.
