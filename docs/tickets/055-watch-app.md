# 055: Watch app

- **Phase:** Stretch
- **Status:** todo
- **Depends on:** 045, 048
- **Spec:** §13.3

## Goal

Capture and answer simple clarifications from the Apple Watch without the phone.

## Scope

- watchOS target in `ios/project.yml` sharing `DonnaKit` where possible.
- Voice and dictated text capture on the watch, stored locally and synced via the phone (WatchConnectivity) or directly over the network when available; decide based on reliability and record the choice.
- Complication showing the attention count.
- Answer open clarifications that are single choice or confirm; others say "answer on iPhone".

## Out of scope

Approvals and memory on the watch.

## Acceptance criteria

- [ ] A capture made on the watch with the phone out of range reaches the server once either device has a connection.
- [ ] A single-choice clarification answered on the watch resumes the agent.

## Notes
