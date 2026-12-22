# 037: Eval runner

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 016, 019, 024, 025, 026, 030, 031, 032, 033, 036
- **Spec:** §10

## Goal

`go run ./cmd/eval` runs triage cases against the configured model with faked integrations and reports reliability. This lands after the web client and email, and before iOS.

## Scope

- Case format per spec §10: core fields (`captured_at`, `tz`, `body`, `images`, `documents`, `pure_actions`, `rounds`), `fixtures.<integration>` passed untouched to that integration's `Fake` (including `fixtures.memory`), and `expect` (`either`, `clarify`, `actions` with `type`, `params` exact, `params_contains`). Unknown core keys are errors.
- Discovery from `evals/cases/`, `backend/integrations/*/evals/` and `DONNA_EVALS_PRIVATE_DIR` when set (private cases from real captures, outside the repository; spec §2.4); cases needing a disabled integration are skipped and reported.
- Runs the real pipeline (context, pure passes, plan, validation, repair, clarifications, rejections, scheduled captures) with fakes, the chat URL and model from Settings (self-hosted or OpenAI), and a fixed clock at `captured_at`.
- `-k N` repetitions; flags to filter by case ID or tag and to override model URL and name.
- Report: pass^k per case and per action type, schema failure rate, repair rate, clarification rate, latency percentiles, tokens; written as JSON to `evals/results/<timestamp>-<model>.json` (gitignored) and a readable summary to stdout.
- A self-test mode using the scripted chat fake so the runner itself is unit-tested without a model.
- Canned `pure_actions` fixtures for any type.

## Out of scope

Writing the full case set (038). MLflow logging (039).

## Acceptance criteria

- [ ] Runner unit tests with the scripted fake: pass, fail, `either` matching, `params_contains`, skipped cases, pass^k arithmetic.
- [ ] A malformed case fails with the file name and field.
- [ ] Multi-round cases with scripted answers and rejections run.

## Notes
