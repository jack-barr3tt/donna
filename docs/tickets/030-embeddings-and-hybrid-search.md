# 030: Embeddings and hybrid search

- **Phase:** 4, Memory
- **Status:** done
- **Depends on:** 011, 029
- **Spec:** §8.7, §9.2, §9.4

## Goal

Memory search finds things by meaning as well as by words.

## Scope

- `backend/search/`: given a table's full-text and vector columns, run both searches, merge with reciprocal rank fusion, return the top k. `memory.search: fulltext` turns the vector half off.
- Embedding jobs on create and update; snooze when the endpoint is down; rows without vectors are still found by full text.
- Re-embed in batches when the embedding URL or model changes in Settings, using full text meanwhile.
- HNSW index (cosine).

## Out of scope

Search inside a notes app the user connects over MCP.

## Acceptance criteria

- [x] Tests with the embedding fake: rank fusion order, missing embeddings, `fulltext` mode.
- [x] Changing the embedding URL or model re-embeds every memory.
- [x] "Book a doctor's appointment" finds a memory about "GP" with a real model (recorded in Notes).

## Notes

- `GET /memories?query=` and `memory_search` share `memory.Service.Search`. Hybrid search runs when `memory.search` is `hybrid` and an embedder is set; otherwise search is full-text. Query embedding failures fall back to full-text.
- Create and text updates enqueue `memory_embed`. Changing the embedding URL or model in Settings clears stored vectors and enqueues `memory_reembed`, which fills them in batches of 32. Startup catch-up does the same for rows that are missing a current vector. Jobs snooze on `inference.ErrUnavailable`.
- Optional live check: `DONNA_TEST_EMBEDDING_URL` (and optionally `DONNA_TEST_EMBEDDING_MODEL` and `DONNA_TEST_EMBEDDING_KEY`). With OpenAI `text-embedding-3-small` at 768 dimensions, "Book a doctor's appointment" ranked a memory about "GP" first.
- The eval runner is ticket 037, so evals were not run.
