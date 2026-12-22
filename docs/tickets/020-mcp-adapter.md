# 020: MCP adapter

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 014, 019
- **Spec:** §2.2, §8.4, §8.4.1, §8.5, §8.5.7, §11

## Goal

Every agent tool is an MCP tool. The adapter exposes each MCP server through the integration registry: allow-listed read-only tools as pure actions, others as impure action types, with Donna's approval, logging and undo around the tool calls.

## Scope

- `backend/integrations/mcp/`: one integration per MCP server. Config lists servers (name, transport `in-process`, `streamable-http` or `stdio`, URL or command, auth), each with a trust level, an allow-list of tools, and per tool `pure` or `impure`, the Donna type name (`noun.verb`), default approval (default `manual`, impure only), optional display title field, optional refresh/read tool, optional undo (inverse tool, plus a read tool used to snapshot the record before update or delete), and optional injected arguments filled by Go and omitted from the model-facing schema.
- Use the official Go MCP SDK if mature, otherwise a maintained alternative; record the choice.
- On startup, list tools, map their input schemas to Donna params schemas (rejecting tools whose schemas can't be expressed), register pure and impure actions. Tools not on the allow-list are ignored. Injected arguments are stripped from the schema the model sees and filled on each call: from integration config (for example a calendar ID) or from the capture (`captured_at`, `captured_tz`, body).
- Execute calls the MCP tool. Undo is available when configured: create is undone with the inverse tool; update and delete snapshot first with the read tool, then restore or recreate. A first-party undo tool may refuse when the record has changed. If undo is not configured, the action is logged as not undoable.
- `Refresh` calls the configured read tool. `Display` uses display fields returned by the tool when present, otherwise the configured title field and type name; a link is included when a URL template is configured or the tool returns one.
- Tool output is text with a token cap, labelled with the server's trust. A server that holds the user's own data (tasks, calendar, memory, notes) is `trusted`; any other MCP server defaults to `untrusted`.
- Health per server; a server that is down disables its types until it recovers (and the plan schema reflects that).
- Ship an in-process core MCP server with the `none` tool. Move the current native `none` action onto that server. Tickets 028 and 033 add `documents.search` and `capture.schedule` to the same server.
- `Fake` for evals: an in-process MCP server built from fixture tool results.
- Test with a small in-repo MCP test server. After this ticket, production agent tools are reached only through the adapter. The toy integration may stay a native `ActionProvider` in tests.

## Out of scope

The always-on JavaScript MCP server (055). Vikunja and Google Calendar allow-lists (022, 023). Memory, notes, web and email MCP servers (026, 030, 031, 036). Exposing Donna's captures and actions as an MCP server for other agents.

## Acceptance criteria

- [ ] Tests against the test server: allow-listed tools registered with the right names and schemas, others ignored; calling an impure action executes the tool; a pure action returns a result for the next model call; pure and impure output carry the configured trust.
- [ ] An injected argument is absent from the model-facing schema and present on the tool call.
- [ ] Undo restores a snapshot for a configured update and deletes a created record; an action with no undo config is stored as not undoable.
- [ ] `none` is served by the core MCP server and still appears in the plan schema.
- [ ] A name clash with a built-in type fails startup clearly.
- [ ] A down server marks its types disabled and `/health` or `GET /integrations` reports it.

## Notes

- The model never talks MCP. Go lists tools at startup, and pure passes and approved impure actions call those tools. Plan-then-execute, approval rules and the action log stay as they are.
- Register each server from `main.go` through `integrations.Registry`. Decode `integrations.<name>` with `integrations.Decode`. Store tokens with `integrations.Credentials`.
- First-party servers other than `js` use the `in-process` transport. Ticket 055 registers `js` over stdio.
- Native Go remains for capture sources, indexing, vault access, the Memory screen, sync and OAuth.
