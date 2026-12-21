# 023: Eval cases and model comparison

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 014, 019, 021, 022, 013
- **Spec:** §9.1, §10

## Goal

An initial set of about 30 eval cases from real brain dumps, a tuned triage prompt, and a recorded decision between Bonsai 27B and Gemma 4 12B.

## Scope

- Ask the user for 30 to 50 real brain dumps (or permission to use captures already on the server) and turn them into cases covering the list in spec §10 that phase 2 supports: unambiguous events, tasks with and without dates, ambiguous dates, unknown people, notes with no action, multi-intent dumps, edits to existing tasks, and email-like text with embedded instructions. Cases needing later features (clarification rounds, memory, photos, lookups, scheduling) are added by those tickets.
- Iterate on `triage.tmpl` until unambiguous cases reach pass^4 ≥ 80%, recording each prompt change's effect.
- Run the suite against the configured OpenAI model first if that is what the user is using for early testing, then on both local models (and the PrismML `PTQ1_0` build if time allows), compare pass^4, schema failures and latency.
- Write `docs/evals/model-comparison.md` with results and the decision; update spec §9.1 and `config.example.yaml` if the decision changes the default.

## Out of scope

Features from later phases.

## Acceptance criteria

- [ ] At least 30 cases from real dumps in `DONNA_EVALS_PRIVATE_DIR` (never committed to the public repository), and synthetic public cases in `evals/cases/` covering the same behaviours.
- [ ] Results for both models recorded with the prompt version used.
- [ ] Phase 2 exit criterion checked: pass^4 ≥ 80% on unambiguous cases, and real captures produce approvable plans (ask the user to confirm the latter).

## Notes

- Needs the user's input. OpenAI evals need 013. Local model comparison needs the inference server from 014.
