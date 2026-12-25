# 028: Robot API

- **Phase:** 3, Account, tools and intake
- **Status:** done
- **Depends on:** 027
- **Spec:** §5.1, §7, §11, §12.1, §13.2

## Goal

A robot uses the same HTTP API as the apps. The user chooses which operations that robot's token may call. Capture trust comes from the request body. Donna does not take in email itself.

## Scope

- Robots exchange their credential at `POST /api/robots/token` and call the main API.
- Each robot stores the operation IDs it may call. An account JWT may call every authenticated operation. A robot JWT may call only the operations stored on that robot. River UI stays account-only.
- Settings lists grantable operations, lets the user pick them when creating a robot, and lets the user change them later. Creating a robot shows a long-lived credential once. Robots can be named and revoked.
- `POST /api/captures` and `capture.create` accept optional `trust` (`trusted` or `untrusted`). Omitted trust is `untrusted`. The web app sends `trusted`. Captures from a robot use source `api`.
- Existing robots keep `CreateCapture` and `GetCapture`.

## Out of scope

iOS capture (043) sends `trust: trusted` when that ticket is built. Email intake, Gmail polling, and Donna sending mail.

## Acceptance criteria

- [x] Settings can create a robot, choose its operations, show the credential once, change the operations, and revoke it.
- [x] The robot credential yields a JWT that can call only the chosen operations on the main API.
- [x] `POST /api/captures` without `trust` creates an untrusted capture; with `trust: trusted` it creates a trusted one. The web composer sends `trusted`.
- [x] A revoked robot cannot get a new JWT.

## Notes

- Operation IDs stored on a robot are the IDs from the embedded OpenAPI spec. oapi-codegen rewrites those to Go names such as `CreateCapture`.
- A robot JWT that calls an operation it was not granted gets 403. An account JWT still has every authenticated operation.
- Robot JWTs use audience `robot` and last 15 minutes. Account JWTs keep audience `app`. Revoking a robot also rejects its current JWT.
- `POST /api/robots/token` is public. Capture create defaults `captured_at` to now and `captured_tz` to UTC.
- Settings lists robots that have not been revoked. The credential is shown once after create and is not returned by `GET /api/robots`.
