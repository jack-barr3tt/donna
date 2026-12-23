# 030: Embeddings and hybrid search

- **Phase:** 4, Memory
- **Status:** todo
- **Depends on:** 011, 029
- **Spec:** §8.7, §9.2, §9.4

## Goal

Memory search finds things by meaning as well as by words, through a library the notes server can reuse.

## Scope

- `backend/search/`: given a table's full-text and vector columns, run both searches, merge with reciprocal rank fusion, return the top k. `memory.search: fulltext` turns the vector half off.
- Embedding jobs on create and update; snooze when the endpoint is down; rows without vectors are still found by full text.
- Re-embed in batches when the embedding URL or model changes in Settings, using full text meanwhile.
- HNSW index (cosine).

## Out of scope

Notes (032).

## Acceptance criteria

- [ ] Tests with the embedding fake: rank fusion order, missing embeddings, `fulltext` mode.
- [ ] Changing the embedding URL or model re-embeds every memory.
- [ ] "Book a doctor's appointment" finds a memory about "GP" with a real model (recorded in Notes).

## Notes

- Ticket 029 left search behind `memory.Searcher`. Replace the full-text implementation; keep `GET /memories` and `memory_search` on the same path.
