# 023: Account auth

- **Phase:** 3, Account, tools and intake
- **Status:** done
- **Depends on:** 022
- **Spec:** §5.1, §7, §11

## Goal

Donna authenticates the account, not a long-lived device key. Request auth uses a short-lived JWT, with a refresh token to get a new one.

## Scope

- One account. Password hashed with Argon2id. First-run setup creates it when none exists; later setup is refused.
- `POST /auth/setup`, `POST /auth/login`, `POST /auth/refresh`, `POST /auth/logout`. Access JWT signed with a server secret from the environment, about 15 minutes. Refresh token stored hashed, rotated on use, revoked on logout.
- Auth middleware accepts the access JWT. Device API keys and `donna apikey` stop working.
- `devices` keeps APNs registration and drops the API key hash. Sessions hold refresh tokens.
- JWT secret is `DONNA_JWT_SECRET` (or equivalent). Document it in `config.example.yaml` comments or `.env.example`.
- Tests: setup once, login, expired access token, refresh rotation, reuse of an old refresh token fails, logout revokes.

## Out of scope

Web login screens (024). Robot users and the robot API (028). iOS login (042).

## Acceptance criteria

- [x] With no account, setup creates it and returns tokens; a second setup fails.
- [x] Login returns an access JWT and a refresh token; a request with the access JWT succeeds; a request with a device API key fails.
- [x] An expired access JWT is rejected; refresh issues a new pair and the previous refresh token stops working.
- [x] Logout revokes the refresh token.

## Notes

- `DONNA_JWT_SECRET` must be at least 32 bytes. Access JWTs last 15 minutes; refresh tokens last 30 days. Passwords must be at least 8 characters.
- `POST /auth/refresh` and `POST /auth/logout` are public and take `refresh_token`, so a client can refresh or log out after the access JWT expires. Logout also rejects that session's access JWT.
- `POST /devices` now takes a client-generated `id`, `name` and `apns_token`, because requests are no longer tied to a device API key.
- Ticket 024 adds the web setup and login screens.
- Existing local `backend/.env` files need `DONNA_JWT_SECRET` before the server will start.
- Local development: when `DONNA_DEV_ACCOUNT` is set and `server.public_url` is loopback, startup creates the account if needed and sets its password to `donna-local-dev`. If the flag is set and `public_url` is not loopback, startup fails. Production leaves the flag unset. The password is in `AGENTS.md`.
