# 022: Eval cases

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 013, 018, 020, 021
- **Spec:** §9.1, §10

## Goal

An initial set of about 30 eval cases from real brain dumps, a tuned triage prompt, and recorded results for the OpenAI model used for early testing.

## Scope

- Ask the user for 30 to 50 real brain dumps (or permission to use captures already on the server) and turn them into cases covering the list in spec §10 that phase 2 supports: unambiguous events, tasks with and without dates, ambiguous dates, unknown people, notes with no action, multi-intent dumps, edits to existing tasks, and email-like text with embedded instructions. Cases needing later features (clarification rounds, memory, photos, lookups, scheduling) are added by those tickets.
- Iterate on `triage.tmpl` until unambiguous cases reach pass^4 ≥ 80%, recording each prompt change's effect.
- Run the suite against the configured OpenAI model and record pass^4, schema failures and latency.

## Out of scope

Features from later phases. Local model comparison (Bonsai 27B against Gemma 4 12B) waits for the inference server in 039.

## Acceptance criteria

- [ ] At least 30 cases from real dumps in `DONNA_EVALS_PRIVATE_DIR` (never committed to the public repository), and synthetic public cases in `evals/cases/` covering the same behaviours.
- [ ] Results for the configured OpenAI model recorded with the prompt version used.
- [ ] Phase 2 exit criterion checked: pass^4 ≥ 80% on unambiguous cases, and real captures produce approvable plans (ask the user to confirm the latter).

## Notes

- Needs the user's input. OpenAI evals need 013. Local model comparison needs the inference server from 039.
