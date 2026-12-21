# 044: OpenTelemetry tracing and MLflow

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 022, 023
- **Spec:** §8.12

## Goal

Triage runs are traceable in a self-hosted UI, and eval results can be compared across models and prompts.

## Scope

- `backend/telemetry/`: OpenTelemetry SDK set up only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set; spans for each triage run (context gathering, each lookup pass, model calls with GenAI semantic convention attributes for model, token counts and latency, validation, each action), linked by `trace_id` stored on `triage_runs`.
- Deploy an MLflow server (or Arize Phoenix, if the user prefers after a short comparison) on the home server, tailnet only, accepting OTLP traces; runbook.
- Eval runner flag `--mlflow` logging a run per model and prompt version with parameters (model, quantisation, sampling, prompt version) and metrics (pass^k per action type, schema failures, latency).

## Out of scope

Prompt management in MLflow (prompts stay in git, spec §8.12).

## Acceptance criteria

- [ ] With the exporter unset, no telemetry code runs (test).
- [ ] A triage run appears as one trace with child spans in the UI (manual check recorded).
- [ ] Two eval runs on different models are comparable side by side in MLflow.

## Notes
