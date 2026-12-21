# 057: Server-side transcription

- **Phase:** Optional (only if needed)
- **Status:** todo
- **Depends on:** 006, 039
- **Spec:** §9.3

## Goal

If on-device transcription errors are causing bad plans, add a server-side transcription pass over retained audio.

## Scope

- First, measure: sample real voice captures with their audio, have the user mark transcription errors that changed the plan, and record the rate in Notes. Proceed only if the user agrees it is worth it; otherwise close the ticket as not needed.
- Deploy Whisper large-v3-turbo or Parakeet TDT v3 on the home server with an OpenAI-compatible `/v1/audio/transcriptions` endpoint (compare both on the sampled audio and pick one).
- A job that transcribes uploaded audio, stores the result with `transcript_source` set, and decides whether to rerun triage (per spec §9.3 and the old rule: only if the previous run failed or ended `no_action`, or the user asks).
- Config section and spec update.

## Out of scope

Replacing on-device transcription.

## Acceptance criteria

- [ ] Measurement recorded and the go or no-go decision made with the user.
- [ ] If built: transcription job tests with a fake endpoint, and the capture body updates without duplicating actions.

## Notes
