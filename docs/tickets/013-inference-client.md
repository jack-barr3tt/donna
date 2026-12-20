# 013: Inference client

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 001
- **Spec:** §2.2, §9.1, §9.2, §9.4

## Goal

`backend/inference/`: clients for chat completions with constrained JSON output and for embeddings, an availability probe, and fakes for tests.

## Scope

- Chat client on `openai-go` with `inference.llm.base_url` and `model`: `Plan(ctx, messages, jsonSchema) (raw string, reasoning string, usage, error)` using `response_format: json_schema`, supporting image content parts (used by 038), timeouts from config, and capturing reasoning text when the server returns it (llama.cpp `reasoning_content`).
- Embedding client: `Embed(ctx, texts, kind)` where kind is `query` or `document`, applying the configured model's prefixes (EmbeddingGemma's `task: search result | query: ` and `title: none | text: `; keep the prefix table in one place so a model change is one edit), returning `[]float32` of `inference.embedding.dimensions`.
- Availability: `Probe(ctx)` calling the server's `/health`, cached briefly; `ErrUnavailable` for connection failures so callers can snooze instead of failing.
- A River helper in `jobs/` that turns `ErrUnavailable` into `JobSnooze` with backoff up to 15 minutes.
- Fakes: a scripted chat fake (returns queued responses, records requests) and a deterministic embedding fake (hash-based vectors) for other packages' tests.
- `/health` includes inference and embedding status.

## Out of scope

Prompt construction (016, 017). Server deployment (014).

## Acceptance criteria

- [ ] Tests against an `httptest` server emulating llama.cpp: JSON schema is sent, reasoning captured, image parts serialised correctly, embedding prefixes applied.
- [ ] A connection-refused error yields `ErrUnavailable`, and a job using the helper is snoozed rather than retried.
- [ ] Optional integration test (skipped unless `DONNA_TEST_LLM_URL` is set) runs one real constrained call.

## Notes
