# 025: Vikunja

- **Phase:** 2, Agent loop and first tools
- **Status:** todo
- **Depends on:** 023
- **Spec:** §8.5.3, §8.4

## Goal

Donna can look up and change Vikunja tasks through Vikunja's own MCP server, using configuration only.

## Scope

- Work out the allow-list against a real Vikunja 2.7 or later: read tools for tasks and projects as pure; write tools for tasks, comments, projects and labels as impure and `manual`. Leave out teams, time entries, buckets and the rest.
- Write the server `note` that makes the agent use those tools well (default project, date format, asking for few fields).
- Put the working entry in `config.example.yaml`.
- If Go code turns out to be needed, fix it generically in `backend/tools/`.
- Follow `docs/tools.md`. If the guide is wrong, incomplete or unclear for this server, update it in the same change.

## Out of scope

A Vikunja REST client.

## Acceptance criteria

- [ ] No Vikunja-specific Go or TypeScript is added.
- [ ] Creating, updating, completing and commenting on a task each work from a real capture, or are listed as pending with the user's steps.
- [ ] Creating a project and then a task in it completes over two rounds.
- [ ] The work follows `docs/tools.md`, and the guide is updated if it was wrong or unclear.

## Notes

- Use an MCP token with only the permissions Donna needs.
