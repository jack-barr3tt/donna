# 055: Integration authoring guide and scaffold

- **Phase:** 7, Integrations
- **Status:** todo
- **Depends on:** 019, 020, 021
- **Spec:** §8.4, §8.4.1

## Goal

Adding an integration is a documented, mostly mechanical task for an agent.

## Scope

- `docs/integrations.md`: the roles and interfaces, naming (`noun.verb` capabilities, replacing an integration by reusing names), trust levels, token budgets, `display`, undo and `Refresh` expectations, own Postgres schema, credentials, config section, fakes and eval cases, checklist for adding and for removing. Prefer configuring an MCP server through the adapter from 018 when that server covers the queries and writes Donna needs; write a native package only when it does not. Examples drawn from Vikunja and Google Calendar (MCP) and Obsidian (native).
- `go run ./cmd/newintegration <name>`: scaffolds `backend/integrations/<name>/` with stub roles, config struct, fake, an eval case, an optional `schema.sql` (and a matching goose migration when that file is present), and prints the line to add to `main.go`.
- Review the existing integrations against the guide and fix any drift (or file tickets for it).

## Out of scope

New integrations.

## Acceptance criteria

- [ ] A scaffolded integration compiles, registers, passes its generated test and its eval case loads.
- [ ] The guide is linked from AGENTS.md.

## Notes
