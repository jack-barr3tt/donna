# 031: iOS clarifications

- **Phase:** 3, Clarifications, memory and approval rules
- **Status:** todo
- **Depends on:** 028, 029, 030
- **Spec:** §8.10, §12.2 (Clarifications)

## Goal

Answer Donna's questions offline in a thread per capture, with free text always available.

## Scope

- Local tables for clarifications and answers.
- Clarification thread screen: earlier rounds with their answers (collapsed), then the open round. Each question shows controls for its kind (single and multi choice, date, datetime, confirm) plus a text field; option links open in Safari. "Anything else?" field, and "Continue" which skips unanswered questions after confirmation. The planned actions are shown beneath as "Donna plans to…".
- Answers enqueue `clarification.answer` ops; the round shows as submitted locally at once.
- Inbox "needs answer" group links here.

## Out of scope

Badges and notifications (039).

## Acceptance criteria

- [ ] UI test: answering the weekend-visit example offline, going online, and seeing the capture move on without opening the app again.
- [ ] Text-only answers work for every question kind.
- [ ] A round answered on another device shows the winning answers after pull.

## Notes
