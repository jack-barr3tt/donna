# 021: Google Calendar

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 015
- **Spec:** §8.5.2, §7 (Google OAuth), §11

## Goal

The Google Calendar integration: OAuth connection, context, lookup and event actions, with a fake.

## Scope

- OAuth: `GET /integrations/google/start` and `/callback` (state parameter, offline access, calendar scope only), tokens stored via `integration_credentials`, automatic refresh. The client ID and secret come from the environment. Document creating the Google Cloud OAuth client in `deploy/README.md`.
- Config `integrations.gcal.calendar_id` (default `primary`); the model never picks a calendar.
- Context provider: all-day and multi-hour events in the next 60 days that could relate to the capture (date range from the date table), compact text.
- Lookup `events.list` (`from`, `to`, `query?`).
- Actions `event.create`, `event.update`, `event.delete` with schemas (dates as `format: date` or `date-time`, `end` not before `start` in `Validate`), `extendedProperties.private.donnaActionId` on created events, undo per §8.5.2, refresh and display (link to the event).
- `Fake` from `fixtures.gcal` (`events`) and eval cases (all-day weekend, timed appointment, moving an existing event).

## Out of scope

Other Google services.

## Acceptance criteria

- [ ] OAuth flow tested with a fake token endpoint; refresh on expiry tested.
- [ ] Unit tests for each action against a stubbed Calendar API, including all-day end-date handling (Google's exclusive end date must not leak into Donna's params).
- [ ] The user has connected their account on the deployed instance, or this is listed as a pending manual step.

## Notes
