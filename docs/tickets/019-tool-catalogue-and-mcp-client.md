# 019: Tool catalogue and MCP client

- **Phase:** 2, Agent loop
- **Status:** done
- **Depends on:** 018
- **Spec:** §3.2, §8.4, §11, §7 (`GET /tools`)

## Goal

Donna connects to MCP servers from config and knows, for every allowed tool, its schema and whether it is pure or impure.

## Scope

- Use the official Go MCP SDK if it supports streamable HTTP, stdio and in-process transports; otherwise a maintained alternative. Record the choice.
- `backend/tools/`: connect to each enabled entry in `tools.servers`, list tools, and keep the allow-listed ones with name, description, input schema, `access`, default approval, trust and the server's `note`. A listed tool without `access` is impure. A listed tool the server lacks marks that server unhealthy with a clear error. Warn when a tool marked pure has a destructive hint.
- Bearer auth from an environment variable named in config. OAuth arrives in 026.
- `Reader` (list tools, call a pure tool; refuses impure ones) and `Executor` (call an impure tool; refuses pure ones). Executor errors distinguish "the tool reported an error", "never sent" and "outcome unknown".
- Results as text, cut to `agent.tool_result_max_tokens`, with effective trust.
- Registration of Donna's own servers in-process, with classification and default approval in code, and `_meta` call context. External servers never receive `_meta`.
- Health per server with reconnection. A down server's tools are not listed.
- `GET /tools`, and a read-only tool list in web Settings.
- An in-repo test MCP server with pure and impure tools, reused by later tests.

## Out of scope

Real servers (029 onwards). Changing approval rules (033).

## Acceptance criteria

- [x] Tests against the test server over HTTP, stdio and in-process: allow-listed tools appear with their own names and schemas; others do not.
- [x] `Reader` refuses an impure tool, and a tool with no `access` counts as impure.
- [x] A timeout after sending is reported as unknown, and a refused connection as never sent.
- [x] `_meta` reaches an in-process server and not an external one.
- [x] A server that goes down disappears from `Reader` and returns after recovery; `GET /tools` shows its health.

## Notes

- The catalogue uses `github.com/modelcontextprotocol/go-sdk` v1.9.1. It supports streamable HTTP, stdio (`CommandTransport`) and in-process (`NewInMemoryTransports`). HTTP retries are disabled so an impure call is never sent twice.
- Token cuts use a 4-runes-per-token approximation. The result text is the concatenated MCP text content, or JSON of structured content when there is no text.
- `_meta` keys for Donna's own servers are `donna/capture_id`, `donna/call_id`, `donna/approved`, `donna/trust` and `donna/urls`. An own server may lower a result's trust by setting `donna/trust` to `untrusted` on the result.
- `backend/tools/testserver` is the reusable test MCP server. It pretends to manage a pond of rubber ducks (`ducks_search`, `duck_add`, and a few tools that exist only to exercise errors, timeouts, `_meta` and trust). Stdio tests re-exec the test binary with `DONNA_MCP_TEST_STDIO=1`.
- `GET /tools` already returns approval mode, source and zero approved/rejected counts. Ticket 033 fills the counts from `tool_calls` and adds `PUT /tools/{server}/{tool}/rule`. Google OAuth stays unhealthy until 026.
- Donna's own servers are registered by their tickets: memory with `Catalogue.RegisterOwn`, and `js` with `Catalogue.RegisterHTTP`. Follow-ups arrive later. `GET /tools` lists those own servers with the external ones.
- `main.go` starts the catalogue, gives `GET /tools` the live status, and passes `catalogue.Reader()` to the agent.
