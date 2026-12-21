# 018: MCP adapter

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 014
- **Spec:** §2.2, §8.4, §8.4.1, §8.5, §11

## Goal

Any configured MCP server can be exposed through the integration registry: allow-listed read-only tools as lookups, others as action types, with Donna's approval, logging and undo around the tool calls. A service that already has an MCP server covering the queries and writes Donna needs does not get a hand-written API client.

## Scope

- `backend/integrations/mcp/`: one integration per configured server. Config lists servers (name, transport `streamable-http` or `stdio`, URL or command, auth), each with a trust level, an allow-list of tools, and per tool `lookup` or `action`, the Donna type name (`noun.verb`), default approval (default `manual`), optional display title field, optional refresh/read tool, and optional undo (inverse tool, plus a read tool used to snapshot the record before update or delete).
- Use the official Go MCP SDK if mature, otherwise a maintained alternative; record the choice.
- On startup, list tools, map their input schemas to Donna params schemas (rejecting tools whose schemas can't be expressed), register lookups and actions. Tools not on the allow-list are ignored.
- Execute calls the MCP tool. Undo is available when configured: create is undone with the inverse tool; update and delete snapshot first with the read tool, then restore or recreate. If undo is not configured, the action is logged as not undoable.
- `Refresh` calls the configured read tool. `Display` uses the configured title field and type name; a link is included only when a URL template is configured.
- Optional context: a list of tool calls run at the start of triage, each within a token budget, labelled with the server's trust.
- Tool output is text with a token cap, labelled with the server's trust. A server that holds the user's own data (tasks, calendar) is `trusted`; any other MCP server defaults to `untrusted`.
- Health per server; a server that is down disables its types until it recovers (and the plan schema reflects that).
- `Fake` for evals: an in-process MCP server built from fixture tool results.
- Test with a small in-repo MCP test server.

## Out of scope

Vikunja and Google Calendar allow-lists (019, 020). Native integrations for services MCP cannot cover (Obsidian, email, web search). Exposing Donna as an MCP server.

## Acceptance criteria

- [ ] Tests against the test server: allow-listed tools registered with the right names and schemas, others ignored; calling an action executes the tool; lookup and action output carry the configured trust.
- [ ] Undo restores a snapshot for a configured update and deletes a created record; an action with no undo config is stored as not undoable.
- [ ] A name clash with a built-in type fails startup clearly.
- [ ] A down server marks its types disabled and `/health` or `GET /integrations` reports it.

## Notes

- The model never talks MCP. Go lists tools at startup, and lookup passes and approved actions call those tools. Plan-then-execute, approval rules and the action log stay as they are.
- Register each configured server from `main.go` through `integrations.Registry`. Decode `integrations.<name>` with `integrations.Decode`. Store tokens with `integrations.Credentials`.
