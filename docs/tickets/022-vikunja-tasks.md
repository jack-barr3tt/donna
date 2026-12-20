# 022: Vikunja: tasks

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 018
- **Spec:** §8.5.1, §8.4

## Goal

The Vikunja integration's context, lookup and task actions, with a fake for evals.

## Scope

- `backend/integrations/vikunja/`: client for the Vikunja API v2 (generate from Vikunja's OpenAPI document if usable, otherwise a small hand-written client covering what is needed), config section `integrations.vikunja` (base URL; token from the environment or `integration_credentials`).
- Context provider: project list, open tasks related to the capture (top 20 by text match), within a token budget.
- Lookup `tasks.search` (`query`, `project?`, `include_done?`).
- Actions `task.create`, `task.update`, `task.complete`, `task.delete` with params schemas (`format: date` on due dates), `Validate` (project names matched case-insensitively, task IDs exist), `Execute` (created tasks get the `donna` label and a link to the action in the description), `Undo` per the table in §8.5.1 (`task.delete` stores a full copy to recreate), `Refresh` and `Display` (link to the task in Vikunja's web UI).
- `Fake` built from `fixtures.vikunja` (`projects`, `tasks`), recording calls.
- Eval cases in `backend/integrations/vikunja/evals/` (a handful: create with and without due date, "dentist moved to Thursday" update, complete, unknown project).

## Out of scope

Projects, labels and comments (023).

## Acceptance criteria

- [ ] Unit tests for each action's validate, execute and undo against an `httptest` Vikunja emulation.
- [ ] Optional integration test against a real Vikunja container (testcontainers), skipped without Docker.
- [ ] The fake loads the fixture format and the eval cases parse (runnable once 025 exists).

## Notes

- Donna does not deploy Vikunja. The user hosts it and sets `integrations.vikunja.base_url` plus a dedicated Donna user's API token.
