# 023: Account auth

- **Phase:** 3, Account, tools and intake
- **Status:** todo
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

- [ ] With no account, setup creates it and returns tokens; a second setup fails.
- [ ] Login returns an access JWT and a refresh token; a request with the access JWT succeeds; a request with a device API key fails.
- [ ] An expired access JWT is rejected; refresh issues a new pair and the previous refresh token stops working.
- [ ] Logout revokes the refresh token.

## Notes
