# 029: Donna Memory

- **Phase:** 4, Memory
- **Status:** done
- **Depends on:** 022
- **Spec:** §8.7, §8.5.2, §5.1 (`memories`, `memory_links`), §12.1

## Goal

One memory service that the agent uses over MCP and the user manages from the browser. Full-text search only; 030 adds embeddings.

## Scope

- `backend/memory/`: store and rules, with search behind an interface so 030 can replace it. Tables `memories` and `memory_links`, with pull registration.
- In-process MCP server with `memory_search` (pure) and `memory_create`, `memory_update`, `memory_link` and `memory_delete` (impure). Declared defaults per §8.7; `auto` takes effect with 033.
- `confirmed` and `source_capture_id` come from the call context, not from the model.
- Pinned memories in the thread, capped at `memory.pinned_token_budget`.
- Ops `memory.update`, `memory.delete` and `memory.pin`, including confirming a memory; last write by `client_time` wins.
- Memory page: search, unconfirmed section with Confirm and Delete, edit, pin with a budget warning, linked memories.
- Prompt guidance: search before asking who someone is; update rather than duplicate.

## Out of scope

Embeddings (030). Creating memories by hand.

## Acceptance criteria

- [x] The agent's tools and the API give the same results for the same data.
- [x] A memory written by an approved call is confirmed.
- [x] Search returns linked memories and labels unconfirmed ones.
- [x] Pinned memories appear in every prompt and respect the budget.
- [x] Edits and pins in the browser persist, and an older `client_time` loses.

## Notes

- `GET /memories?query=` uses the same search as `memory_search`. Without a query, the Memory screen lists every live memory. Hybrid search is ticket 030.
- `confirmed` and `source_capture_id` come from MCP `_meta` (`donna/approved`, `donna/capture_id`). Until 033, every executed call is user-approved, so agent writes are confirmed. 033 must pass `donna/approved` false for rule-approved calls.
- Memory edits store `client_time`. An older op is applied as a no-op and still recorded.
- `memory_links` sync with `seq` and tombstones so the phone can list linked memories.
- Logged-in `/memory` can be checked with the local development account in `AGENTS.md`.
- Catalogue name, note and tool classification live in `shared/servers/memory/`. The api and agent processes register the server with `servers.RegisterOwn`.
