# 016: Date table and prompt templates

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 001, 012
- **Spec:** §8.2, §8.11, §8.12

## Goal

Two pure, well-tested building blocks for triage: the date table the model picks dates from, and the prompt template system.

## Scope

- `backend/triage/dates/`: given `captured_at` and an IANA zone, produce the table in spec §8.2 (today, tomorrow, this week, following week, each weekday's next occurrence) as both text for the prompt and a lookup structure for validation: is a date or datetime within range, does a string contain an explicit date. Also ISO 8601 duration parsing (`P2D`, `PT4H`) resolved to an absolute time in the zone.
- `backend/triage/prompts/`: `*.tmpl` files embedded with `go:embed`, rendered with `text/template` using typed data structs, partials via `{{template}}`, `missingkey=error`. `Render(name, data) (text, version)` where version is the SHA-256 of the template sources (not the rendered output).
- Initial templates: `triage.tmpl` skeleton with sections for role, schema, lookup and action docs (filled from the registry by 017), date rules, clarification rules, trust rules, and `_dates.tmpl`; `repair.tmpl`. Content can be refined in later tickets, but the structure follows §8.11.
- Golden-file tests for rendered prompts (update with a `-update` flag).

## Out of scope

Calling the model, plan validation (017).

## Acceptance criteria

- [ ] Date table tests across a DST change, a year boundary, captures late on Sunday, and different zones.
- [ ] "Next Saturday" ambiguity is representable: the table exposes both this week's and next week's Saturday.
- [ ] Changing a template changes its version; changing only data does not.
- [ ] A template referencing a missing field fails in tests.

## Notes
