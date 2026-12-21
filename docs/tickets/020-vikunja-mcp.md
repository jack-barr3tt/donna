# 020: Vikunja via MCP

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 019
- **Spec:** §8.5.2, §8.4, §11

## Goal

Donna can search and change Vikunja tasks, projects, labels and comments through Vikunja's MCP server, with the same action names, approvals and undo as any other integration.

## Scope

- Config `integrations.vikunja`: enabled, MCP URL (Vikunja 2.7 or later, `/api/v2/mcp`), token from the environment or `integration_credentials`. Trust `trusted`. Donna does not deploy Vikunja.
- Allow-list and map Vikunja MCP tools onto Donna types: `tasks.search` from `tasks_list` / `tasks_read`; `task.create`, `task.update`, `task.complete`, `task.delete`, `task.comment`, `project.create`, `project.update`, `label.create` from the matching write tools. Ignore tools Donna does not need (teams, time entries, buckets, and the rest of the catalog).
- Context: project list and open tasks related to the capture, from the read tools, within a token budget. Ask read tools for a short field list when the server supports it, so context stays small.
- Undo from 019: snapshot with `tasks_read` / `projects_read` before update or delete; inverse tools for create and comment.
- Date fields marked `format: date` or `date-time` so the core date-table check still applies.
- `parent` on `project.create` and `task.create` accepts an ID or `@a1`.
- Eval fixtures and cases in the MCP fake: create with and without due date, "dentist moved to Thursday" update, complete, unknown project, create a project and a task in it, archive a project.

## Out of scope

A Vikunja REST client. Anything outside Vikunja.

## Acceptance criteria

- [ ] Startup registers only the allow-listed Vikunja types; a missing required tool fails clearly.
- [ ] Tests against the MCP fake: each mapped action executes and undoes; `@a1` from a new project into a new task resolves.
- [ ] Eval cases parse (runnable once 022 exists).
- [ ] The user has pointed Donna at their Vikunja MCP URL, or this is listed as a pending manual step.

## Notes

- Vikunja MCP is available from 2.7.0. Use an MCP token with the permissions Donna needs, not a broader account token.
