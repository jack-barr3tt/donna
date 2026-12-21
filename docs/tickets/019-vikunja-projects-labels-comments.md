# 019: Vikunja: projects, labels and comments

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 018
- **Spec:** §8.5.1

## Goal

Complete Donna's control of Vikunja with the remaining action types.

## Scope

- Actions `task.comment`, `project.create`, `project.update` (including `archived`), `label.create`, with schemas, validation, execution, undo per §8.5.1 ("delete if still empty", "delete if unused"), refresh and display.
- `parent` on `project.create` accepts a project ID or `@a1`, so a plan can create a project and a task in it.
- Extend the fake and add eval cases (create a project and a task in it; archive a project).

## Out of scope

Anything outside Vikunja.

## Acceptance criteria

- [ ] Unit tests for each new action, including undo refusing when the project has gained tasks or the label is in use.
- [ ] A plan creating a project then a task with `project: "@a1"` executes correctly (test via 017's executor with the fake, or noted for later if 017 is not done).

## Notes
