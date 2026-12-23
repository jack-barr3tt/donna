# 038: Eval cases

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 013, 024, 025, 026, 028, 034, 037
- **Spec:** §9.1, §10

## Goal

About 30 cases covering the finished web product, a tuned prompt, and recorded results for the configured model.

## Scope

- Ask the user for 30 to 50 real brain dumps, or permission to use captures already on the server, and turn them into private cases covering the list in §10.
- Synthetic public cases in `evals/cases/` for the same behaviours.
- Tune `agent.tmpl` until unambiguous cases reach pass^4 of at least 80%, recording each change's effect.

## Out of scope

New product features. iOS.

## Acceptance criteria

- [ ] At least 30 private cases, never committed, and public cases covering the same behaviours.
- [ ] Results recorded with the model and prompt version.
- [ ] Pass^4 of at least 80% on unambiguous cases.

## Notes

- Needs the user's input.
