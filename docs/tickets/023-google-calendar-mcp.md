# 023: Google Calendar via MCP

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 020, 021
- **Spec:** §8.5.4, §7 (Google OAuth), §11

## Goal

Donna can list and change events on the configured Google Calendar through Google's Calendar MCP server, with OAuth, approvals and undo.

## Scope

- Follow `docs/integrations.md`. If a step is wrong or missing, update the guide in this ticket.
- OAuth: `GET /integrations/google/start` and `/callback` (state parameter, offline access, the Calendar scopes the MCP server needs), tokens stored via `integration_credentials`, automatic refresh. The client ID and secret come from the environment. Document creating the Google Cloud OAuth client, including the MCP / AI-agent client setting, in `deploy/README.md`.
- Config `integrations.gcal`: enabled, MCP URL `https://calendarmcp.googleapis.com/mcp/v1`, `calendar_id` (default `primary`). Trust `trusted`. The adapter injects `calendar_id` into tool calls; the model never picks a calendar.
- Allow-list and map: pure action `events.list` from `list_events` / `search_events`; impure actions `event.create`, `event.update`, `event.delete` from the matching write tools. `get_event` is the read tool for undo snapshots and `Refresh`.
- Date fields marked `format: date` or `date-time`. All-day end dates stay inclusive in Donna's params.
- `Fake` from `fixtures.gcal` for unit tests.

## Out of scope

A Google Calendar REST client. Other Google services.

## Acceptance criteria

- [ ] OAuth flow tested with a fake token endpoint; refresh on expiry tested.
- [ ] Tests against the MCP fake: each mapped action executes and undoes; `calendar_id` is injected and is not a plan param.
- [ ] The user has connected their account on the deployed instance, or this is listed as a pending manual step.
- [ ] `docs/integrations.md` matches this integration, including any corrections found while building it.

## Notes

- Event times already present in the capture can be planned without `js.run`. Ticket 055 adds reliable computation for relative dates.
