# 037: Web search integration

- **Phase:** 4, Notes, images and lookups
- **Status:** todo
- **Depends on:** 033
- **Spec:** §8.5.4, §11, §3.1

## Goal

Untrusted web lookups via self-hosted SearXNG on the home server, and a safe page fetcher.

## Scope

- Deploy: SearXNG in `deploy/inference/docker-compose.yml` (or a sibling compose file) on the home server, JSON format enabled, bound to the tailnet, with a reasonable engine set; runbook section.
- `backend/integrations/web/`: lookup `web.search` (`query`, `max_results?`) returning title, URL, snippet; lookup `web.fetch` (`url`) returning main text extracted with a readability library, capped at `fetch_max_bytes`. Both untrusted.
- SSRF protection for `web.fetch`: `http`/`https` only, resolve and reject private, loopback, link-local, CGNAT (Tailscale `100.64.0.0/10`) and IPv6 equivalents, re-check on every redirect, connect to the resolved IP to prevent DNS rebinding, size and time limits.
- `Fake` with canned search results and pages.

## Out of scope

Image understanding (038).

## Acceptance criteria

- [ ] SSRF tests: private IPs, redirects to private IPs, DNS rebinding, non-HTTP schemes all refused.
- [ ] Results are labelled untrusted and a run using them cannot auto-execute (test with 027 if done).
- [ ] SearXNG reachable from the VPS over the tailnet and not publicly (manual check recorded).

## Notes
