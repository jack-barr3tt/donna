# 013: Inference server deployment

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** none
- **Spec:** §3.1, §9.1, §9.2, §9.5

## Goal

Reproducible configs for serving the triage model and the embedding model on the home GPU server over the tailnet, so that moving to other hardware is only a config change in Donna. OpenAI BYOK (011, 012) lands first so early testing can use OpenAI for chat, embeddings, or both; this ticket is still needed for the self-hosted path.

## Scope

- `deploy/inference/docker-compose.yml` for a Linux host with an NVIDIA GPU: `llama-server` (CUDA image, llama.cpp build b11556 or later) serving Bonsai 27B `Q2_0` with its `--mmproj`, `--jinja`, 32k context, reasoning on, flash attention, one slot, bound to the Tailscale interface; a second CPU-only `llama-server --embeddings` serving EmbeddingGemma 300M (check whether it needs `--pooling mean` or reads it from the GGUF). Model files on a volume, with a script to download pinned versions and verify checksums.
- An optional profile serving Gemma 4 12B Q4_K_M for the model comparison in 022.
- `deploy/inference/README.md`: tailnet setup, starting and checking each server, expected VRAM use, how to point Donna at a different host (`inference.llm.base_url` and `inference.embedding.base_url`), and that OpenAI BYOK is done by setting the chat or embedding base URL to `https://api.openai.com/v1`.
- A smoke script that sends one constrained JSON request (with an image) and one embedding request and prints latency and tokens per second.

## Out of scope

Choosing or installing hardware. Integration services, including SearXNG.

## Acceptance criteria

- [ ] The smoke script succeeds against the server from another tailnet machine; results recorded in Notes (VRAM, prompt and generation speed).
- [ ] Neither server is reachable from outside the tailnet.
## Notes

- Needs the user's server; prepare configs and ask them to run the steps that need hardware access. Keep hardware details out of the repository (spec §2.4).
- The VPS Donna stack reaches this server through the VPS Tailscale install. Point `inference.llm.base_url` and `inference.embedding.base_url` at the home server's tailnet name or Tailscale IP.
