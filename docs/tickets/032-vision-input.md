# 032: Vision input

- **Phase:** 4, Notes, images and search
- **Status:** todo
- **Depends on:** 006, 016, 019
- **Spec:** §8.8, §9.1

## Goal

Image captures are triaged with the images visible to the model, plus their location and time metadata.

## Scope

- `backend/media/`: decode JPEG, HEIC and PNG, apply EXIF orientation, resize to `triage.image_max_edge_px` on the long edge, re-encode JPEG; cache the resized version beside the original.
- Triage sends images as `image_url` data URI parts on every model call of the run (initial, pure passes, repair) when the Settings vision flag is true; otherwise the prompt says the image could not be seen and triage uses text and metadata only.
- Image metadata (`taken_at`, place name, locality) rendered into the context.
- Prompt guidance for photos: describe what is shown, run a pure action rather than guess (with 019 and 031), ask with up to three options when unsure.

## Out of scope

Capturing photos (045). Writing images into notes (030).

## Acceptance criteria

- [ ] HEIC from an iPhone decodes and resizes with the correct orientation (fixture test).
- [ ] With vision off, an image capture still triages and the prompt contains the "could not see the image" notice.
- [ ] A photo capture produces a plan the user can approve in the browser (manual check, or recorded as pending).

## Notes

- HEIC decoding in Go may need cgo (libheif); if that complicates the build, convert on the device before upload and update spec §8.8 and ticket 045.
