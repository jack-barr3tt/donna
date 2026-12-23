# 027: Donna Memory

- **Phase:** 3, Memory and approval rules
- **Status:** todo
- **Depends on:** 023
- **Spec:** §8.7, §8.5.2, §5.1 (`memories`, `memory_links`), §12.1

## Goal

One memory service that the agent uses over MCP and the user manages from the browser. Full-text search only; 028 adds embeddings.

## Scope

- `backend/memory/`: store and rules, with search behind an interface so 028 can replace it. Tables `memories` and `memory_links`, with pull registration.
- In-process MCP server with `memory_search` (pure) and `memory_create`, `memory_update`, `memory_link` and `memory_delete` (impure). Declared defaults per §8.7; `auto` takes effect with 029.
- `confirmed` and `source_capture_id` come from the call context, not from the model.
- Pinned memories in the thread, capped at `memory.pinned_token_budget`.
- Ops `memory.update`, `memory.delete` and `memory.pin`, including confirming a memory; last write by `client_time` wins.
- Memory page: search, filter by kind, unconfirmed section with Confirm and Delete, edit, pin with a budget warning, linked memories.
- Prompt guidance: search before asking who someone is; update rather than duplicate.
- Follow `docs/tools.md`. If the guide is wrong, incomplete or unclear for this server, update it in the same change.

## Out of scope

Embeddings (028). Creating memories by hand.

## Acceptance criteria

- [ ] The agent's tools and the API give the same results for the same data.
- [ ] A memory written by an approved call is confirmed.
- [ ] Search returns linked memories and labels unconfirmed ones.
- [ ] Pinned memories appear in every prompt and respect the budget.
- [ ] Edits and pins in the browser persist, and an older `client_time` loses.
- [ ] The work follows `docs/tools.md`, and the guide is updated if it was wrong or unclear.

## Notes

- Replace the Memory placeholder from 008, and delete `web/src/components/Placeholder.tsx` if it is unused.
