# 012: iOS voice capture and App Intent

- **Phase:** 1, Foundations
- **Status:** todo
- **Depends on:** 011
- **Spec:** §9.3, §12.1

## Goal

Hold-to-record voice capture transcribed on device, and a "Capture to Donna" App Intent usable from the Action Button, Siri, Shortcuts and Control Centre.

## Scope

- Recording to `.m4a` in the App Group; transcription with SpeechAnalyzer's `SpeechTranscriber` (not `DictationTranscriber`), locale from the device. Save the capture with `source: voice`, `transcript_source: device`, the transcript as body and the audio as an attachment.
- If the speech asset is not installed or transcription fails, save with an empty body and retry transcription later (on next launch and when the asset finishes downloading), then send `capture.transcript`. Request asset download on first launch.
- App Intent "Capture to Donna" with an optional text parameter: with text, saves a text capture without opening the app; without text, opens a minimal recording sheet. Expose it as an App Shortcut and a Control Centre control.

## Out of scope

Watch app (057).

## Acceptance criteria

- [ ] Recording and saving works offline; the capture shows the transcript immediately.
- [ ] Unit test of the "no transcript yet" path: capture saved with empty body, later `capture.transcript` op enqueued once a transcript exists.
- [ ] The intent appears in Shortcuts and can be assigned to the Action Button; with text it saves without launching the app UI (manual test steps recorded in Notes).

## Notes
