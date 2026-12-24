# 055: Robots on the main API

- **Phase:** 3, Account, tools and intake
- **Status:** done
- **Depends on:** 028
- **Spec:** §5.1, §7, §11, §12.1, §13.2

## Goal

A robot uses the same HTTP API as the apps. The user chooses which operations that robot's token may call. Capture trust comes from the request body.

## Scope

- Remove the separate robot OpenAPI document and `/robot/v1` routes. Robots exchange their credential at `POST /robots/token` and call the main API.
- Each robot stores the operation IDs it may call. An account JWT may call every authenticated operation. A robot JWT may call only the operations stored on that robot. River UI stays account-only.
- Settings lists grantable operations, lets the user pick them when creating a robot, and lets the user change them later.
- `POST /captures` and `capture.create` accept optional `trust` (`trusted` or `untrusted`). Omitted trust is `untrusted`. The web app sends `trusted`.
- Existing robots keep `CreateCapture` and `GetCapture`.

## Out of scope

iOS capture (043) sends `trust: trusted` when that ticket is built. Email intake.

## Acceptance criteria

- [x] Settings can create a robot, choose its operations, show the credential once, change the operations, and revoke it.
- [x] The robot credential yields a JWT that can call only the chosen operations on the main API.
- [x] `POST /captures` without `trust` creates an untrusted capture; with `trust: trusted` it creates a trusted one. The web composer sends `trusted`.
- [x] A revoked robot cannot get a new JWT.

## Notes

- Operation IDs stored on a robot are the IDs from the embedded OpenAPI spec. oapi-codegen rewrites those to Go names such as `CreateCapture`.
- A robot JWT that calls an operation it was not granted gets 403. An account JWT still has every authenticated operation.
- `POST /robots/token` is public.
