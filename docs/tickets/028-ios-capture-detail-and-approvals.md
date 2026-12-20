# 028: iOS capture detail and approvals

- **Phase:** 2, Triage v1
- **Status:** todo
- **Depends on:** 013, 021, 027
- **Spec:** §12.2 (Inbox, Approvals), §8.4.1 (display)

## Goal

The user can see what Donna planned for each capture and approve or reject its actions, offline.

## Scope

- Local tables for actions and triage run summaries, filled by pull.
- Capture detail: body, images, status, the run's summary and interpretation, and its actions rendered generically from `display` (title, subtitle, SF Symbol icon, tappable link) with rationale and status.
- Approvals screen: proposed actions grouped by capture and round, "Approve", "Reject" (with optional reason) and "Approve all" per capture, enqueuing `action.approve` and `action.reject` ops; optimistic local status with rollback if the server rejects the op.
- Inbox badge counts for "needs approval".

## Out of scope

Blocking-mode styling and approval-rule settings (034). Clarifications (031).

## Acceptance criteria

- [ ] No per-integration code: a UI test with fixture actions of unknown types renders them from `display` alone.
- [ ] Approving offline updates the UI immediately and syncs later; a server rejection (`invalid_state`) restores the true status and shows why.
- [ ] Approve all sends one op per action in order.

## Notes
