# 013: Web inference settings and OpenAI BYOK

- **Phase:** 2, Triage v1
- **Status:** done
- **Depends on:** 008, 011, 012
- **Spec:** §2.3, §7 (`GET/PUT /inference`), §9.1, §9.2, §11, §12.1

## Goal

From the browser, set the chat and embedding base URLs, models and API keys independently. Chat and embeddings use OpenAI BYOK until the home GPU server is deployed after the web client (044).

## Scope

- Persist chat base URL, chat model, vision, embedding base URL and embedding model in the database, set from Settings. Until the first save, use the built-in self-hosted defaults. Chat and embeddings are independent. Changes take effect on the next triage or embedding job without a restart. Changing the embedding URL or model starts the re-embed path from 029 when that ticket exists; until then, store the new setting.
- Store a chat API key and an embedding API key encrypted at rest with `ENCRYPTION_KEY` (AES-GCM). If 014 is already done, reuse its credential helper; otherwise add a small helper that 014 can reuse. The keys are never written to logs or API responses.
- `GET /inference` returns chat base URL, chat model, vision, embedding base URL, embedding model, and whether each key is stored. `PUT /inference` updates those fields and may include a new chat or embedding key. `GET /inference/models` lists chat and embedding models from each configured URL's models API.
- A chat model that cannot accept images is treated as `vision: false`. OpenAI `text-embedding-*` models request `inference.embedding.dimensions`.
- Web Settings: chat base URL, key and model, vision toggle, embedding base URL, key and model, and a check that each configured URL is reachable. Each key field shows only whether a key is set.
- The URL is the choice of endpoint. Chat and embedding URLs, keys, models and vision are set in Settings.

## Out of scope

Self-hosted server deployment (044). Hybrid search (029). iOS inference settings (052).

## Acceptance criteria

- [x] Switching chat base URL or model in Settings is used by the next triage run (manual end-to-end check, recorded in Notes).
- [x] Chat and embedding URLs can be set independently, including OpenAI chat with a self-hosted embedding URL and the reverse.
- [x] `GET /inference` never returns a stored key; a stored key round-trips encrypted and is not plaintext in the database.
- [x] With chat pointed at OpenAI and a missing or rejected key, `/health` reports inference down and triage jobs snooze.
- [x] Settings lists models from the configured chat and embedding URLs when those endpoints answer.

## Notes

- Settings live in `inference_settings`. A missing row uses the built-in self-hosted defaults. `inference.Runtime` rebuilds the chat and embedding clients on `PUT /inference`, so `/health` and the next triage job use the new values without a restart. Ticket 016 should call `Runtime.Chat()`; ticket 029 should start re-embed when the stored embedding URL or model changes.
- The chat and embedding keys are stored in `app_secrets` as `chat_api_key` and `embedding_api_key` with `backend/crypto` AES-GCM. Both `app_secrets` and `integration_credentials` use `crypto.LoadKey` and `crypto.Key`. `ENCRYPTION_KEY` must be 32 bytes, or 32 bytes as hex or base64.
- Chat and embedding URLs, keys, models and vision are set in Settings. `config.yaml` has `inference.llm.timeout` and `inference.embedding.dimensions`. A missing `inference_settings` row uses the built-in self-hosted defaults.
- A chat model that rejects image input, or whose models entry says it has no vision, is stored as `vision: false`. The check uses models metadata when present, otherwise a one-token image probe.
- The placeholder triage worker probes the live chat client and snoozes on `ErrUnavailable`. Ticket 016 replaces that worker and should keep the same probe.
- Manual check on 21 Dec 2026: Settings listed 95 models from `https://api.openai.com/v1`. Saving chat model `gpt-6.1-sol` made the next placeholder triage log `model=gpt-6.1-sol` with no restart. Pointing embeddings at `http://127.0.0.1:9/v1` left chat healthy and marked embedding unavailable. Settings were then restored to `gpt-6.1-terra` and `text-embedding-3-small`. Rejected-key health and snooze are covered by `TestHealthRejectedKey` and `TestPlaceholderTriageSnoozesWhenChatUnavailable`; tests do not call `api.openai.com`.
