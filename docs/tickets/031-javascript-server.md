# 031: JavaScript server

- **Phase:** 5, JavaScript, images, file arguments, approval rules and follow-ups
- **Status:** todo
- **Depends on:** 022
- **Spec:** §8.5.1, §8.11 (Dates), §11

## Goal

The agent can run sandboxed JavaScript, mainly to work out dates.

## Scope

- `backend/servers/js/`: an MCP server with one pure tool, `run` (`script`), started by the Donna binary as a stdio child. Always on, trusted.
- A date library with time zone support. No network, filesystem, credentials, environment or host APIs. Time, memory and output limits.
- Restart the child if it dies.
- Date rules in the prompt: compute relative dates with `run`, using the capture clock; ask when a phrase is ambiguous.

## Out of scope

Other languages.

## Acceptance criteria

- [ ] A script returns the date of "next Friday" from a given time and zone, correctly across a clock change.
- [ ] The sandbox cannot reach the network, filesystem or environment; an endless loop and a memory hog are stopped.
- [ ] A script error is returned as a result the agent can act on.
- [ ] A real capture with a relative date produces the right date with the configured model (manual check, recorded in Notes).

## Notes
