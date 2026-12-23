# 034: Known MCP templates

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 025
- **Spec:** §8.4, §8.5.3, §8.5.4

## Goal

The setup wizard can fill suggested values for a few known MCP servers. The user can still change every field.

## Scope

- Template data only: URL, auth, trust, `note` and suggested classification. No Vikunja- or Calendar-specific Go or TypeScript.
- Vikunja template matching §8.5.3: URL hint `/api/v2/mcp`, bearer auth, trusted; read tools for tasks and projects as pure; write tools for tasks, comments, projects and labels as impure and `manual`. Leave out teams, time entries, buckets and the rest. A `note` that makes the agent use those tools well (default project, date format, asking for few fields).
- Google Calendar template matching §8.5.4: URL `https://calendarmcp.googleapis.com/mcp/v1`, OAuth, trusted; event reads as pure; create, update and delete as impure and `manual`. A `note` giving the calendar ID, time zone handling, and whether all-day end dates are exclusive.
- The wizard offers a matching template when the URL is recognised, and lets the user pick one. Changing a suggested classification sticks after save.
- Document creating the Google OAuth client for Calendar MCP in `deploy/README.md`.

## Out of scope

Connecting a real Vikunja or Calendar as a product requirement. A Vikunja or Calendar REST client. Other Google services. Gmail API intake (036).

## Acceptance criteria

- [ ] Choosing the Vikunja or Calendar template fills the suggested fields, and changing a classification sticks after save.
- [ ] A template never adds service-specific Go or TypeScript beyond the template data.
- [ ] With Calendar connected, the weekend-visit example from spec §10 leads to a plan after at most one answer, or is listed as pending with the user's steps.

## Notes

- Use a Vikunja MCP token with only the permissions Donna needs. Enter it in the wizard.
- Google Calendar MCP needs a pre-registered OAuth client with Google's AI-agent setting. That is still MCP OAuth, not a separate Google auth type.
