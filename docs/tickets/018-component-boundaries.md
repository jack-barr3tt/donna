# 018: Component boundaries

- **Phase:** 2, Agent loop and first tools
- **Status:** done
- **Depends on:** 016, 017
- **Spec:** §3.2, §4, §5.1, §5.2, §7

## Goal

The backend is laid out as Core, Agent, Tools and Memory, with the tables the new agent loop needs. Captures still reach the agent job, which finishes each one with a placeholder until 020.

## Scope

- Rename `backend/triage/` to `backend/agent/` and `triage` config to `agent`, with the keys, defaults and validation in §2.3. Keep the prompt loader, inference calls, repair logic and worker shell that 020 reuses. Delete the action, dependency and `@` reference code.
- Remove `backend/integrations/` and `backend/index/`. Move the credential store to `backend/tools/` as `tool_credentials`. Remove `GET /integrations`; 019 adds `GET /tools`.
- Replace the `integrations`, `approval_defaults` and `scheduling` config sections with `tools`, `notes`, `web` and `followups` (§2.3), including `config.example.yaml`.
- Migration: create `agent_runs`, `plans` and `tool_calls`; drop `triage_runs` and `actions`; rename `integration_credentials`; add capture statuses `executing` and `paused`. Existing captures in `awaiting_approval` or `triaging` go back to `queued`. The user has approved losing existing data: the only deployment is a local dev server holding test data.
- Create empty-but-compiling packages `backend/plans/`, `backend/tools/`, `backend/servers/` and `backend/memory/` only where this ticket puts code in them.
- The Agent/Core contract (load a thread, store a round's outcome) lives in `backend/agentcontract`. Agent and Core both import it; Core implements it and `main.go` wires it.
- `depguard` rules for §3.2: `agent` may not import Core packages, `memory` or `servers`; only `main.go` and `tools` wiring may import `servers`; Core may not import `agent` or `servers`.
- Pull registrations and OpenAPI types for `agent_run`, `plan` and `tool_call`. Capture detail in the web app reads the new shape.

## Out of scope

The MCP client (019), the loop (020), execution (021).

## Acceptance criteria

- [x] The migration applies to an empty database and to one holding data from 016, and rolls back.
- [x] Lint fails when `agent` imports a Core package (checked once by hand, recorded in Notes).
- [x] No code or config refers to integrations, action types, lookups or `depends_on`.
- [x] A new capture is processed by the placeholder agent and capture detail still renders.

## Notes

- 014 and 016 built the registry and pipeline this ticket replaces.
- Hand check: adding `github.com/jack-barr3tt/donna/backend/captures` to `backend/agent/runner.go` made `depguard` fail; adding `github.com/jack-barr3tt/donna/backend/agent` to `backend/plans/plans.go` also failed. Both imports were then removed.
- `depguard` names the packages `agent` may import, and denies `agent` and `servers` everywhere except the files that wire them. A new Core package is covered without editing the file list.
- `plans.Service` implements `agentcontract.Core`. `main.go` passes it to the agent. The placeholder stores a `done` round with summary `The agent loop is not running yet.` and sets the capture `no_action`. The worker still probes chat and snoozes if it is unavailable. Ticket 020 replaces the placeholder.
- Agent jobs are not unique by capture. A completed unique job would block requeue until River cleaned it up. The worker skips a capture that is no longer `queued`.
- A capture that was already `queued` when this migration ran, and whose old `triage` job had finished, stays queued until it is requeued.
- The kept prompt is still named `triage`; 020 replaces it.
- Shipped server settings later moved under `tools` (`tools.notes`, `tools.web`). External servers stay under `tools.servers`; Vikunja and Google Calendar enter `config.example.yaml` in 024 and 025.
