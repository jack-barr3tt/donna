# 011: Inference client

- **Phase:** 2, Triage v1
- **Status:** done
- **Depends on:** 001
- **Spec:** §2.2, §9.1, §9.2, §9.4

## Goal

`backend/inference/`: clients for chat completions with constrained JSON output and for embeddings, an availability probe, and fakes for tests. Chat and embeddings each take a base URL, so either can point at a self-hosted OpenAI-compatible server or at OpenAI.

## Scope

- Chat client on `openai-go` with the configured base URL, model and API key: `Plan(ctx, messages, jsonSchema) (raw string, reasoning string, usage, error)` using `response_format: json_schema`, supporting image content parts (used by 037), timeouts from config, and capturing reasoning text when the server returns it (llama.cpp `reasoning_content`, or the equivalent OpenAI field when present).
- Chat and embeddings each use their configured `base_url`. The OpenAI key from the environment (until 013 stores one from Settings) is sent only when that URL is `api.openai.com`.
- Embedding client: `Embed(ctx, texts, kind)` where kind is `query` or `document`. Applies the configured model's prefixes from one table (EmbeddingGemma's `task: search result | query: ` and `title: none | text: `). Models named `text-embedding-*` request `dimensions` from config. Returns `[]float32` of `inference.embedding.dimensions`.
- Availability: `Probe(ctx)` for chat and for embeddings (`GET {base_url}/models`), cached briefly; `ErrUnavailable` for connection failures and rejected keys so callers can snooze instead of failing.
- A River helper in `jobs/` that turns `ErrUnavailable` into `JobSnooze` with backoff up to 15 minutes.
- Fakes: a scripted chat fake (returns queued responses, records requests) and a deterministic embedding fake (hash-based vectors) for other packages' tests.
- `/health` includes inference and embedding status.
- Config: chat and embeddings each have a `base_url` and `model`. Read `OPENAI_API_KEY` as a secret.

## Out of scope

Prompt construction (016, 017). Server deployment (014). Settings UI and listing OpenAI models (013).

## Acceptance criteria

- [x] Tests against an `httptest` server emulating llama.cpp: JSON schema is sent, reasoning captured, image parts serialised correctly, embedding prefixes applied.
- [x] Tests against an `httptest` server emulating OpenAI: the API key is sent, JSON schema is sent, embeddings request `dimensions`, no EmbeddingGemma prefixes are applied, and a 401 yields `ErrUnavailable`.
- [x] A connection-refused error yields `ErrUnavailable`, and a job using the helper is snoozed rather than retried.
- [x] Optional integration test (skipped unless `DONNA_TEST_LLM_URL` is set) runs one real constrained call.

## Notes

- Clients live in `backend/inference/`. `NewChat` and `NewEmbedding` take the typed config plus `OPENAI_API_KEY`. Ticket 013 should rebuild or swap these clients when Settings change base URL, model or key.
- There is no `provider` setting. Point `base_url` at the server you want. If that server needs a key, set `LLM_API_KEY` or `EMBEDDING_API_KEY`. The OpenAI key is sent only when the URL is `api.openai.com` and no endpoint key is set. The client stays on `openai-go` v4. The SDK refuses to attach a key to remote HTTP, so the HTTP client adds `Authorization` after the SDK builds the request.
- Embedding prefixes live in `prefixes` in `embed.go` and are chosen by model name. A model missing from that table is sent unprefixed. `text-embedding-*` models request `dimensions`.
- `jobs.SnoozeIfUnavailable` maps `ErrUnavailable` to River `JobSnooze` with backoff from 30s doubling up to 15 minutes, using the job's `snoozes` metadata. Ticket 017 and 030 should call it from workers.
- `GET /health` now includes `inference` and `embedding` (`ok` or `unavailable`). Database failure is still 503; inference being down returns 200 with `status: degraded`.
- Optional live check: `DONNA_TEST_LLM_URL` (and optionally `DONNA_TEST_LLM_MODEL`) against a local OpenAI-compatible server.
