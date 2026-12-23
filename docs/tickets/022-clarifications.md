# 022: Clarifications

- **Phase:** 2, Agent loop and first tools
- **Status:** done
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

- [x] A two-round flow carries round 1's questions and answers into round 2's prompt.
- [x] Text-only answers work for every kind; an empty answer without `skipped` is rejected.
- [x] A turn with both questions and calls is rejected.
- [x] Concurrent answers from two devices: the first received wins.
- [x] The weekend-visit questions can be answered in the browser, and the answers start another round.

## Notes

- Manual check on 23 Dec 2026: with chat model `gpt-6.1-terra` and no tool servers, live captures of "going to visit priya and tom next sat and sun" finished as `done` without asking. A clarifying weekend-visit capture was then answered in the browser with free text; round 2 used that answer and finished as `done` because no calendar tools were available. Ticket 025 checks that the same example leads to a plan once Calendar is connected.
- `GET /clarifications` is the web thread list. Open questions are listed from `GET /captures` filtered by `clarifying`.
