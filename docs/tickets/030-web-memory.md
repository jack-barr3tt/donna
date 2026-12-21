# 030: Web memory

- **Phase:** 3, Clarifications, memory and approval rules
- **Status:** todo
- **Depends on:** 009, 028
- **Spec:** §12.1

## Goal

View and manage what Donna knows, from the browser.

## Scope

- Memory screen: search, filter by kind, unconfirmed section with Confirm and Delete, detail view to edit subject, content, tags and kind, pin toggle, linked memories.
- Edits use `memory.update`, `memory.delete`, `memory.pin`.

## Out of scope

Creating memories manually.
    20|
## Acceptance criteria

- [ ] Editing and pinning persist and survive a refresh.
- [ ] Confirming an unconfirmed memory updates its label in the next triage context (server-side check recorded in Notes).

## Notes

- Replace the Memory placeholder from ticket 008. Add the page under `web/src/pages/` and the route in `web/src/router.tsx`. If `web/src/components/Placeholder.tsx` is unused after this ticket, delete it.
