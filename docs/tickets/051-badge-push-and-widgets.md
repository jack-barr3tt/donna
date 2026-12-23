# 051: Badge pushes and widgets

- **Phase:** iOS app
- **Status:** todo
- **Depends on:** 022, 035, 044
- **Spec:** §12.2 (Badge, Widgets), §3

## Goal

The app icon badge and widgets show how many things need attention; silent pushes keep the phone in sync. No banner notifications.

## Scope

- Backend `notifications/`: an APNs client over HTTP/2 with token-based (`.p8`) auth, keys from the environment, sandbox or production by config. Attention count = open clarification rounds + plans awaiting approval + paused captures. When it changes (debounced a few seconds), send each device a push with `badge` and `content-available: 1`, no alert or sound. Handle invalid tokens by clearing them.
- iOS: register for remote notifications (badge permission only), send the device ID, name and token with `POST /devices`, handle silent pushes by running a sync, and set the badge locally after every pull.
- Widget extension: small and medium widgets with counts of open clarifications and approvals from the shared database; tap opens the relevant screen via deep link; reload timelines after sync.

## Out of scope

Banner notifications (not wanted at this stage).

## Acceptance criteria

- [ ] Backend tests with a fake APNs server: payload has `badge` and `content-available` and no `alert`; count changes trigger exactly one push per device after debounce.
- [ ] A new clarification on the server updates the badge on a real device without opening the app (manual test recorded in Notes).
- [ ] Widgets show correct counts and deep-link correctly.

## Notes
