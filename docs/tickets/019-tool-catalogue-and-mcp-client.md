# 019: Tool catalogue and MCP client

- **Phase:** 2, Agent loop and first tools
- **Status:** todo
- **Depends on:** 018
- **Spec:** §3.2, §8.4, §11, §7 (`GET /tools`)

## Goal

Donna connects to MCP servers from config and knows, for every allowed tool, its schema and whether it is pure or impure.

## Scope

- Use the official Go MCP SDK if it supports streamable HTTP, stdio and in-process transports; otherwise a maintained alternative. Record the choice.
- `backend/tools/`: connect to each enabled entry in `tools.servers`, list tools, and keep the allow-listed ones with name, description, input schema, `access`, default approval, trust and the server's `note`. A listed tool without `access` is impure. A listed tool the server lacks marks that server unhealthy with a clear error. Warn when a tool marked pure has a destructive hint.
- Bearer auth from an environment variable named in config. OAuth arrives in 025.
- `Reader` (list tools, call a pure tool; refuses impure ones) and `Executor` (call an impure tool; refuses pure ones). Executor errors distinguish "the tool reported an error", "never sent" and "outcome unknown".
- Results as text, cut to `agent.tool_result_max_tokens`, with effective trust.
- Registration of Donna's own servers in-process, with classification and default approval in code, and `_meta` call context. External servers never receive `_meta`.
- Health per server with reconnection. A down server's tools are not listed.
- `GET /tools`, and a read-only tool list in web Settings.
- An in-repo test MCP server with pure and impure tools, reused by later tests.

## Out of scope

Real servers (023 onwards). Changing approval rules (028).

## Acceptance criteria

- [ ] Tests against the test server over HTTP, stdio and in-process: allow-listed tools appear with their own names and schemas; others do not.
- [ ] `Reader` refuses an impure tool, and a tool with no `access` counts as impure.
- [ ] A timeout after sending is reported as unknown, and a refused connection as never sent.
- [ ] `_meta` reaches an in-process server and not an external one.
- [ ] A server that goes down disappears from `Reader` and returns after recovery; `GET /tools` shows its health.

## Notes
