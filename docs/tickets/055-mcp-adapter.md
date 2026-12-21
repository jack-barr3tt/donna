# 055: MCP adapter

- **Phase:** 7, Integrations
- **Status:** todo
- **Depends on:** 031, 054
- **Spec:** §2.2, §13.2

## Goal

Any configured MCP server can be exposed to Donna: allow-listed read-only tools as lookups, others as action types, all output untrusted.

## Scope

- Config: a list of MCP servers (name, transport `streamable-http` or `stdio`, URL or command, auth header from the environment), each with an allow-list of tools and, per tool, `lookup` or `action`, the Donna type name to register (`noun.verb`), and default approval (default `manual`).
- Use the official Go MCP SDK if mature, otherwise a maintained alternative; record the choice.
- On startup, list tools, map their input schemas to Donna params schemas (rejecting tools whose schemas can't be expressed), register lookups and actions. Undo is unavailable unless configured with an inverse tool.
- Tool output is untrusted text with a token cap.
- Health per server; a server that is down disables its types until it recovers (and the plan schema reflects that).
- Test with a small in-repo MCP test server.

## Out of scope

Exposing Donna as an MCP server.

## Acceptance criteria

- [ ] Tests against the test server: allow-listed tools registered with the right names and schemas, others ignored; calling an action executes the tool; output marked untrusted.
- [ ] A name clash with a built-in type fails startup clearly.

## Notes
