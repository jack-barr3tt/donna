# 016: Triage pipeline

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 003, 011, 014, 015, 013
- **Spec:** §8.1, §8.3, §8.4.1, §8.13, §5.1 (`triage_runs`, `actions`)

## Goal

The triage worker that turns a queued capture into a validated plan with proposed actions, replacing the placeholder worker from 003. In this phase every action is proposed for manual approval.

## Scope

- Tables `triage_runs` and `actions` (all columns in §5.1; `clarifications` arrive in 024), with pull registrations for actions and run summaries.
- Context assembly: capture body and metadata, context blocks from every enabled `ContextProvider` (each within its token budget, run concurrently with a timeout; a failing provider adds an error block rather than failing the run), trust labels on each block. The capture clock is added to the prompt in 019.
- Plan schema built from the registry: summary, interpretation, confidence, actions as a `oneOf` over enabled action types, clarifications (schema present, handling in 024). Pure passes and `js.run` are added by 019. Later tickets add their own pure actions to that loop.
- Model call through the inference client; store context snapshot, raw output, reasoning, prompt name and version, model, latency.
- Validation per §8.13 core rules: types enabled, params match schema, `@a1` references point to earlier actions with no cycles (derive `depends_on`), limits from config. Then each type's `Validate`. Date-field rules land in 019; until then a wrong date is left as the model wrote it. One repair call with the errors on failure; a second failure sets the capture `failed`.
- Outcome: no actions means `no_action`; otherwise store actions as `proposed` with `approval_mode = manual` and `display` from the type, and set the capture `awaiting_approval`.
- Runs on the `triage` queue, snoozed when inference is unavailable. Use the live chat client from ticket 013's `inference.Runtime` so a Settings change applies to the next job without a restart.

## Out of scope

Web capture detail (017), action execution and web approvals (018), pure actions and date computation (019), clarifications (024), approval rules (025), memory (026).

## Acceptance criteria

- [ ] Tests with the scripted chat fake and the toy integration: a valid plan creates proposed actions; an invalid plan triggers exactly one repair; two invalid plans fail the capture with validation errors stored.
- [ ] `@a1` forward references and cycles are rejected; valid ones produce `depends_on`.
- [ ] Inference down: the job snoozes and the capture stays `queued`.
- [ ] The plan schema sent to the model contains only enabled action types.

## Notes

- Replace the placeholder worker in `backend/captures/worker.go` (registered from `main.go`). It currently marks every queued capture `no_action` with reason "triage not implemented".
- Take the `integrations.Registry` from `main.go`. Core already registers `none`. Tests use `backend/integrations/testint`, the toy duck-pond integration (`ducks.search`, `duck.add`).
- Prompts: `prompts.Render("triage", prompts.TriageData{...})` and `prompts.Render("repair", prompts.RepairData{...})`. Fill `Schema`, `Lookups` and `Actions` from the registry. Store the returned version as `prompt_version`. Golden files: `go test ./triage/prompts/ -update`. The capture clock is added in 019.
