# 022: Clarifications

- **Phase:** 2, Agent loop and first tools
- **Status:** todo
- **Depends on:** 021
- **Spec:** §8.1, §8.10, §5.1 (`clarifications`, `clarification_answers`), §12.1

## Goal

The agent can ask questions, and the answers start a new round. Free text is always accepted.

## Scope

- Tables `clarifications` and `clarification_answers`, registered for pull.
- Accept the `questions` turn: store the questions and set `clarifying`. Limit from `agent.max_questions_per_round`.
- Op `clarification.answer`; first answer wins; when every question is answered or skipped, enqueue a run with trigger `answer`.
- Synthetic `free_text` question for "anything else?" and for requeue notes; migrate notes stored in `metadata.notes[]` by 003 and stop writing them.
- Questions and answers in the thread. Prompt rules on when to ask rather than guess.
- Web clarification thread: earlier rounds, then the open questions with controls for each kind plus a text field; option links open in a new tab; "Continue" skips the rest after confirmation. Inbox "needs answer" links to it.

## Out of scope

iOS UI (047).

## Acceptance criteria

- [ ] A two-round flow carries round 1's questions and answers into round 2's prompt.
- [ ] Text-only answers work for every kind; an empty answer without `skipped` is rejected.
- [ ] A turn with both questions and calls is rejected.
- [ ] Concurrent answers from two devices: the first received wins.
- [ ] The weekend-visit example can be answered in the browser and leads to a plan.

## Notes
