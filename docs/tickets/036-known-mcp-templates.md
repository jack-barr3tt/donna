# 036: Known MCP templates

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 027
- **Spec:** §8.4, §8.5.3, §8.5.4, §8.5.5, §8.5.6

## Goal

The setup wizard can fill suggested values for a few known MCP servers. The user can still change every field.

## Scope

- Template data only: URL, auth, trust, `note` and suggested classification. No Vikunja-, Calendar-, notes- or web-specific Go or TypeScript.
- Vikunja template matching §8.5.3: URL hint `/api/v2/mcp`, bearer auth, trusted; read tools for tasks and projects as pure; write tools for tasks, comments, projects and labels as impure and `manual`. Leave out teams, time entries, buckets and the rest. A `note` that makes the agent use those tools well (default project, date format, asking for few fields).
- Google Calendar template matching §8.5.4: URL `https://calendarmcp.googleapis.com/mcp/v1`, OAuth, trusted; event reads as pure; create, update and delete as impure and `manual`. A `note` giving the calendar ID, time zone handling, and whether all-day end dates are exclusive.
- Notes template matching §8.5.5: URL hint for the user's notes MCP server, bearer auth, trusted; list, read and search as pure; create, edit, delete and binary write as impure and `manual`. A `note` that notes are the user's noted content, not Memory, and that a capture image is handed through a file argument.
- Web template matching §8.5.6: URL hint for the user's web MCP server, untrusted; search as pure; fetch as impure and `manual`. A `note` that results are untrusted data.
- The wizard offers a matching template when the URL is recognised, and lets the user pick one. Changing a suggested classification sticks after save.
- Document creating the Google OAuth client for Calendar MCP in `deploy/README.md`.

## Out of scope

Connecting a real Vikunja, Calendar, notes or web server as a product requirement. A Vikunja, Calendar, notes or web REST client. Other Google services. Shipping a notes or web MCP server.

## Acceptance criteria

- [ ] Choosing the Vikunja, Calendar, notes or web template fills the suggested fields, and changing a classification sticks after save.
- [ ] A template never adds service-specific Go or TypeScript beyond the template data.
- [ ] With Calendar connected, the weekend-visit example from spec §10 leads to a plan after at most one answer, or is listed as pending with the user's steps.

## Notes

- Use a Vikunja MCP token with only the permissions Donna needs. Enter it in the wizard.
- Google Calendar MCP needs a pre-registered OAuth client with Google's AI-agent setting. That is still MCP OAuth, not a separate Google auth type.
