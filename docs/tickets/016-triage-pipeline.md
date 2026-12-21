# 016: Triage pipeline

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 003, 011, 014, 015, 013
- **Spec:** §8.1, §8.3, §8.4.1, §8.13, §5.1 (`triage_runs`, `actions`)

## Goal

The triage worker that turns a queued capture into a validated plan with proposed actions, replacing the placeholder worker from 003. In this phase every action is proposed for manual approval.

## Scope

- Tables `triage_runs` and `actions` (all columns in §5.1; `clarifications` arrive in 024), with pull registrations for actions and run summaries.
- Context assembly: capture body and metadata, date table, context blocks from every enabled `ContextProvider` (each within its token budget, run concurrently with a timeout; a failing provider adds an error block rather than failing the run), trust labels on each block.
- Plan schema built from the registry: summary, interpretation, confidence, actions as a `oneOf` over enabled action types, clarifications (schema present, handling in 024). Lookups are added by 031.
- Model call through the inference client; store context snapshot, raw output, reasoning, prompt name and version, model, latency.
- Validation per §8.13 core rules: types enabled, params match schema, `@a1` references point to earlier actions with no cycles (derive `depends_on`), `format: date`/`date-time` fields checked against the date table, limits from config. Then each type's `Validate`. One repair call with the errors on failure; a second failure sets the capture `failed`.
- Outcome: no actions means `no_action`; otherwise store actions as `proposed` with `approval_mode = manual` and `display` from the type, and set the capture `awaiting_approval`.
- Runs on the `triage` queue, snoozed when inference is unavailable. Use the live chat client from ticket 013's `inference.Runtime` so a Settings change applies to the next job without a restart.

## Out of scope

Executing actions (017), clarifications (024), approval rules (026), memory (028), lookups (031).

## Acceptance criteria

- [ ] Tests with the scripted chat fake and the toy integration: a valid plan creates proposed actions; an invalid plan triggers exactly one repair; two invalid plans fail the capture with validation errors stored.
- [ ] A date outside the table (not literally in the capture) is rejected; a literal date in the capture is accepted.
- [ ] `@a1` forward references and cycles are rejected; valid ones produce `depends_on`.
- [ ] Inference down: the job snoozes and the capture stays `queued`.
- [ ] The plan schema sent to the model contains only enabled action types.

## Notes

- Replace the placeholder worker in `backend/captures/worker.go` (registered from `main.go`). It currently marks every queued capture `no_action` with reason "triage not implemented".
- Take the `integrations.Registry` from `main.go`. Core already registers `none`. Tests use `backend/integrations/testint`, the toy duck-pond integration (`ducks.search`, `duck.add`).
