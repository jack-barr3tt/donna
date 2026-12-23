# 020: Agent loop

- **Phase:** 2, Agent loop and first tools
- **Status:** done
- **Depends on:** 019
- **Spec:** §8.1, §8.2, §8.11, §8.13, §11

## Goal

The agent works through a capture in turns: pure calls as needed, then a plan, questions or done.

## Scope

- Turn schema built per call from the tools and turn kinds currently allowed, with `arguments` as a JSON-encoded string. Confirm it works with OpenAI strict mode and llama.cpp; record any adjustment in the spec.
- The loop: run `calls` through `Reader` concurrently, append results, call the model again. End the round on `plan`, `questions` or `done`.
- Limits: pure turns, calls per turn, result size, and context size. Past a limit the schema omits `calls`.
- Validation per §8.13, with one repair call per invalid turn; a second failure ends the round as `invalid` and the capture as `failed`.
- Thread assembly in Core and its rendering in Agent (§8.11), with the capture clock and untrusted text in delimited blocks.
- Taint: record it on the run when an untrusted result is read; expose the capture's effective taint.
- Store the round. `plan` creates `plans` and `tool_calls` as `proposed` and sets `awaiting_approval`. `done` sets `actioned` or `no_action`. `questions` fails validation until 022.
- `paused` after `agent.max_rounds`, counted per §8.1. `capture.requeue` continues a paused capture.
- New `agent.tmpl` and updated `repair.tmpl`. Thread and pure-result wording live in `thread.tmpl` and `results.tmpl`, with `capture.tmpl` and `round.tmpl` as partials.
- Web capture detail: each round's pure calls and results, plan, and done summary; "Continue" with an optional note on a paused capture; a paused label in the inbox.

## Out of scope

Executing plans (021). Questions (022). Images (031).

## Acceptance criteria

- [x] Tests with the scripted chat fake and test server: calls then plan; calls then done; several pure turns in one round.
- [x] A plan containing a pure tool, `calls` containing an impure tool, and mixed kinds are each rejected and repaired once.
- [x] A failing pure call becomes a result and the round continues.
- [x] Reaching a pure or context limit removes `calls` from the next schema.
- [x] A capture pauses at the round limit and continues when requeued.
- [x] An untrusted result taints the capture.
- [x] A real capture reaches a sensible turn with the configured model (manual check, recorded in Notes).

## Notes

- The turn schema is a root object with `kind`, `calls` and `summary`. Unused fields are null. OpenAI strict mode (`strict: true`) accepted it. llama.cpp b13368 also accepted it and produced a matching JSON object. Spec §8.2 records that shape.
- `arguments` is a JSON-encoded string in the schema. Validation also accepts an arguments object, then checks the tool's own input schema with `github.com/santhosh-tekuri/jsonschema/v6`.
- Round `steps` are `[{"calls":[{"server","tool","arguments","result","error","trust"}]}]`. Capture detail returns `tainted` for the capture's effective taint.
- Agent jobs carry `trigger` (`capture`, `requeue`, `retry`, `followup`). Pause counts rounds since the latest `capture`, `requeue`, `undo` or `followup`. A `questions` turn fails validation until 022.
- Manual check on 23 Dec 2026: capture "Remind me to buy oat milk tomorrow morning." with chat model `gpt-6.1-terra` finished as `done` / `no_action`. The summary said it could not set a reminder and restated the request for 24 December. Continue on a paused capture started a second round that used the continue note.
- Thread and pure-result text are rendered from `thread.tmpl` and `results.tmpl`, with `capture.tmpl` and `round.tmpl` as partials. Go prepares the typed data (clock, notes, compact JSON). `prompt_version` hashes those templates with `agent.tmpl` or `repair.tmpl`.
