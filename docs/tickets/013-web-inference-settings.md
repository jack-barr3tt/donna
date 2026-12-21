# 013: Web inference settings and OpenAI BYOK

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 008, 011, 012
- **Spec:** §2.3, §7 (`GET/PUT /inference`), §9.1, §9.2, §11, §12.1

## Goal

From the browser, set the chat and embedding base URLs and models independently, and store an OpenAI API key for when a URL is OpenAI. This lands with the inference client so early testing can use OpenAI before the home GPU server is up.

## Scope

- Persist chat base URL, chat model, vision, embedding base URL and embedding model in the database, defaulting from `inference.llm.*` and `inference.embedding.*` in `config.yaml`. Chat and embeddings are independent. Changes take effect on the next triage or embedding job without a restart. Changing the embedding URL or model starts the re-embed path from 030 when that ticket exists; until then, store the new setting.
- Store an OpenAI API key encrypted at rest with `ENCRYPTION_KEY` (AES-GCM). If 015 is already done, reuse its credential helper; otherwise add a small helper that 015 can reuse. `OPENAI_API_KEY` is used when no key is stored. The same key is used whenever a chat or embedding URL is OpenAI. The key is never written to `config.yaml`, logs or API responses.
- `GET /inference` returns chat base URL, chat model, vision, embedding base URL, embedding model, and whether a key is stored. `PUT /inference` updates those fields and may include a new key. `GET /inference/models` lists chat and embedding models from each configured URL's models API.
- A chat model that cannot accept images is treated as `vision: false`. OpenAI `text-embedding-*` models request `inference.embedding.dimensions`.
- Web Settings: chat base URL and model, vision toggle, embedding base URL and model, OpenAI key field that shows only whether a key is set, and a check that each configured URL is reachable.
- Ticket 011 already added `OPENAI_API_KEY`, `LLM_API_KEY`, `EMBEDDING_API_KEY`, `config.example.yaml` and `backend/.env.example`. There is no provider setting; the URL is the choice. Self-hosted server keys stay in the environment.

## Out of scope

Self-hosted server deployment (014). Hybrid search (030). iOS inference settings (047).

## Acceptance criteria

- [ ] Switching chat base URL or model in Settings is used by the next triage run (manual end-to-end check, recorded in Notes).
- [ ] Chat and embedding URLs can be set independently, including OpenAI chat with a self-hosted embedding URL and the reverse.
- [ ] `GET /inference` never returns the OpenAI key; a stored key round-trips encrypted and is not plaintext in the database.
- [ ] With chat pointed at OpenAI and a missing or rejected key, `/health` reports inference down and triage jobs snooze.
- [ ] Settings lists models from the configured chat and embedding URLs when those endpoints answer.

## Notes
