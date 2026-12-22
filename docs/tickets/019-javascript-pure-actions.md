# 019: Pure actions and JavaScript

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 014, 016, 017
- **Spec:** §8.1, §8.2, §8.4, §8.4.1, §8.5.1, §8.13, §11

## Goal

Before it proposes a plan, the model looks up what it needs with pure actions. `js.run` is one of those actions, used to compute dates and other values. The registry treats every action as pure or impure. The first prompt contains the capture.

## Scope

- Change the registry from ticket 014 so integrations expose `ActionType` values with `Pure` set. Remove `LookupProvider`, `LookupType` and `ContextProvider`. Pure actions have `Run`, trust and a token budget. Impure actions keep approval, `Validate`, `Execute`, `Undo`, `Refresh` and `Display`. A name clash across pure and impure types still fails startup. Update the toy integration and existing tests.
- Rename config `triage.max_lookup_passes` and `triage.max_lookups_per_pass` to `triage.max_pure_passes` and `triage.max_pure_actions_per_pass`. Default `max_pure_passes` is 4 and `max_pure_actions_per_pass` stays 5, with validation and `config.example.yaml` entries.
- The first triage prompt contains the capture body, metadata, images and clock. The model fetches integration records with pure actions.
- Always-on core integration `js` with only the pure action `js.run`. No impure actions, no user config to disable it. Register it from `main.go`.
- `js.run` params are a script and an optional result name. The sandbox gets `captured_at`, `captured_tz`, the capture body, and a small date library. No network, filesystem, credentials, or host APIs. Time and memory limits. The result is bounded typed text the next model call can read.
- Pure-pass loop in triage: a response of pure actions is a pure pass; Go runs every enabled pure type, adds results to context, and calls the model again. At most `triage.max_pure_passes` passes of `triage.max_pure_actions_per_pass` actions; the final pass must be a plan of impure actions. A failing pure action is an error result, not a failed run. Persist passes on the triage run. The pure-pass schema's `actions` list is a `oneOf` over enabled pure types.
- Dates (spec §8.2): the model computes dates in `js.run`, then writes ISO `format: date` / `date-time` values in the plan. A literal ISO date is accepted when it appears in the capture, an answer, or a pure-pass result. Invented dates are rejected. Ambiguous phrases such as "next Saturday" still get a clarification.
- Add `Clock` to `prompts.TriageData`, put the capture clock in the triage prompt, replace the Lookups prompt section with pure actions, tell the model to fetch needed facts with those actions before planning, and add `_dates.tmpl` with the date rules from §8.2.
- Mark the run as tainted when any untrusted pure-action result was used, and feed that into 025's demotion (if 025 is not done, add the hook and note it there).
- Capture detail (017) shows each pure pass generically from `display` (type, query summary, result count). If 018 is done, the approvals screen shows the pure actions that informed each plan.
- `GET /captures/{id}` returns the stored passes.
- Tests with the scripted chat fake: a `js.run` pass that returns a date, then a plan that uses that ISO date; a toy-integration pure action in the same loop; a script error becomes a result; the pass limit forces a plan.

## Out of scope

Python or other languages. Later pure actions (`memory.search` in 026, `documents.search`, notes, web search). Impure JS actions.

## Acceptance criteria

- [ ] The registry exposes pure and impure actions; `LookupProvider` and `ContextProvider` are gone; the toy integration's search type is a pure action.
- [ ] A triage run's first prompt contains the capture and clock. Toy-integration records appear only after a pure action returns them.
- [ ] `js` is registered at startup and cannot be disabled from config.
- [ ] A script can read the capture clock and return a date; the sandbox cannot reach the network or filesystem.
- [ ] Tests: one `js.run` pass then a plan; one toy pure action then a plan; a thrown error is returned as a pure-action result; exceeding the pass limit requires a plan.
- [ ] A plan date that matches a `js.run` result is accepted; a date that appears nowhere is rejected.
- [ ] Capture detail shows the pure passes for a run that used `js.run`.

## Notes

- Ticket 014 registered lookups and actions as separate interfaces. This ticket replaces that split with pure and impure actions. The model gathers integration data through those pure actions.
- Later integrations add their own pure actions to this loop. They do not add a second pass mechanism.
- `max_pure_passes` rises to 4 because a run may need to search memory, list projects or events, and compute dates before it can plan.
