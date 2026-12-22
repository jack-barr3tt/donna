# 017: JavaScript pure actions

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 014, 016
- **Spec:** §8.1, §8.2, §8.4, §8.4.1, §8.5.1, §8.13

## Goal

The model can run sandboxed JavaScript as a pure integration action before it proposes a plan. Dates and other computed values come back as data; the plan itself stays JSON.

## Scope

- Always-on core integration `js` with only pure actions (lookups). No impure actions, no user config to disable it. Register it from `main.go`.
- Lookup `js.run`: params are a script and an optional result name. The sandbox gets `captured_at`, `captured_tz`, the capture body, and a small date library. No network, filesystem, credentials, or host APIs. Time and memory limits. The result is bounded typed text the next model call can read.
- Pure-pass loop in triage: a response of lookups (including `js.run`) is a pure pass; Go runs them, adds results to context, and calls the model again. At most `triage.max_lookup_passes` passes of `triage.max_lookups_per_pass` lookups; the final pass must be a plan. A failing script is an error result, not a failed run. Persist passes on the triage run.
- Dates (spec §8.2): the model computes dates in `js.run`, then writes ISO `format: date` / `date-time` values in the plan. A literal ISO date is accepted when it appears in the capture, an answer, or a pure-pass result. Invented dates are rejected. Ambiguous phrases such as "next Saturday" still get a clarification.
- Add `Clock` to `prompts.TriageData`, put the capture clock in the triage prompt, and add `_dates.tmpl` with the date rules from §8.2.
- Tests with the scripted chat fake: a `js.run` pass that returns a date, then a plan that uses that ISO date; a script error becomes a result; the pass limit forces a plan.

## Out of scope

Python or other languages. Other lookup providers (032, 035, 036). Impure JS actions.

## Acceptance criteria

- [ ] `js` is registered at startup and cannot be disabled from config.
- [ ] A script can read the capture clock and return a date; the sandbox cannot reach the network or filesystem.
- [ ] Tests: one `js.run` pass then a plan; a thrown error is returned as a lookup result; exceeding the pass limit requires a plan.
- [ ] A plan date that matches a `js.run` result is accepted; a date that appears nowhere is rejected.

## Notes

- Lookups on other integrations are already pure actions. This ticket adds the pass loop and the JS integration. Ticket 032 adds the remaining lookup providers to the same loop.
