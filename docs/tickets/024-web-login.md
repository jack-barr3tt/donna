# 024: Web login

- **Phase:** 3, Account, tools and intake
- **Status:** done
- **Depends on:** 023
- **Spec:** §12.1, §7

## Goal

The web app sets up the account on first visit, then logs in. It no longer asks for a device API key.

## Scope

- Setup screen when no account exists; login screen after that.
- Store the refresh token; keep the access JWT in memory. Refresh before expiry and on 401, then retry once.
- Remove the device API key field from Settings. The web app always uses the page origin.
- Update `DEV.md` and `deploy/README.md`: first visit creates the account; drop `donna apikey`.

## Out of scope

Account API (023). Robot users (028). iOS login (041).

## Acceptance criteria

- [x] A fresh server shows setup; after setup, later visits show login.
- [x] After login, capture and inbox work without pasting a key.
- [x] Reloading the page stays logged in; logout returns to the login screen.
- [x] Settings no longer has a device API key field.

## Notes

- `GET /api/auth/status` is public and returns `{setup_required}` so the web app can choose setup or login. Spec §7 lists it with the other public auth routes.
- The refresh token is stored in `localStorage` as `donna.refreshToken`. The access JWT stays in memory. The client refreshes when fewer than 60 seconds remain, and once more after a 401.
- Vite proxies `/api` to the local backend. The web app always calls the page origin; iOS login still asks for the server URL.
