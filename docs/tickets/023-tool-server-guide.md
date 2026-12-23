# 023: Guide to adding a tool server

- **Phase:** 2, Agent loop and first tools
- **Status:** todo
- **Depends on:** 021
- **Spec:** §8.4, §8.5, §11

## Goal

Someone can add a tool server from one short guide, written from the intended process before any real server is added.

## Scope

- `docs/tools.md`: adding an external server with config (allow-list, choosing pure or impure, trust, auth, writing a good `note`, testing it); writing one of Donna's own servers (when to, classification, call context, own schema, default approval); capture sources as a separate thing; removing a server.
- Write the guide from spec §8.4, §8.5 and §11, the catalogue in `backend/tools/`, and how those tickets say tools should be added. Later tickets that add a server follow this guide and correct it when it is wrong or unclear.
- Link it from `AGENTS.md` and `README.md`.

## Out of scope

Code generators. Adding a real server (024 onwards).

## Acceptance criteria

- [ ] Following only the guide, an agent adds a public MCP server to a local Donna using config alone (recorded in Notes).
- [ ] The guide explains why a read that sends private data elsewhere should be impure.
- [ ] The guide covers both an external server added with config and one of Donna's own servers.

## Notes
