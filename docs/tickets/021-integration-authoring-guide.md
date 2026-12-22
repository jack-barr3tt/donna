# 021: Integration authoring guide and scaffold

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 014, 019, 020
- **Spec:** §8.4, §8.4.1, §8.5

## Goal

Adding an integration is a documented, mostly mechanical task for an agent. The guide exists before any third-party integration is built.

## Scope

- `docs/integrations.md`: the roles and interfaces, naming (`noun.verb` capabilities, replacing an integration by reusing names), pure and impure actions, trust levels, token budgets, `display`, undo and `Refresh` expectations, own Postgres schema, credentials, config section, fakes, checklist for adding and for removing. The model reads integration data only through pure actions. Prefer configuring an MCP server through the adapter from 020 when that server covers the queries and writes Donna needs; write a native package only when it does not. Examples drawn from the toy integration, `js` and the MCP adapter. Later integration tickets add their own examples when they land.
- `go run ./cmd/newintegration <name>`: scaffolds `backend/integrations/<name>/` with stub roles, config struct, fake, an optional `schema.sql` (and a matching goose migration when that file is present), and prints the line to add to `main.go`.
- Link the guide from AGENTS.md. Later integration tickets follow it and update it when they find a mistake.

## Out of scope

New integrations. Eval cases (038).

## Acceptance criteria

- [ ] A scaffolded integration compiles, registers and passes its generated test.
- [ ] The guide is linked from AGENTS.md.

## Notes

- Third-party integration tickets start after this one. Each of those tickets follows `docs/integrations.md` and updates the guide if a step is wrong or missing.
