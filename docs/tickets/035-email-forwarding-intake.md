# 035: Email forwarding intake

- **Phase:** Before iOS
- **Status:** todo
- **Depends on:** 029
- **Spec:** §13.2, §11

## Goal

Mail forwarded to a dedicated address becomes an untrusted capture.

## Scope

- Ask the user which mail provider hosts the address and whether it offers an inbound webhook; otherwise use IMAP polling. Record the decision in the spec.
- `backend/sources/email/`: a webhook route `POST /captures/email` (verified with the provider's signature scheme) or an IMAP poller job. It creates captures through Core's capture service with source `email` and trust `untrusted`.
- Parse MIME: prefer text/plain, else convert HTML to text; strip quoted replies and signatures where practical; headers (from, to, subject, date, message ID) into metadata; ignore attachments for now.
- Allow-list of sender addresses in config; others are dropped and logged.

## Out of scope

Gmail labels (036). Email tools (037).

## Acceptance criteria

- [ ] Parser tests on synthetic MIME fixtures (multipart, HTML-only, forwarded chains).
- [ ] The same message delivered twice creates one capture.
- [ ] No call from an email capture runs without the user's approval, whatever the rules.
- [ ] A forwarded email produces an approvable plan end to end (manual test or recorded as pending).

## Notes
