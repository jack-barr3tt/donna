# 023: External tool servers in the database

- **Phase:** 2, Agent loop and first tools
- **Status:** todo
- **Depends on:** 022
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

MCP OAuth (024). The web wizard (025). Templates (034).

## Acceptance criteria

- [ ] Tests: save a server with a bearer token against the test MCP server; its allow-listed tools appear in `Reader` without a restart; deleting it removes them.
- [ ] `POST /tools/probe` lists the test server's tools and does not persist a row.
- [ ] A bearer token is stored encrypted and is absent from `GET /tools` and from the server GET/PUT responses.
- [ ] Startup no longer reads `tools.servers`. An unknown key of that name fails config load.

## Notes
