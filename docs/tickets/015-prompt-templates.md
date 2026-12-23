# 015: Prompt templates

- **Phase:** 2, Triage v1
- **Status:** done
- **Depends on:** 001, 012
- **Spec:** §8.11, §8.12

## Goal

The prompt template system triage uses: embedded files, typed rendering, and a content-hash version.

## Scope

- `backend/triage/prompts/`: `*.tmpl` files embedded with `go:embed`, rendered with `text/template` using typed data structs, partials via `{{template}}`, `missingkey=error`. `Render(name, data) (text, version)` where version is the SHA-256 of the template sources (not the rendered output).
- Initial templates: `triage.tmpl` skeleton with sections for role, schema, lookup and action docs (filled from the registry by 016), clarification rules and trust rules; `repair.tmpl`. Content can be refined in later tickets, but the structure follows §8.11. Date rules wait for 031.
- Golden-file tests for rendered prompts (update with a `-update` flag).

## Out of scope

Calling the model, plan validation (016), date computation (031).

## Acceptance criteria

- [x] Changing a template changes its version; changing only data does not.
- [x] A template referencing a missing field fails in tests.

## Notes

- `prompts.Render(name, data)` returns the rendered text and a SHA-256 of the template plus any partials it includes. Golden files live in `backend/triage/prompts/testdata/`; rewrite them with `go test ./triage/prompts/ -update`.
- Ticket 016 fills `prompts.TriageData` (`Schema`, `Lookups`, `Actions`) from the registry. The capture clock is added in 019, which also replaces the Lookups prompt section with pure actions. Date rules are added in 031.
