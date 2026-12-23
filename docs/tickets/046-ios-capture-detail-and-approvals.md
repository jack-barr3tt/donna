# 046: iOS capture detail and approvals

- **Phase:** iOS app
- **Status:** todo
- **Depends on:** 043, 021
- **Spec:** §12.2 (Inbox, Approvals), §8.3, §8.6

## Goal

The user can see what Donna planned for each capture and approve or reject its calls, offline.

## Scope

- Local tables for agent runs, plans and tool calls, filled by pull.
- Capture detail: body, images, status, and each round's plan, with every call's summary, tool, arguments, status and result, or its done summary. Pure calls load from `GET /captures/{id}` when online.
- Approvals screen: plans awaiting a decision, with each call's summary and arguments always visible, "Approve", "Reject" (with optional reason) and "Approve all" per plan, enqueuing `call.approve` and `call.reject` ops; optimistic local status with rollback if the server rejects the op.
- Inbox badge counts for "needs approval".

## Out of scope

Approval rules (048). Clarifications (047).

## Acceptance criteria

- [ ] No per-tool code: a UI test with fixture calls to unknown tools renders them.
- [ ] Approving offline updates the UI immediately and syncs later; a server rejection (`invalid_state`) restores the true status and shows why.
- [ ] Approve all sends one op per undecided call.

## Notes
