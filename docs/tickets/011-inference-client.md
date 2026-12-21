# 011: Inference client

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 001
- **Spec:** §2.2, §9.1, §9.2, §9.4

## Goal

`backend/inference/`: clients for chat completions with constrained JSON output and for embeddings, an availability probe, and fakes for tests. Chat and embeddings each work against a self-hosted OpenAI-compatible server or OpenAI, chosen independently.

## Scope

- Chat client on `openai-go` with the effective provider, base URL, model and API key: `Plan(ctx, messages, jsonSchema) (raw string, reasoning string, usage, error)` using `response_format: json_schema`, supporting image content parts (used by 036), timeouts from config, and capturing reasoning text when the server returns it (llama.cpp `reasoning_content`, or the equivalent OpenAI field when present).
- Provider `local` (default): `inference.llm.base_url`, no API key required. Provider `openai`: `https://api.openai.com/v1` and the key from the environment until 012 stores one from Settings.
- Embedding client: `Embed(ctx, texts, kind)` where kind is `query` or `document`. Provider `local` (default) uses `inference.embedding.base_url` and applies the configured model's prefixes (EmbeddingGemma's `task: search result | query: ` and `title: none | text: `; keep the prefix table in one place so a model change is one edit). Provider `openai` uses `https://api.openai.com/v1`, the OpenAI key, no prefixes, and requests `dimensions` from config. Returns `[]float32` of `inference.embedding.dimensions`.
- Availability: `Probe(ctx)` for the chat provider and for the embedding provider (`/health` when local; a lightweight authenticated request when OpenAI), cached briefly; `ErrUnavailable` for connection failures and rejected keys so callers can snooze instead of failing.
- A River helper in `jobs/` that turns `ErrUnavailable` into `JobSnooze` with backoff up to 15 minutes.
- Fakes: a scripted chat fake (returns queued responses, records requests) and a deterministic embedding fake (hash-based vectors) for other packages' tests.
- `/health` includes inference and embedding status.
- Config: add `inference.llm.provider` and `inference.embedding.provider` (`local` or `openai`), each defaulting to `local`. Read `OPENAI_API_KEY` as a secret.

## Out of scope

Prompt construction (015, 016). Server deployment (013). Settings UI and listing OpenAI models (012).

## Acceptance criteria

- [ ] Tests against an `httptest` server emulating llama.cpp: JSON schema is sent, reasoning captured, image parts serialised correctly, embedding prefixes applied.
- [ ] Tests against an `httptest` server emulating OpenAI: the API key is sent, JSON schema is sent, embeddings request `dimensions`, no EmbeddingGemma prefixes are applied, and a 401 yields `ErrUnavailable`.
- [ ] A connection-refused error yields `ErrUnavailable`, and a job using the helper is snoozed rather than retried.
- [ ] Optional integration test (skipped unless `DONNA_TEST_LLM_URL` is set) runs one real constrained call.

## Notes
