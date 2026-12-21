# 015: Prompt templates

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 001, 012
- **Spec:** §8.11, §8.12

## Goal

The prompt template system triage uses: embedded files, typed rendering, and a content-hash version.

## Scope

- `backend/triage/prompts/`: `*.tmpl` files embedded with `go:embed`, rendered with `text/template` using typed data structs, partials via `{{template}}`, `missingkey=error`. `Render(name, data) (text, version)` where version is the SHA-256 of the template sources (not the rendered output).
- Initial templates: `triage.tmpl` skeleton with sections for role, schema, lookup and action docs (filled from the registry by 016), date rules, clarification rules, trust rules, and `_dates.tmpl`; `repair.tmpl`. Content can be refined in later tickets, but the structure follows §8.11.
- Golden-file tests for rendered prompts (update with a `-update` flag).

## Out of scope

Calling the model, plan validation (016), date computation (017).

## Acceptance criteria

- [ ] Changing a template changes its version; changing only data does not.
- [ ] A template referencing a missing field fails in tests.

## Notes
