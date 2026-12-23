# 028: Robot API

- **Phase:** 3, Account, tools and intake
- **Status:** todo
- **Depends on:** 027
- **Spec:** §7, §11, §12.1, §13.2

## Goal

A script or automation can create a capture through a robot API. Captures can be created via the API; Donna does not take in email itself.

## Scope

- Separate OpenAPI document `backend/openapi-robot.yaml` and routes under `/robot/v1`. Capture-only schema: create a capture from a body and optional metadata, and read that capture's status. Same capture service as the app API.
- Robot users in Settings: create, name, revoke. Creating one shows a long-lived credential once. The robot exchanges it for a short-lived JWT that works only on the robot API.
- Captures from a robot are `untrusted`, source `api`. No call from such a capture runs without approval.
- App JWTs are rejected on the robot API; robot JWTs are rejected on the app API.
- Generate a robot client if useful; the web app manages robots from Settings.

## Out of scope

Email intake, Gmail polling, and Donna sending mail. Approvals, Settings changes and sync on the robot API.

## Acceptance criteria

- [ ] Settings can create a robot, show the credential once, and revoke it.
- [ ] The robot credential yields a JWT; `POST /robot/v1/captures` creates an untrusted capture that appears in the inbox.
- [ ] That JWT cannot call app routes such as plan approval or Settings; an app JWT cannot call the robot API.
- [ ] A revoked robot cannot get a new JWT.

## Notes
