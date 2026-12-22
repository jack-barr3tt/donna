# 024: Clarifications

- **Phase:** 3, Clarifications, memory and approval rules
- **Status:** todo
- **Depends on:** 016, 017, 019
- **Spec:** §8.3, §8.10, §5.1 (`clarifications`, `clarification_answers`), §5.2, §12.1

## Goal

Plans can ask questions; answers (structured or free text, possibly over several rounds) resume triage with the whole thread. The questions can be answered in the browser, with free text always available.

## Scope

- Tables `clarifications` and `clarification_answers` per §5.1, registered for pull.
- A plan with clarifications stores them as a round (the run), sets the capture `clarifying`, and stores its planned actions as `proposed` but non-executable (shown as "Donna plans to…"; superseded when the next run's plan arrives).
- Op `clarification.answer` (option IDs, value, text or `skipped`); first answer wins; when every question in the round is answered or skipped, enqueue a run with trigger `answer` and `round + 1`.
- Synthetic `free_text` clarification for "anything else?" per round and for requeue notes; migrate any notes stored in `metadata.notes[]` by 003.
- Thread assembly for answer runs: capture, then each earlier round's interpretation, pure actions, planned actions with current statuses, questions, answers and rejection reasons, in order. Make it a function other run triggers reuse (025, 033).
- Limits: `triage.max_questions_per_round` and `triage.max_rounds` in the plan schema and validator; in the final round clarifications are removed from the schema; exceeding still fails with "too many rounds".
- Prompt updates for clarification rules (§8.11), free text always available, and option `url`s.
- Web clarification thread: earlier rounds with their answers, then the open round. Each question shows controls for its kind plus a text field; option links open in a new tab. "Anything else?" and "Continue" (skips unanswered questions after confirmation). Planned actions shown as "Donna plans to…".
- Inbox "needs answer" links to that thread.

## Out of scope

iOS UI (047) starts after the web client is complete and 040 is done. Rejection-triggered runs (025).

## Acceptance criteria

- [ ] Tests: a two-round flow with the scripted chat fake carries round 1's questions and answers into round 2's prompt.
- [ ] Answering with text only is valid for every `kind`; an empty answer without `skipped` is rejected.
- [ ] At `max_rounds` the schema has no clarifications; config changes to the limits take effect.
- [ ] Concurrent answers from two devices: the first received wins.
- [ ] Text-only answers work for every question kind in the web UI.
- [ ] A round answered on another device shows the winning answers after refresh.
- [ ] The weekend-visit example can be answered in the web UI and the capture moves on.

## Notes

- Ticket 003 stores `capture.requeue` notes in `captures.metadata.notes[]` because `clarifications` does not exist yet. This ticket must migrate those notes onto synthetic `free_text` clarifications and stop writing `metadata.notes[]`.
- Ticket 016 includes clarifications in the plan schema and currently rejects a non-empty `clarifications` array. This ticket stores the round, sets the capture `clarifying`, and removes that rejection.
- Add the web thread under `web/src/pages/` and the route in `web/src/router.tsx`. Do not use an API path such as `/captures/{id}` as a browser route.
