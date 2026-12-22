# 049: iOS memory

- **Phase:** iOS app
- **Status:** todo
- **Depends on:** 043, 026
- **Spec:** §12.2 (Memory)

## Goal

View and manage what Donna knows.

## Scope

- Local memories table from pull. The Memory screen manages the always-on `memory` integration's records.
- Memory screen: search (local text search), filter by kind, unconfirmed section at the top with "Confirm" and "Delete", detail view to edit subject, content, tags and kind, pin toggle with the pinned budget warning when the server flags it, linked memories listed.
- Edits enqueue `memory.update`, `memory.delete`, `memory.pin` ops.

## Out of scope

Creating memories manually (can be added later; Donna creates them from captures, e.g. "remember that…").

## Acceptance criteria

- [ ] Editing and pinning offline sync later and survive a pull.
- [ ] Confirming an unconfirmed memory updates its label in the next triage context (server-side check recorded in Notes).

## Notes
