# 024: Clarification rounds

- **Phase:** 3, Clarifications, memory and approval rules
- **Status:** todo
- **Depends on:** 016
- **Spec:** §8.3, §8.10, §5.1 (`clarifications`, `clarification_answers`), §5.2

## Goal

Plans can ask questions; answers (structured or free text, offline, possibly over several rounds) resume triage with the whole thread.

## Scope

- Tables `clarifications` and `clarification_answers` per §5.1, registered for pull.
- A plan with clarifications stores them as a round (the run), sets the capture `clarifying`, and stores its planned actions as `proposed` but non-executable (shown as "Donna plans to…"; superseded when the next run's plan arrives).
- Op `clarification.answer` (option IDs, value, text or `skipped`); first answer wins; when every question in the round is answered or skipped, enqueue a run with trigger `answer` and `round + 1`.
- Synthetic `free_text` clarification for "anything else?" per round and for requeue notes; migrate any notes stored in `metadata.notes[]` by 003.
- Thread assembly for answer runs: capture, then each earlier round's interpretation, lookups (once 031 exists), planned actions with current statuses, questions, answers and rejection reasons, in order. Make it a function other run triggers reuse (026, 037).
- Limits: `triage.max_questions_per_round` and `triage.max_rounds` in the plan schema and validator; in the final round clarifications are removed from the schema; exceeding still fails with "too many rounds".
- Prompt updates for clarification rules (§8.11), free text always available, and option `url`s.
- Eval runner support for `rounds` with scripted answers, and eval cases: the weekend-visit example, a misread corrected by free text, a two-round case.

## Out of scope

Web UI (025). iOS UI (046) starts after the web client is complete and 039 is done. Rejection-triggered runs (026).

## Acceptance criteria

- [ ] Tests: a two-round flow with the scripted chat fake carries round 1's questions and answers into round 2's prompt.
- [ ] Answering with text only is valid for every `kind`; an empty answer without `skipped` is rejected.
- [ ] At `max_rounds` the schema has no clarifications; config changes to the limits take effect.
- [ ] Concurrent answers from two devices: the first received wins.

## Notes

- Ticket 003 stores `capture.requeue` notes in `captures.metadata.notes[]` because `clarifications` does not exist yet. This ticket must migrate those notes onto synthetic `free_text` clarifications and stop writing `metadata.notes[]`.
