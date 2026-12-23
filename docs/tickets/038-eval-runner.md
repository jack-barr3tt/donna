# 038: Eval runner

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 029, 030, 031, 032, 033, 037
- **Spec:** §10

## Goal

`go run ./cmd/eval` runs cases through the real agent loop with fake tool servers and reports how reliable it is.

## Scope

- Case format per §10. Unknown keys are errors.
- Discovery from `evals/cases/` and `DONNA_EVALS_PRIVATE_DIR`.
- Fake MCP servers that use the real tools' schemas and classification and return canned results; a throwaway Memory store; a clock fixed at `captured_at`; the chat model from Settings.
- The runner approves plans unless the case scripts otherwise, returns canned results, and runs rounds until `done`, a question with no scripted answer, or the round limit.
- `-k N`, filters by ID or tag, and model overrides.
- Report per §10 as JSON in `evals/results/` (gitignored) and a summary on stdout.
- A self-test using the scripted chat fake.

## Out of scope

The case set (039). MLflow (040).

## Acceptance criteria

- [ ] Runner tests: pass, fail, `either`, `arguments_contain`, multi-round answers and rejections, pass^k arithmetic.
- [ ] A malformed case fails with the file name and field.
- [ ] No case can reach a real tool server.

## Notes

- Stored `agent_runs` can be exported as a starting point for a private case.
