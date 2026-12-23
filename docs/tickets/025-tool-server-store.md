# 025: External tool servers in the database

- **Phase:** 3, Account, tools and intake
- **Status:** done
- **Depends on:** 023
- **Spec:** §2.3, §5.1 (`tool_servers`, `tool_server_tools`, `tool_credentials`), §8.4, §7

## Goal

The catalogue connects to external MCP servers stored in the database. Adding or changing one takes effect without a restart.

## Scope

- Tables `tool_servers` and `tool_server_tools`. Remove `tools.servers` from config, validation and `config.example.yaml`.
- Catalogue loads enabled external servers from the database, plus Donna's own servers. Reload when a server is added, changed or removed.
- Auth `none` and `bearer`. Store the bearer token in `tool_credentials`. Never return it from the API.
- `POST /tools/probe`: connect to a candidate HTTP URL, detect whether it needs auth, list tools. Do not save.
- `POST /tools/servers`, `PUT /tools/servers/{name}`, `DELETE /tools/servers/{name}`.
- A listed tool the server lacks marks that server unhealthy. A newly published tool stays disabled until classified.

## Out of scope

MCP OAuth (026). The web wizard (027). Templates (036).

## Acceptance criteria

- [x] Tests: save a server with a bearer token against the test MCP server; its allow-listed tools appear in `Reader` without a restart; deleting it removes them.
- [x] `POST /tools/probe` lists the test server's tools and does not persist a row.
- [x] A bearer token is stored encrypted and is absent from `GET /tools` and from the server GET/PUT responses.
- [x] Startup no longer reads `tools.servers`. An unknown key of that name fails config load.

## Notes

- External servers are stored in `tool_servers` / `tool_server_tools`. The bearer token lives in `tool_credentials` as `token`. `GET /tools` and `GET /tools/servers/{name}` return `token_set`, never the token. `PUT` keeps the current token when `token` is omitted or empty.
- The catalogue reloads from the database on create, update and delete. A tool the connected server publishes that is not stored yet is inserted with `enabled = false` and is listed on `GET /tools` so Settings can classify it.
- `Catalogue.RegisterChild` starts a stdio server. `Catalogue.RegisterHTTP` connects to one of Donna's streamable HTTP servers. Ticket 031 uses `RegisterHTTP` for `js`.
- Probe treats HTTP 401 or 403 as bearer auth unless protected-resource metadata names an authorization server, in which case ticket 026 reports OAuth.
