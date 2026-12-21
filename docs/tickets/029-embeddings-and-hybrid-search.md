# 029: Embeddings and hybrid search

- **Phase:** 3, Clarifications, memory and approval rules
- **Status:** todo
- **Depends on:** 011, 028
- **Spec:** §8.7 (hybrid search), §9.2

## Goal

Hybrid full-text plus vector search for memories, built as a reusable search component that the document index (032) also uses.

## Scope

- `backend/search/`: given a table's full-text and embedding columns, run both searches, merge with reciprocal rank fusion, return top k. `memory.search: fulltext` config disables the vector half.
- Embedding on write: memory create and update enqueue an embedding job; the job writes `embedding` and `embedding_model`; embedding server unavailable means snooze, and search falls back to full-text for rows without vectors.
- Re-embedding job when the effective embedding URL or model differs from stored `embedding_model`, in batches. Search falls back to full-text while that runs. Ticket 013 already stores URL and model changes and rebuilds the live embedding client; this ticket starts the re-embed when those values change.
- HNSW index on the vector column (cosine).
- Retrieval eval cases where keyword search fails but meaning matches ("book a doctor's appointment" finding "GP"), plus a comparison run of `hybrid` versus `fulltext` recorded in Notes.

## Out of scope

Document index (032).

## Acceptance criteria

- [ ] Tests with the deterministic embedding fake: RRF ordering, fallback when embeddings are missing, `fulltext` mode ignoring vectors.
- [ ] Changing the configured embedding URL or model re-embeds every memory.
- [ ] Hybrid versus full-text comparison recorded (with a real embedding model if reachable).

## Notes
