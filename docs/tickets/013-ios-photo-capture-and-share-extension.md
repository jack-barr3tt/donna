# 013: iOS photo capture and share extension

- **Phase:** 1, Foundations
- **Status:** todo
- **Depends on:** 011
- **Spec:** §8.8, §12.1

## Goal

Photo captures from the in-app camera and the share sheet, with location metadata, and a share extension for text and URLs.

## Scope

- Camera button on the capture screen; optional typed or spoken note with the photo (reuse 012's recorder if it is done, otherwise text only and leave a note for 012).
- On save: read EXIF (`taken_at`, GPS), reverse-geocode with `CLGeocoder` when location permission is granted (and only then), store `metadata.images[]` per spec §8.8, keep the original file in the App Group, create an `image` attachment.
- Share extension: accepts text, URLs and images; shows a small sheet with an optional note; writes the capture and op to the shared database and outbox and hands attachment uploads to the main app's background session (or its own background session with a shared identifier; document the choice).
- Geocoding offline: if it fails, store coordinates only and retry geocoding before the capture is pushed, up to a short timeout, without blocking the save.
- Inbox thumbnails for photo captures.

## Out of scope

Server-side image handling (045).

## Acceptance criteria

- [ ] A photo shared from Photos with GPS data produces a capture whose metadata has coordinates and a place name.
- [ ] With location permission denied, no location fields are stored.
- [ ] Sharing a URL from Safari creates a `share` capture with the URL in metadata.
- [ ] Saving works offline and the image uploads later (manual test steps in Notes).

## Notes
