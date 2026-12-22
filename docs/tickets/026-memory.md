# 026: Memory

- **Phase:** 3, Clarifications, memory and approval rules
- **Status:** todo
- **Depends on:** 009, 016, 019, 020, 021
- **Spec:** §8.5.2, §8.7, §5.1 (`memories`, `memory_links`), §12.1

## Goal

An always-on memory MCP server. The model reads memories with the pure action `memory.search` and writes them through approvable impure actions. Full-text retrieval only; 027 adds embeddings. View and manage what Donna knows from the browser. The Memory screen and sync stay on the HTTP API.

## Scope

- Follow `docs/integrations.md`. If a step is wrong or missing, update the guide in this ticket.
- `backend/integrations/memory/`: always-on in-process MCP server, registered from `main.go` through the adapter from 020. Config stays in the top-level `memory:` section. Pure action `memory.search` (`query?`, `kind?`, `pinned?`), impure actions `memory.create`, `memory.update`, `memory.link` (default `auto`) with undo. Memories created from a clarification answer are `confirmed`. Provide a `Fake` for evals.
- Tables `memories` (embedding columns nullable and unused until 027) and `memory_links` in `database/schema.sql`, because they sync; pull registration for memories.
- Sync ops `memory.update`, `memory.delete`, `memory.pin` (last write by `client_time` wins), and confirming an unconfirmed memory.
- `memory.search`: `pinned: true` returns pinned memories, capped at `memory.pinned_token_budget` (warn in logs and expose a flag when over budget); a `query` runs full-text search, top `memory.retrieval_top_k`; results include one-hop links and memory IDs; mark unconfirmed; update `last_used_at` and `use_count`. Keep the search behind an interface so 027 can swap in hybrid search. The Memory screen warns when pinned memories exceed the budget.
- Memory screen: search, filter by kind, unconfirmed section with Confirm and Delete, detail view to edit subject, content, tags and kind, pin toggle, linked memories.
- Edits use `memory.update`, `memory.delete`, `memory.pin`.
- Triage and the eval format treat memory as an integration: no memory-specific handling in `triage/`.

## Out of scope

Embeddings (027). Creating memories manually. iOS (049) starts after the web client is complete and 040 is done.

## Acceptance criteria

- [ ] `memory` is registered at startup through the MCP adapter even when config has no disable switch for it.
- [ ] `memory.search` tests: `pinned: true` returns pinned memories, a keyword query finds a match, linked memories are included, unconfirmed memories are labelled.
- [ ] Memories appear in a triage prompt only after `memory.search` returns them.
- [ ] A plan's `memory.create` executes automatically by default and can be undone.
- [ ] Memory edits from the device win by `client_time`.
- [ ] Editing and pinning in the browser persist and survive a refresh.
- [ ] Confirming an unconfirmed memory updates its label in the next `memory.search` result (server-side check recorded in Notes).
- [ ] The plan schema and triage prompt get memory actions from the registry, the same way as any other integration.

## Notes

- Replace the Memory placeholder from ticket 008. Add the page under `web/src/pages/` and the route in `web/src/router.tsx`. If `web/src/components/Placeholder.tsx` is unused after this ticket, delete it.
- The Memory screen manages this integration's records directly. Other screens render actions from `display`. Agent tools go through the memory MCP server; the screen and sync ops do not.
