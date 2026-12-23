# 048: iOS activity, undo and approval settings

- **Phase:** iOS app
- **Status:** todo
- **Depends on:** 046, 033, 013
- **Spec:** §12.2 (Activity, Approvals, Settings), §8.6

## Goal

See everything Donna did and ask for it to be undone; manage approval rules and inference from the phone.

## Scope

- Activity: settled calls newest first, with summary, tool, arguments, result and capture link; "Undo" enqueues `call.undo` and links to the capture, where the reversal plan appears.
- Approvals: calls approved by a rule are labelled, and can be rejected.
- Settings, Approval rules: servers and tools from `GET /tools` with health, mode picker and approval counts; saving calls `PUT /tools/{server}/{tool}/rule` (needs a connection; show a clear offline state).
- Settings, Inference: chat base URL, chat API key, chat model, vision, embedding base URL, embedding API key and embedding model, matching the web screen from 013 (`GET/PUT /inference`, `GET /inference/models`). A key is never shown after save.

## Out of scope

Memory screen (049).

## Acceptance criteria

- [ ] Undo of a done call reaches the server and a reversal plan arrives for approval.
- [ ] Changing a rule in Settings is reflected in the next plan (manual end-to-end check, recorded in Notes).
- [ ] A UI test with a fixture list of unknown tools shows them without code changes.
- [ ] Changing the chat or embedding base URL or model in Settings is reflected in `GET /inference`.

## Notes
