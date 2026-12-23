# 024: MCP OAuth

- **Phase:** 2, Agent loop and first tools
- **Status:** todo
- **Depends on:** 023
- **Spec:** §8.4 (Auth), §7, §11

## Goal

Donna can connect to an HTTP MCP server that uses MCP OAuth 2.1, including one that needs a pre-registered client.

## Scope

- Probe detects OAuth from a 401 and protected-resource metadata.
- Authorization code with PKCE, resource indicator, RFC 8414 and OpenID discovery.
- Client registration by Client ID Metadata Document, then dynamic registration. When neither works, the wizard collects a client ID and secret.
- `GET /tools/oauth/start` and `GET /tools/oauth/callback` with a state parameter. Tokens in `tool_credentials`. Refresh on expiry. A revoked token marks the server unhealthy.
- Publish Donna's client metadata document at a public URL on the API host.
- Tests use a fake authorization server and token endpoint. Nothing external is called.

## Out of scope

The web wizard screens (025). Known MCP templates (034). Gmail API intake (036).

## Acceptance criteria

- [ ] A fake MCP server that requires OAuth can be probed, authorized, and listed in the catalogue.
- [ ] Refresh on expiry works; a revoked refresh token marks the server unhealthy.
- [ ] A server whose authorization server rejects CIMD and dynamic registration accepts a stored client ID and secret.
- [ ] Tokens and the client secret are never returned by the API.

## Notes

- Google Calendar MCP needs a pre-registered OAuth client with Google's AI-agent setting. That is still MCP OAuth, not a separate Google auth type.
