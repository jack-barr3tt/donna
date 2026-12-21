# 036: Web search integration

- **Phase:** 4, Notes, images and lookups
- **Status:** todo
- **Depends on:** 032
- **Spec:** §8.5.5, §11, §3.1

## Goal

Untrusted web lookups via a SearXNG instance the user hosts, and a safe page fetcher.

## Scope

- `backend/integrations/web/`: lookup `web.search` (`query`, `max_results?`) returning title, URL, snippet; lookup `web.fetch` (`url`) returning main text extracted with a readability library, capped at `fetch_max_bytes`. Both untrusted. `integrations.web.searxng_url` points at a SearXNG the user already runs. Do not add SearXNG to Donna's deploy files.
- SSRF protection for `web.fetch`: `http`/`https` only, resolve and reject private, loopback, link-local, CGNAT (Tailscale `100.64.0.0/10`) and IPv6 equivalents, re-check on every redirect, connect to the resolved IP to prevent DNS rebinding, size and time limits.
- `Fake` with canned search results and pages.

## Out of scope

Image understanding (037).

## Acceptance criteria

- [ ] SSRF tests: private IPs, redirects to private IPs, DNS rebinding, non-HTTP schemes all refused.
- [ ] Results are labelled untrusted and a run using them cannot auto-execute (test with 027 if done).
- [ ] `web.search` succeeds against the configured SearXNG URL (manual check recorded, or pending with the user's URL).

## Notes
