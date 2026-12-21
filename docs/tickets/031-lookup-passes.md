# 031: Lookup passes

- **Phase:** 4, Notes, images and lookups
- **Status:** todo
- **Depends on:** 016
- **Spec:** §8.1 (step 2), §8.3, §8.4 (`LookupProvider`), §11

## Goal

Before planning, the model can request a bounded number of read-only lookups, whose results are added to its context.

## Scope

- Plan schema gains `lookups` (a `oneOf` over enabled lookup types); a response with lookups is a lookup pass (actions and clarifications in it are ignored).
- Pipeline: validate lookups against their schemas, run them concurrently with timeouts and token budgets, append results (with trust labels; errors as results) and call the model again; at most `triage.max_lookup_passes` passes of `triage.max_lookups_per_pass`; the final pass's schema has no `lookups`.
- Persist each pass in `triage_runs.passes`; include lookups in the thread for later rounds (024's thread function).
- Mark the run as tainted when any untrusted lookup result was used, and feed that into 026's demotion (if 026 is not done, add the hook and note it there).
- Wire up `memory.search` (028) as the first real lookup if available; otherwise test with the toy integration.
- Display: lookups shown in capture detail generically (type, query summary, result count).
- Eval runner: canned `lookups` fixtures for any type.

## Out of scope

Specific lookup providers (032, 034, 035).

## Acceptance criteria

- [ ] Tests with the scripted fake: one lookup pass then a plan; the pass limit forces a plan; per-pass limit enforced; a failing lookup becomes an error result, not a failed run.
- [ ] Untrusted lookup results demote `auto` actions to `manual`.
- [ ] Passes are stored and visible via `GET /captures/{id}`.

## Notes
