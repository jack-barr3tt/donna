# 012: Web inference settings and OpenAI BYOK

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 008, 011
- **Spec:** §2.3, §7 (`GET/PUT /inference`), §9.1, §9.2, §11, §12.1

## Goal

From the browser, choose self-hosted inference or OpenAI with the user's own API key, and pick the chat model and the embedding model independently. This lands with the inference client so early testing can use OpenAI before the home GPU server is up.

## Scope

- Persist chat provider (`local` or `openai`), chat model, vision, embedding provider and embedding model in the database, defaulting from `inference.llm.*` and `inference.embedding.*` in `config.yaml`. Chat and embeddings are independent. Changes take effect on the next triage or embedding job without a restart. Changing the embedding provider or model starts the re-embed path from 029 when that ticket exists; until then, store the new setting.
- Store an OpenAI API key encrypted at rest with `ENCRYPTION_KEY` (AES-GCM). If 014 is already done, reuse its credential helper; otherwise add a small helper that 014 can reuse. `OPENAI_API_KEY` is used when no key is stored. The same key is used for OpenAI chat and OpenAI embeddings. The key is never written to `config.yaml`, logs or API responses.
- `GET /inference` returns chat provider, chat model, vision, embedding provider, embedding model, and whether a key is stored. `PUT /inference` updates those fields and may include a new key. `GET /inference/models` lists chat and embedding models for the current providers: OpenAI's models API when that provider is `openai`, or the configured local model name when `local`.
- When a provider is `openai`, that client uses `https://api.openai.com/v1` and the stored or environment key. A chat model that cannot accept images is treated as `vision: false`. OpenAI embeddings request `inference.embedding.dimensions`.
- Web Settings: chat provider and model, vision toggle, embedding provider and model, OpenAI key field that shows only whether a key is set, and a check that each configured provider is reachable.
- Update `config.example.yaml`, `backend/.env.example` (`OPENAI_API_KEY`) and the typed config for `inference.llm.provider` and `inference.embedding.provider`.

## Out of scope

Self-hosted server deployment (013). Hybrid search (029). iOS inference settings (046).

## Acceptance criteria

- [ ] Switching chat provider or model in Settings is used by the next triage run (manual end-to-end check, recorded in Notes).
- [ ] Chat and embedding providers can be set independently, including OpenAI chat with local embeddings and the reverse.
- [ ] `GET /inference` never returns the OpenAI key; a stored key round-trips encrypted and is not plaintext in the database.
- [ ] With chat `provider: openai` and a missing or rejected key, `/health` reports inference down and triage jobs snooze.
- [ ] Settings lists OpenAI chat and embedding models when a valid key is present.

## Notes
