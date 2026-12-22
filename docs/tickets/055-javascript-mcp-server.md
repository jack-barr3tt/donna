# 055: JavaScript MCP server

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 016, 017, 020
- **Spec:** §8.2, §8.5.1, §8.11, §11

## Goal

Donna ships an always-on MCP server that runs sandboxed JavaScript. The adapter from 020 exposes its `run` tool as the pure action `js.run`, which the model uses to compute dates and other values.

## Scope

- `backend/integrations/js/`: an MCP server, started by the Donna binary as a stdio child. One tool, `run`. No impure tools. No user config to disable it. Register it from `main.go` through the MCP adapter, always on, trust `trusted`.
- Model-facing `js.run` params are a script and an optional result name. The adapter injects `captured_at`, `captured_tz` and the capture body; those fields are absent from the schema the model sees. The sandbox gets those values and a small date library. No network, filesystem, credentials, or host APIs. Time and memory limits. The result is bounded typed text the next model call can read.
- Dates (spec §8.2): the model computes dates in `js.run`, then writes ISO `format: date` / `date-time` values in the plan. Add `_dates.tmpl` with the date rules from §8.2, including asking when a date phrase is ambiguous.
- `Fake` for evals: canned `js.run` results, or the real sandbox when a case supplies a script.
- If the child is down, `js.run` is disabled until it recovers, and `/health` or `GET /integrations` reports it.
- Tests with the scripted chat fake: a `js.run` pass that returns a date, then a plan that uses that ISO date; a script error becomes a result; the sandbox cannot reach the network or filesystem; a plan date that matches a `js.run` result is accepted.

## Out of scope

Python or other languages. Impure JS actions. Exposing this server to agents other than Donna.

## Acceptance criteria

- [ ] `js` is registered at startup through the MCP adapter and cannot be disabled from config.
- [ ] A script can read the capture clock and return a date; the sandbox cannot reach the network or filesystem.
- [ ] `captured_at`, `captured_tz` and the capture body are injected; they are not `js.run` params the model fills in.
- [ ] Tests: one `js.run` pass then a plan; a thrown error is returned as a pure-action result.
- [ ] A plan date that matches a `js.run` result is accepted.
- [ ] Capture detail shows the pure passes for a run that used `js.run`.

## Notes

- The model still requests `js.run` as a Donna pure action. Go calls the MCP tool. The model never speaks MCP.
- Vikunja (022) and Calendar (023) do not depend on this ticket. A capture that already contains an ISO or `dd/mm/yyyy` date can be planned without `js.run`. This ticket makes computed dates, such as "next Friday", reliable.
- Later languages such as Python use the same shape: a shipped MCP server, always on, wrapped by the adapter. Other first-party MCP servers run in-process; `js` stays a stdio child so the sandbox is isolated.
- If 021 is already done, add the `js` MCP server example to `docs/integrations.md`.
