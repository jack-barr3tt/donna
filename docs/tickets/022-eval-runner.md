# 022: Eval runner

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 016, 017
- **Spec:** §10

## Goal

`go run ./cmd/eval` runs triage cases against the configured model with faked integrations and reports reliability.

## Scope

- Case format per spec §10: core fields (`captured_at`, `tz`, `body`, `memories`, `images`, `documents`, `lookups`, `rounds`), `fixtures.<integration>` passed untouched to that integration's `Fake`, and `expect` (`either`, `clarify`, `actions` with `type`, `params` exact, `params_contains`). Unknown core keys are errors.
- Discovery from `evals/cases/`, `backend/integrations/*/evals/` and `DONNA_EVALS_PRIVATE_DIR` when set (private cases from real captures, outside the repository; spec §2.4); cases needing a disabled integration are skipped and reported.
- Runs the real pipeline (context, plan, validation, repair) with fakes, the chat URL and model from Settings (self-hosted or OpenAI), and a fixed clock at `captured_at`. Multi-round support (`rounds`) can be stubbed until 025 and 027 land; leave a clear error for unsupported keys and note it in those tickets.
- `-k N` repetitions; flags to filter by case ID or tag and to override model URL and name.
- Report: pass^k per case and per action type, schema failure rate, repair rate, clarification rate, latency percentiles, tokens; written as JSON to `evals/results/<timestamp>-<model>.json` (gitignored) and a readable summary to stdout.
- A self-test mode using the scripted chat fake so the runner itself is unit-tested without a model.

## Out of scope

Writing the full case set (023). MLflow logging (044).

## Acceptance criteria

- [ ] Runner unit tests with the scripted fake: pass, fail, `either` matching, `params_contains`, skipped cases, pass^k arithmetic.
- [ ] A malformed case fails with the file name and field.
- [ ] The integration eval cases from 020 and 021 run (with a real model if reachable; otherwise state that in Notes).

## Notes
