# 024: Web login

- **Phase:** 3, Account, tools and intake
- **Status:** todo
- **Depends on:** 023
- **Spec:** §12.1, §7

## Goal

The web app sets up the account on first visit, then logs in. It no longer asks for a device API key.

## Scope

- Setup screen when no account exists; login screen after that.
- Store the refresh token; keep the access JWT in memory. Refresh before expiry and on 401, then retry once.
- Remove the device API key field from Settings. Settings keeps the server URL.
- Update `DEV.md` and `deploy/README.md`: first visit creates the account; drop `donna apikey`.

## Out of scope

Account API (023). Robot users (028). iOS login (042).

## Acceptance criteria

- [ ] A fresh server shows setup; after setup, later visits show login.
- [ ] After login, capture and inbox work without pasting a key.
- [ ] Reloading the page stays logged in; logout returns to the login screen.
- [ ] Settings no longer has a device API key field.

## Notes
