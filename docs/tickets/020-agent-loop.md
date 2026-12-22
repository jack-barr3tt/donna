# 020: Agent loop

- **Phase:** 2, Agent loop and first tools
- **Status:** todo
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
- New `agent.tmpl` and updated `repair.tmpl`.
- Web capture detail: each round's pure calls and results, plan, and done summary; "Continue" with an optional note on a paused capture; a paused label in the inbox.

## Out of scope

Executing plans (021). Questions (022). Images (031).

## Acceptance criteria

- [ ] Tests with the scripted chat fake and test server: calls then plan; calls then done; several pure turns in one round.
- [ ] A plan containing a pure tool, `calls` containing an impure tool, and mixed kinds are each rejected and repaired once.
- [ ] A failing pure call becomes a result and the round continues.
- [ ] Reaching a pure or context limit removes `calls` from the next schema.
- [ ] A capture pauses at the round limit and continues when requeued.
- [ ] An untrusted result taints the capture.
- [ ] A real capture reaches a sensible turn with the configured model (manual check, recorded in Notes).

## Notes
