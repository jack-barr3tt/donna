# 027: MCP setup wizard

- **Phase:** 3, Account, tools and intake
- **Status:** todo
- **Depends on:** 024, 026
- **Spec:** §8.4, §12.1, §11

## Goal

The user adds, edits and removes an external MCP server from web Settings, without editing config.

## Scope

- Settings wizard: URL, detected auth (none, bearer token, OAuth), discover tools, allow-list, pure or impure, default approval, trust, `note`, save.
- Own servers appear in the tool list and skip the wizard.
- Re-open a saved server to change classification, token or note. A newly discovered tool is shown disabled until the user classifies it.
- A read that sends free text to an untrusted party is suggested as impure, with that reason on the classification step.

## Out of scope

Stdio servers. iOS wizard (the phone lists servers from `GET /tools`). Templates for known servers (037).

## Acceptance criteria

- [ ] From Settings, add the test MCP server over HTTP with no auth, classify its tools, and see them on `GET /tools` without a restart.
- [ ] A bearer-token server can be added; the token is not shown again after save.
- [ ] An OAuth server starts the browser flow and returns to Settings connected.
- [ ] Removing a server from Settings drops it from `GET /tools` and from the agent's tool list.
- [ ] The classification step explains that a read which sends private data elsewhere is impure.

## Notes

- `GET /tools` includes disabled discovered tools (`enabled: false`). `GET /tools/servers/{name}` returns the stored URL, auth, classification and `token_set`. The bearer token is never returned.
- OAuth: save the server (and client ID and secret when the authorization server needs a pre-registered client), call `GET /tools/oauth/start?server=`, then send the browser to `authorization_url`. The callback stores tokens and redirects to `/settings`. `GET /oauth/client.json` is Donna's Client ID Metadata Document.
