# 019: Pure actions

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 014, 016, 017
- **Spec:** §8.1, §8.2, §8.4, §8.4.1, §8.13, §11

## Goal

Before it proposes a plan, the model looks up what it needs with pure actions. The registry treats every action as pure or impure. The first prompt contains the capture.

## Scope

- Change the registry from ticket 014 so integrations expose `ActionType` values with `Pure` set. Remove `LookupProvider`, `LookupType` and `ContextProvider`. Pure actions have `Run`, trust and a token budget. `Run` receives the capture body, `captured_at` and `captured_tz` so an integration can use them without putting them in the model-facing params. Impure actions keep approval, `Validate`, `Execute`, `Undo`, `Refresh` and `Display`. A name clash across pure and impure types still fails startup. Update the toy integration and existing tests.
- Rename config `triage.max_lookup_passes` and `triage.max_lookups_per_pass` to `triage.max_pure_passes` and `triage.max_pure_actions_per_pass`. Default `max_pure_passes` is 4 and `max_pure_actions_per_pass` stays 5, with validation and `config.example.yaml` entries.
- The first triage prompt contains the capture body, metadata, images and clock. The model fetches integration records with pure actions.
- Pure-pass loop in triage: a response of pure actions is a pure pass; Go runs every enabled pure type, adds results to context, and calls the model again. At most `triage.max_pure_passes` passes of `triage.max_pure_actions_per_pass` actions; the final pass must be a plan of impure actions. A failing pure action is an error result, not a failed run. Persist passes on the triage run. The pure-pass schema's `actions` list is a `oneOf` over enabled pure types.
- Dates (spec §8.2): a literal ISO date is accepted when it appears in the capture, an answer, or a pure-pass result. Invented dates are rejected. Ticket 055 adds `js.run` as the way the model computes a date that is not already in those sources. Ambiguous phrases such as "next Saturday" still get a clarification.
- Add `Clock` to `prompts.TriageData`, put the capture clock in the triage prompt, replace the Lookups prompt section with pure actions, and tell the model to fetch needed facts with those actions before planning.
- Mark the run as tainted when any untrusted pure-action result was used, and feed that into 025's demotion (if 025 is not done, add the hook and note it there).
- Capture detail (017) shows each pure pass generically from `display` (type, query summary, result count). If 018 is done, the approvals screen shows the pure actions that informed each plan.
- `GET /captures/{id}` returns the stored passes.
- Tests with the scripted chat fake: a toy-integration pure action, then a plan; a pure-action error becomes a result; the pass limit forces a plan; a plan date that matches a pure-pass result is accepted; a date that appears nowhere is rejected.

## Out of scope

JavaScript (055). MCP adapter (020). Later MCP servers for `memory.search` (026), `documents.search` (028), notes and web search. Impure JS actions.

## Acceptance criteria

- [ ] The registry exposes pure and impure actions; `LookupProvider` and `ContextProvider` are gone; the toy integration's search type is a pure action.
- [ ] A triage run's first prompt contains the capture and clock. Toy-integration records appear only after a pure action returns them.
- [ ] Tests: one toy pure action then a plan; a thrown error is returned as a pure-action result; exceeding the pass limit requires a plan.
- [ ] A plan date that matches a pure-pass result is accepted; a date that appears nowhere is rejected.
- [ ] Capture detail shows the pure passes for a run that used a toy pure action.

## Notes

- Ticket 014 registered lookups and actions as separate interfaces. This ticket replaces that split with pure and impure actions. The model gathers integration data through those pure actions.
- Later integrations add their own pure actions to this loop as MCP tools. They do not add a second pass mechanism. The toy integration stays a native `ActionProvider` in tests.
- `max_pure_passes` rises to 4 because a run may need to search memory, list projects or events, and compute dates before it can plan.
- Ticket 020 maps MCP tools onto this pure and impure model. Ticket 055 adds the always-on `js` MCP server.
