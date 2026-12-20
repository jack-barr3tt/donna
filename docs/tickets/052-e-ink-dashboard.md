# 052: E-ink dashboard

- **Phase:** 6, Dashboard
- **Status:** todo
- **Depends on:** 022, 024
- **Spec:** §13.1, §8.4 (`PanelProvider`)

## Goal

A wall-mounted e-ink display showing today's events, tasks due and items needing attention, rendered server-side.

## Scope

- Ask the user which device (TRMNL with bring-your-own-server firmware, or Inkplate) and its panel resolution and colour depth; record in the spec.
- `PanelProvider` implementations: Google Calendar "today's events", Vikunja "due today or overdue"; a core "needs attention" panel.
- `backend/dashboard/`: config listing panels per device in order; layout engine rendering 1-bit or greyscale PNG at the panel's resolution with a legible bitmap-friendly font and dithering for greyscale; `GET /dashboard/{device}.png` authenticated with a per-device key; response caching with a short TTL.
- Device setup runbook in `deploy/README.md`.

## Out of scope

Interactive features on the device.

## Acceptance criteria

- [ ] Golden-image tests for the layout with fixture panel data (1-bit and greyscale).
- [ ] Panels from disabled integrations are omitted without errors.
- [ ] The device shows the rendered image on its refresh cycle (manual test or recorded as pending).

## Notes
