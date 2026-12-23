# 052: E-ink dashboard

- **Phase:** 7, Dashboard
- **Status:** todo
- **Depends on:** 027
- **Spec:** §13.1, §8.4

## Goal

A wall-mounted e-ink display showing today's events, tasks due and items needing attention, rendered server-side.

## Scope

- Ask the user which device (TRMNL with bring-your-own-server firmware, or Inkplate) and its panel resolution and colour depth; record in the spec.
- Tool panels from config (server, pure tool, arguments with today's date filled in, title, result fields to show), called through `Reader`, with examples for today's events and tasks due; a core "needs attention" panel.
- `backend/dashboard/`: config listing panels per device in order; layout engine rendering 1-bit or greyscale PNG at the panel's resolution with a legible bitmap-friendly font and dithering for greyscale; `GET /dashboard/{device}.png` authenticated with a dashboard token issued in Settings; response caching with a short TTL.
- Device setup runbook in `deploy/README.md`.

## Out of scope

Interactive features on the device.

## Acceptance criteria

- [ ] Golden-image tests for the layout with fixture panel data (1-bit and greyscale).
- [ ] Panels whose server is down or disabled are omitted without errors.
- [ ] The device shows the rendered image on its refresh cycle (manual test or recorded as pending).

## Notes
