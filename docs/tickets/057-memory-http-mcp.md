# 057: Memory HTTP MCP

- **Phase:** 5, JavaScript, images, file arguments, approval rules and follow-ups
- **Status:** done
- **Depends on:** 056
- **Spec:** §8.4, §8.5.2, §8.7

## Goal

Memory is a streamable HTTP MCP server. The catalogue speaks HTTP only.

## Scope

- Serve the existing memory tools from the `memory` process at `memory.url`.
- Register memory on the api and agent catalogues with `RegisterHTTP`, including `_meta`.
- Drop stdio and in-process catalogue transports.
- Config: `memory.listen` and `memory.url`.

## Out of scope

Follow-ups (034), which will register over HTTP.

## Acceptance criteria

- [x] The agent can call `memory_search` over HTTP, and `_meta` reaches the memory server.
- [x] Catalogue tests cover HTTP only.
- [x] `GET /memories` and sync still use the shared memory service.

## Notes

The memory process also serves `GET /health` so Compose can wait for it. Local default is `memory.listen: 127.0.0.1:8092` and `memory.url: http://127.0.0.1:8092/mcp`.
