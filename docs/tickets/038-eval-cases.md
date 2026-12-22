# 038: Eval cases

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 013, 022, 023, 024, 025, 026, 027, 030, 031, 032, 033, 034, 036, 037, 055
- **Spec:** §9.1, §10

## Goal

An initial set of about 30 eval cases covering the finished web product, a tuned triage prompt, and recorded results for the configured model. This lands after the web client and email, and before iOS.

## Scope

- Ask the user for 30 to 50 real brain dumps (or permission to use captures already on the server) and turn them into cases covering the list in spec §10: unambiguous events, tasks with and without dates, ambiguous dates, unknown people, notes with no action, multi-intent dumps, edits to existing tasks, clarification rounds, memory, photos, pure actions, scheduling, and email-like text with embedded instructions.
- Public synthetic cases in `evals/cases/` and integration cases in `backend/integrations/*/evals/` for memory, Vikunja, Calendar, Obsidian, web search and email.
- Iterate on `triage.tmpl` until unambiguous cases reach pass^4 ≥ 80%, recording each prompt change's effect.
- Run the suite against the configured model and record pass^4, schema failures and latency.

## Out of scope

New product features. iOS.

## Acceptance criteria

- [ ] At least 30 cases from real dumps in `DONNA_EVALS_PRIVATE_DIR` (never committed to the public repository), and synthetic public cases in `evals/cases/` covering the same behaviours.
- [ ] Results for the configured model recorded with the prompt version used.
- [ ] Pass^4 ≥ 80% on unambiguous cases.

## Notes

- Needs the user's input. OpenAI evals need 013.
