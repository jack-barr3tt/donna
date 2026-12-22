# 022: Vikunja via MCP

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 020, 021
- **Spec:** §8.5.3, §8.4, §11

## Goal

Donna can search and change Vikunja tasks, projects, labels and comments through Vikunja's MCP server, with the same action names, approvals and undo as any other integration.

## Scope

- Follow `docs/integrations.md`. If a step is wrong or missing, update the guide in this ticket.
- Config `integrations.vikunja`: enabled, MCP URL (Vikunja 2.7 or later, `/api/v2/mcp`), token from the environment or `integration_credentials`. Trust `trusted`. Donna does not deploy Vikunja.
- Allow-list and map Vikunja MCP tools onto Donna types: pure actions `tasks.search` from `tasks_list` / `tasks_read` and `projects.list` from the projects read tool; impure actions `task.create`, `task.update`, `task.complete`, `task.delete`, `task.comment`, `project.create`, `project.update`, `label.create` from the matching write tools. Ignore tools Donna does not need (teams, time entries, buckets, and the rest of the catalog). Ask read tools for a short field list when the server supports it, so results stay small.
- Undo from 020: snapshot with `tasks_read` / `projects_read` before update or delete; inverse tools for create and comment.
- Date fields marked `format: date` or `date-time` so the core date-table check still applies.
- `parent` on `project.create` and `task.create` accepts an ID or `@a1`.
- `Fake` from `fixtures.vikunja` for unit tests.

## Out of scope

A Vikunja REST client. Anything outside Vikunja.

## Acceptance criteria

- [ ] Startup registers only the allow-listed Vikunja types; a missing required tool fails clearly.
- [ ] Tests against the MCP fake: each mapped action executes and undoes; `@a1` from a new project into a new task resolves.
- [ ] The user has pointed Donna at their Vikunja MCP URL, or this is listed as a pending manual step.
- [ ] `docs/integrations.md` matches this integration, including any corrections found while building it.

## Notes

- Vikunja MCP is available from 2.7.0. Use an MCP token with the permissions Donna needs, not a broader account token.
- Due dates already present in the capture can be planned without `js.run`. Ticket 055 adds reliable computation for relative dates.
