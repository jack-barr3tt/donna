# 040: OpenTelemetry tracing and MLflow

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 038, 039
- **Spec:** §8.12

## Goal

The agent's work is traceable in a self-hosted UI, and eval results can be compared across models and prompts.

## Scope

- `backend/telemetry/`: OpenTelemetry SDK set up only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set; spans for each round (thread assembly, each turn's model call with GenAI semantic convention attributes for model, token counts and latency, each pure call, validation) and each executed call, linked by `trace_id` stored on `agent_runs`.
- Deploy an MLflow server (or Arize Phoenix, if the user prefers after a short comparison) on the home server, tailnet only, accepting OTLP traces; runbook.
- Eval runner flag `--mlflow` logging a run per model and prompt version with parameters (model, quantisation, sampling, prompt version) and metrics (pass^k, invalid turns, rounds per capture, latency).

## Out of scope

Prompt management in MLflow (prompts stay in git, spec §8.12).

## Acceptance criteria

- [ ] With the exporter unset, no telemetry code runs (test).
- [ ] A round appears as one trace with child spans in the UI (manual check recorded).
- [ ] Two eval runs on different models are comparable side by side in MLflow.

## Notes
