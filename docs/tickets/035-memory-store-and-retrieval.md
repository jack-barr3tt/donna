# 035: Memory store and retrieval

- **Phase:** 3, Clarifications, memory and approval rules
- **Status:** todo
- **Depends on:** 020
- **Spec:** §8.7, §5.1 (`memories`, `memory_links`), §8.5.5

## Goal

Structured memories that Donna reads in every run (pinned plus retrieved) and writes through approvable actions. Full-text retrieval only; 036 adds embeddings.

## Scope

- Tables `memories` (embedding columns nullable and unused until 036) and `memory_links`; pull registration for memories.
- Sync ops `memory.update`, `memory.delete`, `memory.pin` (last write by `client_time` wins), and confirming an unconfirmed memory.
- Core action types `memory.create`, `memory.update`, `memory.link` (default `auto`), with undo; memories created from a clarification answer are `confirmed`.
- Core lookup `memory.search` (`query`, `kind?`), usable once 040 lands; implement the function now.
- `backend/memory/` retrieval: all pinned memories (warn in logs and expose a flag when over `memory.pinned_token_budget`), plus full-text search over the rest with the capture body (and thread on answer runs), top `memory.retrieval_top_k`, plus one-hop links; mark unconfirmed; update `last_used_at` and `use_count`. Keep the search behind an interface so 036 can swap in hybrid search.
- Inject memories into the triage context with IDs so plans can update rather than duplicate.
- Eval case support for `memories` and cases: a pinned fact used, a non-pinned memory found by keyword, a memory update rather than a duplicate.

## Out of scope

Embeddings (036). Web (037), then iOS (038).

## Acceptance criteria

- [ ] Retrieval tests: pinned always included, keyword match found, linked memory included, unconfirmed labelled.
- [ ] A plan's `memory.create` executes automatically by default and can be undone.
- [ ] Memory edits from the device win by `client_time`.

## Notes
