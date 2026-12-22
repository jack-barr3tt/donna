# 031: Web search integration

- **Phase:** 4, Notes, images and search
- **Status:** todo
- **Depends on:** 019, 021
- **Spec:** §8.5.6, §11, §3.1

## Goal

Untrusted web pure actions via a SearXNG instance the user hosts, and a safe page fetcher.

## Scope

- Follow `docs/integrations.md`. If a step is wrong or missing, update the guide in this ticket.
- `backend/integrations/web/`: pure action `web.search` (`query`, `max_results?`) returning title, URL, snippet; pure action `web.fetch` (`url`) returning main text extracted with a readability library, capped at `fetch_max_bytes`. Both untrusted. `integrations.web.searxng_url` points at a SearXNG the user already runs. Do not add SearXNG to Donna's deploy files.
- SSRF protection for `web.fetch`: `http`/`https` only, resolve and reject private, loopback, link-local, CGNAT (Tailscale `100.64.0.0/10`) and IPv6 equivalents, re-check on every redirect, connect to the resolved IP to prevent DNS rebinding, size and time limits.
- `Fake` with canned search results and pages.

## Out of scope

Image understanding (032).

## Acceptance criteria

- [ ] SSRF tests: private IPs, redirects to private IPs, DNS rebinding, non-HTTP schemes all refused.
- [ ] Results are labelled untrusted and a run using them cannot auto-execute (test with 025 if done).
- [ ] `web.search` succeeds against the configured SearXNG URL (manual check recorded, or pending with the user's URL).
- [ ] `docs/integrations.md` matches this integration, including any corrections found while building it.

## Notes
