# 032: Lookup passes

- **Phase:** 4, Notes, images and lookups
- **Status:** todo
- **Depends on:** 016, 017
- **Spec:** §8.1 (step 2), §8.3, §8.4 (`LookupProvider`), §11

## Goal

Before planning, the model can request any enabled read-only lookup, not only `js.run`, and the results are added to its context.

## Scope

- Extend the pure-pass loop from 017 so every enabled lookup type can run. The plan schema's `lookups` list is a `oneOf` over those types.
- Include lookups in the thread for later rounds (025's thread function).
- Mark the run as tainted when any untrusted lookup result was used, and feed that into 027's demotion (if 027 is not done, add the hook and note it there).
- Wire up `memory.search` (029) as the first real lookup if available; otherwise test with the toy integration.
- Display: lookups shown in capture detail generically (type, query summary, result count).
- Eval runner: canned `lookups` fixtures for any type.

## Out of scope

Specific lookup providers (033, 035, 036). The pass loop and `js.run` (017).

## Acceptance criteria

- [ ] Tests with the scripted fake: one lookup pass then a plan; the pass limit forces a plan; per-pass limit enforced; a failing lookup becomes an error result, not a failed run.
- [ ] Untrusted lookup results demote `auto` actions to `manual`.
- [ ] Passes are stored and visible via `GET /captures/{id}`.

## Notes

- Ticket 017 already runs `js.run` through the pure-pass loop. This ticket opens that loop to the other lookup types.
