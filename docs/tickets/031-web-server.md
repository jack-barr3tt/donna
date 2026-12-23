# 031: Web server

- **Phase:** 4, Notes, web, images and follow-ups
- **Status:** todo
- **Depends on:** 023
- **Spec:** §8.5.6, §11

## Goal

The agent can search the web and read pages without being able to leak data or reach private services.

## Scope

- `backend/servers/web/`: pure, untrusted tools `web_search` against the user's SearXNG and `web_fetch` returning readable text capped at `tools.web.fetch_max_bytes`.
- `web_fetch` accepts only URLs from the call context (capture and answers) or from `web_search` results for the same capture.
- SSRF protection: `http` and `https` only; reject private, loopback, link-local and CGNAT (`100.64.0.0/10`) addresses and IPv6 equivalents; re-check on every redirect; connect to the checked IP; size and time limits.
- Follow `docs/tools.md`. If the guide is wrong, incomplete or unclear for this server, update it in the same change.

## Out of scope

Deploying SearXNG.

## Acceptance criteria

- [ ] A URL that is not from the capture, an answer or a search result is refused, including a known URL with an added query string.
- [ ] SSRF tests: private IPs, redirects to private IPs, DNS rebinding and other schemes are refused.
- [ ] Using either tool taints the capture.
- [ ] A search works against the user's SearXNG (manual, or pending with the user's URL).
- [ ] The work follows `docs/tools.md`, and the guide is updated if it was wrong or unclear.

## Notes
