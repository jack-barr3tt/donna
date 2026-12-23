# 016: Triage pipeline

- **Phase:** 2, Triage v1
- **Status:** done
- **Depends on:** 003, 011, 014, 015, 013
- **Spec:** §8.1, §8.3, §8.4.1, §8.13, §5.1 (`triage_runs`, `actions`)

## Goal

The triage worker that turns a queued capture into a validated plan with proposed actions, replacing the placeholder worker from 003. In this phase every action is proposed for manual approval.

## Scope

- Tables `triage_runs` and `actions` (all columns in §5.1; `clarifications` arrive in 024), with pull registrations for actions and run summaries.
- Context assembly: capture body and metadata, context blocks from every enabled `ContextProvider` (each within its token budget, run concurrently with a timeout; a failing provider adds an error block rather than failing the run), trust labels on each block. The capture clock is added to the prompt in 019.
- Plan schema built from the registry: summary, interpretation, confidence, actions as a `oneOf` over enabled action types, clarifications (schema present, handling in 024). Pure passes are added by 019. `js.run` is added by 031. Later tickets add their own pure actions to that loop.
- Model call through the inference client; store context snapshot, raw output, reasoning, prompt name and version, model, latency.
- Validation per §8.13 core rules: types enabled, params match schema, `@a1` references point to earlier actions with no cycles (derive `depends_on`), limits from config. Then each type's `Validate`. Date-field rules land in 019; until then a wrong date is left as the model wrote it. Computing a date with `js.run` lands in 031. One repair call with the errors on failure; a second failure sets the capture `failed`.
- Outcome: no actions means `no_action`; otherwise store actions as `proposed` with `approval_mode = manual` and `display` from the type, and set the capture `awaiting_approval`.
- Runs on the `triage` queue, snoozed when inference is unavailable. Use the live chat client from ticket 013's `inference.Runtime` so a Settings change applies to the next job without a restart.

## Out of scope

Web capture detail (017), action execution and web approvals (018), pure actions (019), MCP adapter (020), JavaScript MCP server (031), clarifications (024), approval rules (025), memory (026).

## Acceptance criteria

- [x] Tests with the scripted chat fake and the toy integration: a valid plan creates proposed actions; an invalid plan triggers exactly one repair; two invalid plans fail the capture with validation errors stored.
- [x] `@a1` forward references and cycles are rejected; valid ones produce `depends_on`.
- [x] Inference down: the job snoozes and the capture stays `queued`.
- [x] The plan schema sent to the model contains only enabled action types.

## Notes

- This ticket records what was built at the time. The current design is in spec §3.2 and §8; ticket 018 moves this pipeline into the agent package, and 020 replaces its plan format with turns. Ticket numbers above 017 mentioned here refer to an earlier plan.
- The pipeline lives in `backend/triage/`. `main.go` builds it from the registry and registers `triage.AddWorker`, which calls `Runtime.Chat()` on each job. `captures.TriageArgs` is unchanged. Tests that only insert triage jobs register `captures.AddWorker`, a no-op worker so River accepts the kind.
- Context providers run concurrently with a 15s timeout. A failing provider adds an untrusted error block. Token budgets are applied as about four characters per token. The capture clock is still added in 019. Ticket 019 changes prompt assembly so the model fetches integration data with pure actions. Ticket 031 adds `js.run` and the date prompt rules.
- `raw_output` stores JSON `{"content":"...","reasoning":"..."}`. `triage_runs` has `seq` and `deleted_at` so pull can sync run summaries. `GET /captures/{id}` returns rounds and actions. Pull types are `triage_run` and `action`. Ticket 017 shows that plan in the browser.
- Clarifications are in the plan schema. A non-empty `clarifications` array currently fails validation; ticket 024 stores the round and removes that rejection.
- Date-field rules wait for 019. Until then a date is left as the model wrote it. `js.run` waits for 031.
